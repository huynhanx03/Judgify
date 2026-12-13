package db

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/status"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	"github.com/huynhanx03/judgify/internal/tenantctx"
	"github.com/huynhanx03/judgify/pkg/judging"
)

type persistedRunExecutionPlan struct {
	plan             ports.RunExecutionPlan
	artifactManifest json.RawMessage
	checkerConfig    json.RawMessage
	rewardSnapshot   json.RawMessage
	sourceDigest     []byte
	specDigest       []byte
	rewardDigest     []byte
	packageDigest    []byte
	submissionCID    string
	jobCID           string
}

// ReadRunExecutionPlan loads immutable snapshots after fencing the exact worker,
// attempt, run_number, owner, and opaque lease capability. Test bodies are
// loaded from the pinned object package by the worker.
func (repository *JobRepository) ReadRunExecutionPlan(
	ctx context.Context,
	lease ports.RunLease,
) (ports.RunExecutionPlan, error) {
	if repository == nil || repository.db == nil || ctx == nil {
		return ports.RunExecutionPlan{}, ErrInvalidJobRepository
	}
	tx, err := repository.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
	})
	if err != nil {
		return ports.RunExecutionPlan{}, fmt.Errorf("begin judge plan read: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return ports.RunExecutionPlan{}, err
	}
	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return ports.RunExecutionPlan{}, err
	}
	locked, err := repository.lockFencedLease(ctx, tx, lease, now)
	if err != nil {
		return ports.RunExecutionPlan{}, err
	}
	if locked.submissionVersion != lease.SubmissionVersion {
		return ports.RunExecutionPlan{}, ports.ErrLeaseLost
	}

	value, err := readPersistedRunExecutionPlan(ctx, tx, lease.Dispatch.RunID, locked)
	if err != nil {
		return ports.RunExecutionPlan{}, err
	}
	if err := verifyPersistedRunExecutionPlan(&value, lease); err != nil {
		return ports.RunExecutionPlan{}, err
	}
	value.plan.TestsetChecksum = value.plan.TestPackageSHA256
	if !digestBytesEqual(value.plan.TestPackageSHA256, lease.RunExecution.TestPackageSHA256) ||
		value.plan.TestCount != lease.RunExecution.TestCount ||
		value.plan.TestCount < 1 || value.plan.TestCount > 256 {
		return ports.RunExecutionPlan{}, ports.ErrRunExecutionIntegrity
	}
	if err := tx.Commit(); err != nil {
		return ports.RunExecutionPlan{}, fmt.Errorf("commit judge plan read: %w", err)
	}
	return cloneRunExecutionPlan(value.plan), nil
}

func readPersistedRunExecutionPlan(
	ctx context.Context,
	tx *sql.Tx,
	runID uuid.UUID,
	locked fencedLeaseState,
) (persistedRunExecutionPlan, error) {
	var value persistedRunExecutionPlan
	err := tx.QueryRowContext(ctx, `
SELECT
    spec.id, spec.submission_id, spec.run_number, spec.user_id, spec.problem_id,
    spec.problem_version_id, spec.testset_revision_id, spec.test_package_sha256, spec.test_count,
    spec.language, spec.run_execution_protocol,
    spec.runtime_key, spec.runtime_profile_version, spec.compiler_version,
    spec.runtime_bootstrap_version, spec.sandbox_image_digest,
    spec.compile_command_id, spec.run_command_id,
    spec.artifact_manifest_version, spec.artifact_manifest_checksum,
	    spec.artifact_manifest, spec.supervisor_protocol_version,
	    spec.release_id, spec.approved_release_manifest_checksum,
	    spec.checker_implementation_checksum, spec.capability_profile_hash,
    spec.checker_key, spec.checker_version, spec.checker_config,
    spec.reward_snapshot, spec.reward_snapshot_checksum,
    spec.cpu_time_limit_ms, spec.wall_time_limit_ms, spec.memory_limit_kb,
    spec.output_limit_bytes, spec.process_limit,
    spec.compile_cpu_time_limit_ms, spec.compile_wall_time_limit_ms,
    spec.total_attempt_wall_time_limit_ms,
    submission.source_code, spec.execution_checksum,
    submission.origin_cid, spec.origin_cid
FROM submission_run_execution AS spec
JOIN submissions AS submission
  ON submission.id = spec.submission_id
 AND submission.user_id = spec.user_id
 AND submission.problem_id = spec.problem_id
JOIN submission_runs AS run
	ON run.id = spec.id
	AND run.status_id = $2
WHERE spec.id = $1
`, runID, status.SubmissionJudging).Scan(
		&value.plan.RunID,
		&value.plan.SubmissionID,
		&value.plan.RunNumber,
		&value.plan.UserID,
		&value.plan.ProblemID,
		&value.plan.ProblemVersionID,
		&value.plan.TestsetRevisionID,
		&value.packageDigest,
		&value.plan.TestCount,
		&value.plan.Language,
		&value.plan.RunExecutionProtocol,
		&value.plan.Runtime.Key,
		&value.plan.Runtime.ProfileVersion,
		&value.plan.Runtime.CompilerVersion,
		&value.plan.Runtime.BootstrapVersion,
		&value.plan.Runtime.SandboxImageDigest,
		&value.plan.Runtime.CompileCommandID,
		&value.plan.Runtime.RunCommandID,
		&value.plan.Runtime.ArtifactManifestVersion,
		&value.plan.Runtime.ArtifactManifestChecksum,
		&value.artifactManifest,
		&value.plan.Runtime.SupervisorProtocol,
		&value.plan.Release.ID,
		&value.plan.Release.ApprovedManifestChecksum,
		&value.plan.Release.CheckerImplementationChecksum,
		&value.plan.Runtime.CapabilityProfileHash,
		&value.plan.Checker.Key,
		&value.plan.Checker.Version,
		&value.checkerConfig,
		&value.rewardSnapshot,
		&value.rewardDigest,
		&value.plan.Limits.CPUTimeMilliseconds,
		&value.plan.Limits.WallTimeMilliseconds,
		&value.plan.Limits.MemoryKilobytes,
		&value.plan.Limits.OutputBytes,
		&value.plan.Limits.ProcessCount,
		&value.plan.Limits.CompileCPUTimeMilliseconds,
		&value.plan.Limits.CompileWallTimeMilliseconds,
		&value.plan.Limits.TotalAttemptWallMilliseconds,
		&value.plan.SourceCode,
		&value.specDigest,
		&value.submissionCID,
		&value.jobCID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return persistedRunExecutionPlan{}, ports.ErrRunExecutionIntegrity
	}
	if err != nil {
		return persistedRunExecutionPlan{}, fmt.Errorf("read immutable judge plan: %w", err)
	}
	value.plan.RunID = runID
	sourceDigest := sha256.Sum256([]byte(value.plan.SourceCode))
	value.sourceDigest = sourceDigest[:]
	var packageOK bool
	value.plan.TestPackageSHA256, packageOK = fixedDigest(value.packageDigest)
	if !packageOK {
		return persistedRunExecutionPlan{}, ports.ErrRunExecutionIntegrity
	}
	value.plan.Runtime.ArtifactManifest = append(
		json.RawMessage(nil),
		value.artifactManifest...,
	)
	value.plan.Checker.ImplementationChecksum = value.plan.Release.CheckerImplementationChecksum
	value.plan.Checker.Config = append(json.RawMessage(nil), value.checkerConfig...)
	value.plan.RewardFacts = append(json.RawMessage(nil), value.rewardSnapshot...)
	value.plan.OriginCID = value.jobCID
	return value, nil
}

func verifyPersistedRunExecutionPlan(
	value *persistedRunExecutionPlan,
	lease ports.RunLease,
) error {
	if value == nil {
		return ports.ErrRunExecutionIntegrity
	}
	sourceDigest, ok := fixedDigest(value.sourceDigest)
	if !ok || sha256.Sum256([]byte(value.plan.SourceCode)) != sourceDigest ||
		judging.ValidateSourceCode(value.plan.SourceCode) != nil {
		return ports.ErrRunExecutionIntegrity
	}
	specDigest, ok := fixedDigest(value.specDigest)
	if !ok {
		return ports.ErrRunExecutionIntegrity
	}
	rewardDigest, ok := fixedDigest(value.rewardDigest)
	if !ok {
		return ports.ErrRunExecutionIntegrity
	}
	value.plan.SourceSHA256 = sourceDigest
	value.plan.SpecChecksum = specDigest
	value.plan.RewardChecksum = rewardDigest
	computed, err := submissioncontract.ComputeRunExecutionChecksum(
		submissioncontract.RunExecutionChecksumInput{
			SubmissionID:                    value.plan.SubmissionID,
			UserID:                          value.plan.UserID,
			ProblemID:                       value.plan.ProblemID,
			RunNumber:                       value.plan.RunNumber,
			ProblemVersionID:                value.plan.ProblemVersionID,
			TestsetRevisionID:               value.plan.TestsetRevisionID,
			TestPackageSHA256:               value.plan.TestPackageSHA256,
			TestCount:                       value.plan.TestCount,
			Language:                        value.plan.Language,
			RuntimeKey:                      value.plan.Runtime.Key,
			RuntimeProfileVersion:           value.plan.Runtime.ProfileVersion,
			CompilerVersion:                 value.plan.Runtime.CompilerVersion,
			RuntimeBootstrapVersion:         value.plan.Runtime.BootstrapVersion,
			SandboxImageDigest:              value.plan.Runtime.SandboxImageDigest,
			CompileCommandID:                value.plan.Runtime.CompileCommandID,
			RunCommandID:                    value.plan.Runtime.RunCommandID,
			ArtifactManifestVersion:         value.plan.Runtime.ArtifactManifestVersion,
			ArtifactManifestChecksum:        value.plan.Runtime.ArtifactManifestChecksum,
			ArtifactManifest:                value.plan.Runtime.ArtifactManifest,
			SupervisorProtocol:              value.plan.Runtime.SupervisorProtocol,
			CheckerKey:                      value.plan.Checker.Key,
			CheckerVersion:                  value.plan.Checker.Version,
			CheckerConfig:                   value.plan.Checker.Config,
			ReleaseID:                       value.plan.Release.ID,
			ApprovedReleaseManifestChecksum: value.plan.Release.ApprovedManifestChecksum,
			CheckerImplementationChecksum:   value.plan.Release.CheckerImplementationChecksum,
			CapabilityProfileHash:           value.plan.Runtime.CapabilityProfileHash,
			RewardSnapshot:                  value.plan.RewardFacts,
			RewardSnapshotChecksum:          rewardDigest,
			CPUTimeMilliseconds:             value.plan.Limits.CPUTimeMilliseconds,
			WallTimeMilliseconds:            value.plan.Limits.WallTimeMilliseconds,
			MemoryKilobytes:                 value.plan.Limits.MemoryKilobytes,
			OutputBytes:                     value.plan.Limits.OutputBytes,
			ProcessCount:                    value.plan.Limits.ProcessCount,
			CompileCPUMilliseconds:          value.plan.Limits.CompileCPUTimeMilliseconds,
			CompileWallMilliseconds:         value.plan.Limits.CompileWallTimeMilliseconds,
			TotalWallMilliseconds:           value.plan.Limits.TotalAttemptWallMilliseconds,
			SourceSHA256:                    sourceDigest,
			RunExecutionProtocol:            value.plan.RunExecutionProtocol,
		},
	)
	if err != nil || computed != specDigest ||
		value.submissionCID != value.jobCID ||
		value.plan.OriginCID != lease.Dispatch.OriginCID ||
		!judgePlanMatchesLease(value.plan, lease) {
		return ports.ErrRunExecutionIntegrity
	}
	return nil
}

func judgePlanMatchesLease(plan ports.RunExecutionPlan, lease ports.RunLease) bool {
	spec := lease.RunExecution
	return plan.RunID == lease.Dispatch.RunID &&
		plan.SubmissionID == lease.Dispatch.SubmissionID &&
		plan.RunNumber == lease.Dispatch.RunNumber &&
		plan.RunID == spec.RunID &&
		plan.SubmissionID == spec.SubmissionID &&
		plan.RunNumber == spec.RunNumber &&
		plan.UserID == spec.UserID &&
		plan.ProblemVersionID == spec.ProblemVersionID &&
		plan.TestsetRevisionID == spec.TestsetRevisionID &&
		digestBytesEqual(plan.TestPackageSHA256, spec.TestPackageSHA256) &&
		plan.TestCount == spec.TestCount &&
		constantTimeTextEqual(plan.RunExecutionProtocol, spec.RunExecutionProtocol) &&
		constantTimeTextEqual(plan.Runtime.Key, spec.RuntimeKey) &&
		constantTimeTextEqual(plan.Runtime.ProfileVersion, spec.RuntimeProfileVersion) &&
		constantTimeTextEqual(plan.Runtime.CompilerVersion, spec.CompilerVersion) &&
		constantTimeTextEqual(plan.Runtime.BootstrapVersion, spec.RuntimeBootstrapVersion) &&
		constantTimeTextEqual(plan.Runtime.CompileCommandID, spec.CompileCommandID) &&
		constantTimeTextEqual(plan.Runtime.RunCommandID, spec.RunCommandID) &&
		constantTimeTextEqual(plan.Runtime.SandboxImageDigest, spec.SandboxImageDigest) &&
		constantTimeTextEqual(
			plan.Runtime.ArtifactManifestVersion,
			spec.ArtifactManifestVersion,
		) &&
		constantTimeTextEqual(
			plan.Runtime.ArtifactManifestChecksum,
			spec.ArtifactManifestChecksum,
		) &&
		constantTimeTextEqual(plan.Runtime.SupervisorProtocol, spec.SupervisorProtocol) &&
		constantTimeTextEqual(plan.Release.ID, spec.ReleaseID) &&
		constantTimeTextEqual(plan.Release.ApprovedManifestChecksum, spec.ApprovedManifestChecksum) &&
		constantTimeTextEqual(plan.Release.CheckerImplementationChecksum, spec.CheckerImplementationChecksum) &&
		constantTimeTextEqual(
			plan.Runtime.CapabilityProfileHash,
			spec.CapabilityProfileHash,
		) &&
		constantTimeTextEqual(plan.Checker.Key, spec.CheckerKey) &&
		constantTimeTextEqual(plan.Checker.Version, spec.CheckerVersion) &&
		constantTimeTextEqual(plan.Checker.ImplementationChecksum, spec.CheckerImplementationChecksum) &&
		digestBytesEqual(plan.SpecChecksum, spec.SpecChecksum) &&
		digestBytesEqual(plan.RewardChecksum, spec.RewardSnapshotChecksum)
}

func fixedDigest(value []byte) ([32]byte, bool) {
	var result [32]byte
	if len(value) != sha256.Size {
		return result, false
	}
	copy(result[:], value)
	return result, result != ([32]byte{})
}

func digestBytesEqual(expected [32]byte, actual []byte) bool {
	var normalized [32]byte
	copy(normalized[:], actual)
	return subtle.ConstantTimeEq(int32(len(actual)), sha256.Size)&
		subtle.ConstantTimeCompare(expected[:], normalized[:]) == 1
}

func cloneRunExecutionPlan(plan ports.RunExecutionPlan) ports.RunExecutionPlan {
	plan.Runtime.ArtifactManifest = append(
		json.RawMessage(nil),
		plan.Runtime.ArtifactManifest...,
	)
	plan.Checker.Config = append(json.RawMessage(nil), plan.Checker.Config...)
	plan.RewardFacts = append(json.RawMessage(nil), plan.RewardFacts...)
	plan.Tests = append([]ports.RunTestSpec(nil), plan.Tests...)
	return plan
}

var (
	_ ports.RunExecutionReader = (*JobRepository)(nil)
)
