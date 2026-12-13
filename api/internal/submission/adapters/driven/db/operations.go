package db

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/huynhanx03/judgify/internal/platform/correlation"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	"github.com/huynhanx03/judgify/internal/platform/tracing"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/status"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
)

const (
	rejudgeAuditAction          = "submission.rejudge"
	cancelAuditAction           = "submission.cancel"
	rejudgeJobNamespace         = "judgify/submission-rejudge-job/v1"
	maximumOperationReasonBytes = 1024
)

var ErrInvalidSubmissionOperations = errors.New("submission operations: invalid repository operation")

// SubmissionOperationsRepository owns administrative mutation transactions.
// It deliberately uses raw SQL for the complete lock/clone/update sequence:
// Ent models the rows, but the security property is the one SQL transaction
// across submission state, immutable spec, job, event and audit log.
type SubmissionOperationsRepository struct {
	client       *dbent.EntClient
	transactions platformtx.UnitOfWork
	outbox       eventing.OutboxAppender
	audit        audit.Appender
	maxAttempts  uint32
}

func NewSubmissionOperationsRepository(
	client *dbent.EntClient,
	transactions platformtx.UnitOfWork,
	outbox eventing.OutboxAppender,
	auditAppender audit.Appender,
	maxAttempts uint32,
) (*SubmissionOperationsRepository, error) {
	if client == nil || transactions == nil || outbox == nil || auditAppender == nil ||
		maxAttempts < 1 || maxAttempts > maximumInitialRunAttempts {
		return nil, ErrInvalidSubmissionOperations
	}
	return &SubmissionOperationsRepository{
		client: client, transactions: transactions, outbox: outbox,
		audit: auditAppender, maxAttempts: maxAttempts,
	}, nil
}

func (repository *SubmissionOperationsRepository) Rejudge(
	ctx context.Context,
	actor ports.OperationActor,
	command ports.RejudgeCommand,
) (ports.OperationResult, error) {
	if repository == nil || repository.client == nil || repository.transactions == nil ||
		repository.outbox == nil || repository.audit == nil || ctx == nil ||
		!validOperationActorRecord(actor) || !validRejudgeRecord(command) {
		return ports.OperationResult{}, ErrInvalidSubmissionOperations
	}
	ctx = correlation.EnsureContext(ctx)
	var result ports.OperationResult
	err := repository.transactions.Within(ctx, func(txCtx context.Context) error {
		client, err := platformtx.Client(txCtx, nil)
		if err != nil {
			return err
		}
		now, err := operationDatabaseNow(txCtx, client)
		if err != nil {
			return err
		}
		runID := deterministicRejudgeID(command)
		if err := takeOperationCommandLock(txCtx, client, runID); err != nil {
			return err
		}
		if replay, found, replayErr := readRejudgeReplay(txCtx, client, runID, command.SubmissionID); replayErr != nil {
			return replayErr
		} else if found {
			result = replay
			return nil
		}

		locked, err := lockOperationSubmission(txCtx, client, command.SubmissionID)
		if err != nil {
			return err
		}
		if locked.version != command.ExpectedVersion ||
			(locked.phase != string(entity.PhaseTerminal) && locked.phase != string(entity.PhaseCancelled)) {
			return ports.ErrOperationConflict
		}
		spec, err := lockRunNumberSpec(txCtx, client, command.SubmissionID, locked.runNumber)
		if err != nil {
			return err
		}
		if !spec.matchesChecksum(command.SubmissionID, locked.runNumber) {
			return ErrInvalidSubmissionOperations
		}
		if err := spec.pinLatestProblemVersion(txCtx, client); err != nil {
			return err
		}
		nextRunNumber := locked.runNumber + 1
		nextVersion := locked.version + 1
		if nextRunNumber < 2 || nextVersion < 2 {
			return ErrInvalidSubmissionOperations
		}
		nextRunID := runID
		specChecksum, err := spec.checksum(command.SubmissionID, nextRunNumber)
		if err != nil {
			return fmt.Errorf("compute rejudge specification checksum: %w", err)
		}
		lane := "maintenance"
		originCID := correlation.FromContext(txCtx)
		traceparent := tracing.CaptureTraceparent(txCtx)
		runtimeProfileID, err := resolveRuntimeProfileID(
			txCtx, client, spec.runtimeKey, spec.runtimeProfileVersion,
		)
		if err != nil {
			return err
		}
		if err := insertSubmissionRun(
			txCtx, client, nextRunID,
			command.SubmissionID, nextRunNumber, spec.problemVersionID,
			runtimeProfileID, spec.activatedCapabilityID, specChecksum, lane,
			originCID, traceparent, repository.maxAttempts, status.SubmissionQueued, now,
		); err != nil {
			return err
		}
		updated, err := client.Submission.ExecContext(txCtx, `
			UPDATE submissions
			SET version = $2, updated_at = $3
			WHERE id = $1 AND version = $4`,
			command.SubmissionID, nextVersion, now, command.ExpectedVersion,
		)
		if err != nil {
			return fmt.Errorf("queue rejudge run_number: %w", err)
		}
		if affected, affectErr := updated.RowsAffected(); affectErr != nil || affected != 1 {
			return ports.ErrOperationConflict
		}
		if err := repository.appendRejudgeJournal(txCtx, actor, command, nextRunID, "maintenance", nextRunNumber, nextVersion, now); err != nil {
			return err
		}
		result = ports.OperationResult{
			SubmissionID: command.SubmissionID, RunNumber: nextRunNumber,
			AggregateVersion: nextVersion, Phase: entity.PhaseQueued, RunID: &nextRunID,
		}
		return nil
	})
	if err != nil {
		return ports.OperationResult{}, err
	}
	return result, nil
}

func (repository *SubmissionOperationsRepository) Cancel(
	ctx context.Context,
	actor ports.OperationActor,
	command ports.CancelCommand,
) (ports.OperationResult, error) {
	if repository == nil || repository.client == nil || repository.transactions == nil ||
		repository.outbox == nil || repository.audit == nil || ctx == nil ||
		!validOperationActorRecord(actor) || !validCancelRecord(command) {
		return ports.OperationResult{}, ErrInvalidSubmissionOperations
	}
	ctx = correlation.EnsureContext(ctx)
	var result ports.OperationResult
	err := repository.transactions.Within(ctx, func(txCtx context.Context) error {
		client, err := platformtx.Client(txCtx, nil)
		if err != nil {
			return err
		}
		now, err := operationDatabaseNow(txCtx, client)
		if err != nil {
			return err
		}
		locked, err := lockOperationSubmission(txCtx, client, command.SubmissionID)
		if err != nil {
			return err
		}
		if locked.runNumber != command.RunNumber {
			return ports.ErrOperationConflict
		}
		if locked.phase == string(entity.PhaseCancelled) {
			if locked.version < command.ExpectedVersion {
				return ports.ErrOperationConflict
			}
			result = ports.OperationResult{SubmissionID: command.SubmissionID, RunNumber: command.RunNumber, AggregateVersion: locked.version, Phase: entity.PhaseCancelled, Outcome: "cancelled", IdempotentReplay: true}
			return nil
		}
		if locked.version != command.ExpectedVersion || locked.phase == string(entity.PhaseTerminal) {
			return ports.ErrOperationConflict
		}
		job, err := lockRunNumberJob(txCtx, client, command.SubmissionID, command.RunNumber)
		if err != nil {
			return err
		}
		if job.state != string(entity.DispatchReady) && job.state != string(entity.DispatchRetryWait) && job.state != string(entity.DispatchLeased) {
			return ports.ErrOperationConflict
		}
		// A leased job remains fenced until its owner observes the cancelled
		// run_number through Heartbeat. Clearing its lease here would turn a
		// deliberate cancellation into an indistinguishable lease-loss race.
		nextVersion := locked.version + 1
		updated, err := client.Submission.ExecContext(txCtx, `
			UPDATE submissions
			SET version = $2, updated_at = $3
			WHERE id = $1 AND version = $4`,
			command.SubmissionID, nextVersion, now, command.ExpectedVersion,
		)
		if err != nil {
			return fmt.Errorf("cancel submission run_number: %w", err)
		}
		if affected, affectErr := updated.RowsAffected(); affectErr != nil || affected != 1 {
			return ports.ErrOperationConflict
		}
		cancelledRun, err := client.SubmissionRun.ExecContext(txCtx, `
			UPDATE submission_runs
			SET status_id = $3, completed_at = $4, updated_at = $4
			WHERE submission_id = $1 AND run_number = $2
				AND status_id IN ($5, $6)
				AND lease_epoch >= 0`,
			command.SubmissionID, command.RunNumber, status.SubmissionCancelled, now,
			status.SubmissionQueued, status.SubmissionJudging,
		)
		if err != nil {
			return fmt.Errorf("cancel submission run: %w", err)
		}
		if affected, affectErr := cancelledRun.RowsAffected(); affectErr != nil || affected != 1 {
			return ports.ErrOperationConflict
		}
		if err := repository.appendCancelJournal(txCtx, actor, command, job.id, nextVersion, now); err != nil {
			return err
		}
		result = ports.OperationResult{SubmissionID: command.SubmissionID, RunNumber: command.RunNumber, AggregateVersion: nextVersion, Phase: entity.PhaseCancelled, Outcome: "cancelled", RunID: &job.id}
		return nil
	})
	if err != nil {
		return ports.OperationResult{}, err
	}
	return result, nil
}

type lockedOperationSubmission struct {
	version   int64
	runNumber int64
	phase     string
	outcome   string
}

type lockedOperationJob struct {
	id    uuid.UUID
	state string
}

type rerunExecution struct {
	activatedCapabilityID           uuid.UUID
	userID                          uuid.UUID
	problemID                       uuid.UUID
	language                        string
	runtimeKey                      string
	runtimeProfileVersion           string
	compilerVersion                 string
	runtimeBootstrapVersion         string
	sandboxImageDigest              string
	compileCommandID                string
	runCommandID                    string
	artifactManifestVersion         string
	artifactManifestChecksum        string
	artifactManifest                json.RawMessage
	supervisorProtocolVersion       string
	checkerKey                      string
	checkerVersion                  string
	checkerConfig                   json.RawMessage
	releaseID                       string
	approvedReleaseManifestChecksum string
	checkerImplementationChecksum   string
	capabilityProfileHash           string
	rewardSnapshot                  json.RawMessage
	rewardSnapshotChecksum          []byte
	cpuTimeLimitMS                  int
	wallTimeLimitMS                 int
	memoryLimitKB                   int
	outputLimitBytes                int
	processLimit                    int
	compileCPUTimeLimitMS           int
	compileWallTimeLimitMS          int
	totalAttemptWallTimeLimitMS     int
	sourceSHA256                    []byte
	runExecutionProtocol            string
	specChecksum                    []byte
	problemVersionID                uuid.UUID
	testsetRevisionID               uuid.UUID
	testPackageSHA256               []byte
	testCount                       int
}

func (spec rerunExecution) checksum(submissionID uuid.UUID, runNumber int64) ([32]byte, error) {
	rewardChecksum, err := operationDigest(spec.rewardSnapshotChecksum)
	if err != nil {
		return [32]byte{}, err
	}
	sourceChecksum, err := operationDigest(spec.sourceSHA256)
	if err != nil {
		return [32]byte{}, err
	}
	testPackageChecksum, err := operationDigest(spec.testPackageSHA256)
	if err != nil {
		return [32]byte{}, err
	}
	return submissioncontract.ComputeRunExecutionChecksum(submissioncontract.RunExecutionChecksumInput{
		SubmissionID: submissionID, UserID: spec.userID, ProblemID: spec.problemID, RunNumber: runNumber,
		ProblemVersionID: spec.problemVersionID, TestsetRevisionID: spec.testsetRevisionID,
		TestPackageSHA256: testPackageChecksum, TestCount: spec.testCount,
		Language: spec.language, RuntimeKey: spec.runtimeKey, RuntimeProfileVersion: spec.runtimeProfileVersion,
		CompilerVersion: spec.compilerVersion, RuntimeBootstrapVersion: spec.runtimeBootstrapVersion,
		SandboxImageDigest: spec.sandboxImageDigest, CompileCommandID: spec.compileCommandID, RunCommandID: spec.runCommandID,
		ArtifactManifestVersion: spec.artifactManifestVersion, ArtifactManifestChecksum: spec.artifactManifestChecksum,
		ArtifactManifest: append(json.RawMessage(nil), spec.artifactManifest...), SupervisorProtocol: spec.supervisorProtocolVersion,
		CheckerKey: spec.checkerKey, CheckerVersion: spec.checkerVersion, CheckerConfig: append(json.RawMessage(nil), spec.checkerConfig...),
		ReleaseID:                       spec.releaseID,
		ApprovedReleaseManifestChecksum: spec.approvedReleaseManifestChecksum,
		CheckerImplementationChecksum:   spec.checkerImplementationChecksum,
		CapabilityProfileHash:           spec.capabilityProfileHash, RewardSnapshot: append(json.RawMessage(nil), spec.rewardSnapshot...),
		RewardSnapshotChecksum: rewardChecksum, CPUTimeMilliseconds: spec.cpuTimeLimitMS, WallTimeMilliseconds: spec.wallTimeLimitMS,
		MemoryKilobytes: spec.memoryLimitKB, OutputBytes: spec.outputLimitBytes, ProcessCount: spec.processLimit,
		CompileCPUMilliseconds: spec.compileCPUTimeLimitMS, CompileWallMilliseconds: spec.compileWallTimeLimitMS,
		TotalWallMilliseconds: spec.totalAttemptWallTimeLimitMS, SourceSHA256: sourceChecksum, RunExecutionProtocol: spec.runExecutionProtocol,
	})
}

func (spec rerunExecution) matchesChecksum(
	submissionID uuid.UUID,
	runNumber int64,
) bool {
	stored, err := operationDigest(spec.specChecksum)
	if err != nil {
		return false
	}
	computed, err := spec.checksum(submissionID, runNumber)
	return err == nil && subtle.ConstantTimeCompare(stored[:], computed[:]) == 1
}

func operationDigest(value []byte) ([32]byte, error) {
	if len(value) != sha256.Size {
		return [32]byte{}, ErrInvalidSubmissionOperations
	}
	var result [32]byte
	copy(result[:], value)
	if result == ([32]byte{}) {
		return [32]byte{}, ErrInvalidSubmissionOperations
	}
	return result, nil
}

func operationDatabaseNow(ctx context.Context, client *generate.Client) (time.Time, error) {
	rows, err := client.Submission.QueryContext(ctx, `SELECT clock_timestamp()`)
	if err != nil {
		return time.Time{}, fmt.Errorf("read operation database clock: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return time.Time{}, err
		}
		return time.Time{}, ErrInvalidSubmissionOperations
	}
	var now time.Time
	if err := rows.Scan(&now); err != nil || now.IsZero() {
		return time.Time{}, ErrInvalidSubmissionOperations
	}
	if rows.Next() || rows.Err() != nil {
		return time.Time{}, ErrInvalidSubmissionOperations
	}
	return now.UTC(), nil
}

// takeOperationCommandLock serializes exact-command replays before the first
// receipt lookup. Without it, two concurrent requests could both observe no
// deterministic job and one would incorrectly receive a stale-state conflict
// instead of the committed idempotent result.
func takeOperationCommandLock(ctx context.Context, client *generate.Client, runID uuid.UUID) error {
	if runID == uuid.Nil {
		return ErrInvalidSubmissionOperations
	}
	rows, err := client.Submission.QueryContext(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended($1, 7415110))`, runID.String())
	if err != nil {
		return fmt.Errorf("lock rejudge command: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return ErrInvalidSubmissionOperations
	}
	if rows.Err() != nil || rows.Next() || rows.Err() != nil {
		return ErrInvalidSubmissionOperations
	}
	return nil
}

func readRejudgeReplay(
	ctx context.Context,
	client *generate.Client,
	runID uuid.UUID,
	submissionID uuid.UUID,
) (ports.OperationResult, bool, error) {
	rows, err := client.Submission.QueryContext(ctx, `
		SELECT spec.submission_id, run.run_number, submission.version,
			run.status_id
		FROM submission_run_execution AS spec
		JOIN submissions AS submission ON submission.id = spec.submission_id
		JOIN submission_runs AS run
		  ON run.submission_id = submission.id
		 AND run.run_number = spec.run_number
		WHERE spec.id = $1
		FOR SHARE OF submission, run`, runID)
	if err != nil {
		return ports.OperationResult{}, false, fmt.Errorf("read rejudge replay: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return ports.OperationResult{}, false, rows.Err()
	}
	var storedSubmissionID uuid.UUID
	var result ports.OperationResult
	var statusID int
	if err := rows.Scan(&storedSubmissionID, &result.RunNumber, &result.AggregateVersion, &statusID); err != nil {
		return ports.OperationResult{}, false, fmt.Errorf("scan rejudge replay: %w", err)
	}
	if rows.Next() || rows.Err() != nil {
		return ports.OperationResult{}, false, ErrInvalidSubmissionOperations
	}
	if storedSubmissionID != submissionID {
		return ports.OperationResult{}, false, ports.ErrOperationConflict
	}
	result.SubmissionID = submissionID
	result.Phase = phaseForStatus(statusID)
	result.Outcome = outcomeForStatus(statusID)
	result.RunID = &runID
	result.IdempotentReplay = true
	return result, true, nil
}

func lockOperationSubmission(
	ctx context.Context,
	client *generate.Client,
	submissionID uuid.UUID,
) (lockedOperationSubmission, error) {
	rows, err := client.Submission.QueryContext(ctx, `
		SELECT submission.version, latest.run_number, latest.status_id
		FROM submissions AS submission
		JOIN LATERAL (
			SELECT run_number, status_id
			FROM submission_runs
			WHERE submission_id = submission.id
			ORDER BY run_number DESC
			LIMIT 1
		) AS latest ON TRUE
		WHERE submission.id = $1
		FOR UPDATE OF submission`, submissionID)
	if err != nil {
		return lockedOperationSubmission{}, fmt.Errorf("lock submission operation: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return lockedOperationSubmission{}, err
		}
		return lockedOperationSubmission{}, ports.ErrOperationConflict
	}
	var value lockedOperationSubmission
	var statusID int
	if err := rows.Scan(&value.version, &value.runNumber, &statusID); err != nil {
		return lockedOperationSubmission{}, fmt.Errorf("scan locked submission operation: %w", err)
	}
	value.phase = string(phaseForStatus(statusID))
	value.outcome = outcomeForStatus(statusID)
	if rows.Next() || rows.Err() != nil || value.version < 1 || value.runNumber < 1 {
		return lockedOperationSubmission{}, ErrInvalidSubmissionOperations
	}
	return value, nil
}

func lockRunNumberJob(
	ctx context.Context,
	client *generate.Client,
	submissionID uuid.UUID,
	runNumber int64,
) (lockedOperationJob, error) {
	rows, err := client.Submission.QueryContext(ctx, `
		SELECT spec.id,
			CASE
				WHEN run.status_id = $3 THEN 'cancelled'
				WHEN run.status_id = $4 THEN 'dead'
				WHEN run.status_id BETWEEN $5 AND $6 THEN 'done'
				WHEN run.status_id = $7 THEN 'leased'
				WHEN run.retry_at > clock_timestamp() THEN 'retry_wait'
				ELSE 'ready'
			END
		FROM submission_run_execution AS spec
		JOIN submission_runs AS run
		  ON run.submission_id = spec.submission_id AND run.run_number = spec.run_number
		WHERE spec.submission_id = $1 AND spec.run_number = $2
		FOR UPDATE OF run`, submissionID, runNumber,
		status.SubmissionCancelled, status.SubmissionSystemError,
		status.SubmissionAccepted, status.SubmissionOutputLimitExceeded,
		status.SubmissionJudging)
	if err != nil {
		return lockedOperationJob{}, fmt.Errorf("lock submission judge job: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return lockedOperationJob{}, err
		}
		return lockedOperationJob{}, ports.ErrOperationConflict
	}
	var value lockedOperationJob
	if err := rows.Scan(&value.id, &value.state); err != nil || value.id == uuid.Nil {
		return lockedOperationJob{}, ErrInvalidSubmissionOperations
	}
	if rows.Next() || rows.Err() != nil {
		return lockedOperationJob{}, ErrInvalidSubmissionOperations
	}
	return value, nil
}

func lockRunNumberSpec(
	ctx context.Context,
	client *generate.Client,
	submissionID uuid.UUID,
	runNumber int64,
) (rerunExecution, error) {
	rows, err := client.Submission.QueryContext(ctx, `
		SELECT activation.id, spec.user_id, spec.problem_id, spec.problem_version_id,
			spec.testset_revision_id, spec.test_package_sha256, spec.test_count,
			spec.language, spec.runtime_key,
			spec.runtime_profile_version, spec.compiler_version,
			spec.runtime_bootstrap_version, spec.sandbox_image_digest,
			spec.compile_command_id, spec.run_command_id,
			spec.artifact_manifest_version, spec.artifact_manifest_checksum,
			spec.artifact_manifest, spec.supervisor_protocol_version,
			spec.checker_key, spec.checker_version, spec.checker_config,
			spec.release_id, spec.approved_release_manifest_checksum,
			spec.checker_implementation_checksum, spec.capability_profile_hash,
			spec.reward_snapshot, spec.reward_snapshot_checksum,
			spec.cpu_time_limit_ms, spec.wall_time_limit_ms,
			spec.memory_limit_kb, spec.output_limit_bytes, spec.process_limit,
			spec.compile_cpu_time_limit_ms, spec.compile_wall_time_limit_ms,
			spec.total_attempt_wall_time_limit_ms, submission.source_code,
			spec.run_execution_protocol, spec.execution_checksum
		FROM submission_run_execution AS spec
		JOIN submissions AS submission ON submission.id = spec.submission_id
		JOIN activated_judge_capabilities AS activation
		  ON activation.release_id = spec.release_id
		 AND activation.approved_release_manifest_checksum =
			spec.approved_release_manifest_checksum
		 AND activation.state = 'active'
		 AND activation.retired_at IS NULL
		 AND activation.run_execution_protocol = spec.run_execution_protocol
		 AND activation.runtime_key = spec.runtime_key
		 AND activation.runtime_profile_version = spec.runtime_profile_version
		 AND activation.compiler_version = spec.compiler_version
		 AND activation.runtime_bootstrap_version =
			spec.runtime_bootstrap_version
		 AND activation.compile_command_id = spec.compile_command_id
		 AND activation.run_command_id = spec.run_command_id
		 AND activation.image_digest = spec.sandbox_image_digest
		 AND activation.manifest_version = spec.artifact_manifest_version
		 AND activation.manifest_checksum = spec.artifact_manifest_checksum
		 AND activation.supervisor_protocol =
			spec.supervisor_protocol_version
		 AND activation.checker_key = spec.checker_key
		 AND activation.checker_version = spec.checker_version
		 AND activation.checker_implementation_checksum =
			spec.checker_implementation_checksum
		 AND activation.capability_profile_hash = spec.capability_profile_hash
		WHERE spec.submission_id = $1 AND spec.run_number = $2
		-- activated_judge_capabilities is mutable (state transitions) and must be
		-- locked to confirm the activation is still active.
		FOR SHARE OF activation`, submissionID, runNumber)
	if err != nil {
		return rerunExecution{}, fmt.Errorf("lock previous judge specification: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return rerunExecution{}, err
		}
		return rerunExecution{}, ports.ErrOperationConflict
	}
	var value rerunExecution
	var sourceCode string
	if err := rows.Scan(
		&value.activatedCapabilityID, &value.userID, &value.problemID, &value.problemVersionID, &value.testsetRevisionID,
		&value.testPackageSHA256, &value.testCount, &value.language,
		&value.runtimeKey, &value.runtimeProfileVersion, &value.compilerVersion,
		&value.runtimeBootstrapVersion, &value.sandboxImageDigest, &value.compileCommandID,
		&value.runCommandID, &value.artifactManifestVersion, &value.artifactManifestChecksum,
		&value.artifactManifest, &value.supervisorProtocolVersion, &value.checkerKey, &value.checkerVersion,
		&value.checkerConfig, &value.releaseID,
		&value.approvedReleaseManifestChecksum,
		&value.checkerImplementationChecksum,
		&value.capabilityProfileHash, &value.rewardSnapshot,
		&value.rewardSnapshotChecksum, &value.cpuTimeLimitMS, &value.wallTimeLimitMS,
		&value.memoryLimitKB, &value.outputLimitBytes, &value.processLimit,
		&value.compileCPUTimeLimitMS, &value.compileWallTimeLimitMS,
		&value.totalAttemptWallTimeLimitMS, &sourceCode, &value.runExecutionProtocol,
		&value.specChecksum,
	); err != nil {
		return rerunExecution{}, fmt.Errorf("scan previous judge specification: %w", err)
	}
	sourceChecksum := sha256.Sum256([]byte(sourceCode))
	value.sourceSHA256 = sourceChecksum[:]
	if rows.Next() || rows.Err() != nil {
		return rerunExecution{}, ErrInvalidSubmissionOperations
	}
	return value, nil
}

func (repository *SubmissionOperationsRepository) appendRejudgeJournal(
	ctx context.Context,
	actor ports.OperationActor,
	command ports.RejudgeCommand,
	runID uuid.UUID,
	lane string,
	runNumber int64,
	version int64,
	now time.Time,
) error {
	eventID := derivedOperationID(runID, "event")
	payload, err := json.Marshal(submissioncontract.SubmissionQueuedV1{
		SubmissionID: command.SubmissionID, RunNumber: runNumber, RunID: runID,
		Lane: lane, QueuedAt: now.UTC().Format(time.RFC3339Nano),
		CID: correlation.FromContext(ctx),
	})
	if err != nil {
		return fmt.Errorf("encode rejudge queued event: %w", err)
	}
	if err := repository.outbox.Append(ctx, eventing.Event{
		ID: eventID, Type: submissioncontract.EventSubmissionQueuedV1,
		AggregateType: submissioncontract.AggregateSubmission, AggregateID: command.SubmissionID,
		AggregateVersion: version, CorrelationID: correlation.FromContext(ctx), Payload: payload, OccurredAt: now,
	}, eventing.Event{
		ID:            derivedOperationID(runID, "dispatch-event"),
		Type:          submissioncontract.EventRunDispatchRequestedV1,
		AggregateType: submissioncontract.AggregateSubmission, AggregateID: command.SubmissionID,
		AggregateVersion: version, CorrelationID: correlation.FromContext(ctx),
		Traceparent: tracing.CaptureTraceparent(ctx), Payload: payload, OccurredAt: now,
	}); err != nil {
		return fmt.Errorf("append rejudge outbox events: %w", err)
	}
	if _, err := repository.audit.Append(ctx, audit.Entry{
		ID: derivedOperationID(runID, "audit"), ActorUserID: &actor.UserID, ActorSessionID: actor.SessionID,
		Action: rejudgeAuditAction, Resource: submissioncontract.AggregateSubmission,
		ResourceID: command.SubmissionID.String(), Reason: command.Reason,
		Before:        map[string]any{"run_number": runNumber - 1, "version": version - 1},
		After:         map[string]any{"run_number": runNumber, "version": version, "run_id": runID.String()},
		CorrelationID: correlation.FromContext(ctx), OccurredAt: now,
	}); err != nil {
		return fmt.Errorf("append rejudge audit: %w", err)
	}
	return nil
}

func (repository *SubmissionOperationsRepository) appendCancelJournal(
	ctx context.Context,
	actor ports.OperationActor,
	command ports.CancelCommand,
	runID uuid.UUID,
	version int64,
	now time.Time,
) error {
	eventID := derivedOperationID(runID, "cancel-event")
	payload, err := json.Marshal(struct {
		SubmissionID uuid.UUID `json:"submission_id"`
		RunNumber    int64     `json:"run_number"`
		RunID        uuid.UUID `json:"run_id"`
		Phase        string    `json:"phase"`
		OccurredAt   string    `json:"occurred_at"`
		CID          string    `json:"cid"`
	}{
		SubmissionID: command.SubmissionID, RunNumber: command.RunNumber, RunID: runID,
		Phase: string(entity.PhaseCancelled), OccurredAt: now.UTC().Format(time.RFC3339Nano), CID: correlation.FromContext(ctx),
	})
	if err != nil {
		return fmt.Errorf("encode submission cancellation event: %w", err)
	}
	if err := repository.outbox.Append(ctx, eventing.Event{
		ID: eventID, Type: submissioncontract.EventSubmissionCancelledV1,
		AggregateType: submissioncontract.AggregateSubmission, AggregateID: command.SubmissionID,
		AggregateVersion: version, CorrelationID: correlation.FromContext(ctx), Payload: payload, OccurredAt: now,
	}); err != nil {
		return fmt.Errorf("append cancellation outbox event: %w", err)
	}
	if _, err := repository.audit.Append(ctx, audit.Entry{
		ID: derivedOperationID(runID, "cancel-audit"), ActorUserID: &actor.UserID, ActorSessionID: actor.SessionID,
		Action: cancelAuditAction, Resource: submissioncontract.AggregateSubmission,
		ResourceID: command.SubmissionID.String(), Reason: command.Reason,
		Before:        map[string]any{"run_number": command.RunNumber, "version": version - 1, "phase": "active"},
		After:         map[string]any{"run_number": command.RunNumber, "version": version, "phase": string(entity.PhaseCancelled), "run_id": runID.String()},
		CorrelationID: correlation.FromContext(ctx), OccurredAt: now,
	}); err != nil {
		return fmt.Errorf("append cancellation audit: %w", err)
	}
	return nil
}

func deterministicRejudgeID(command ports.RejudgeCommand) uuid.UUID {
	encoded := make([]byte, 0, len(rejudgeJobNamespace)+16+16+8+len(command.Reason))
	encoded = append(encoded, rejudgeJobNamespace...)
	encoded = append(encoded, command.SubmissionID[:]...)
	encoded = append(encoded, command.IdempotencyKey[:]...)
	var version [8]byte
	binary.BigEndian.PutUint64(version[:], uint64(command.ExpectedVersion))
	encoded = append(encoded, version[:]...)
	encoded = append(encoded, command.Reason...)
	return uuid.NewSHA1(uuid.NameSpaceOID, encoded)
}

func derivedOperationID(parent uuid.UUID, purpose string) uuid.UUID {
	return uuid.NewSHA1(parent, []byte(purpose))
}

func validOperationActorRecord(actor ports.OperationActor) bool {
	return actor.UserID != uuid.Nil && (actor.SessionID == nil || *actor.SessionID != uuid.Nil)
}

func validRejudgeRecord(command ports.RejudgeCommand) bool {
	return command.SubmissionID != uuid.Nil && command.ExpectedVersion > 0 && command.IdempotencyKey != uuid.Nil && validOperationReasonRecord(command.Reason)
}

func validCancelRecord(command ports.CancelCommand) bool {
	return command.SubmissionID != uuid.Nil && command.RunNumber > 0 && command.ExpectedVersion > 0 && validOperationReasonRecord(command.Reason)
}

func validOperationReasonRecord(reason string) bool {
	if len(reason) == 0 || len(reason) > maximumOperationReasonBytes || strings.TrimSpace(reason) == "" || !utf8.ValidString(reason) {
		return false
	}
	for _, character := range reason {
		if unicode.IsControl(character) || unicode.In(character, unicode.Cf) {
			return false
		}
	}
	return true
}

var _ ports.SubmissionOperationsRepository = (*SubmissionOperationsRepository)(nil)
