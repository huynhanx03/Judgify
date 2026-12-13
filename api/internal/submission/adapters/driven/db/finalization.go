package db

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	entsql "entgo.io/ent/dialect/sql"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/status"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

type finalizationSQLDatabase interface {
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type FinalizationRepository struct {
	db      finalizationSQLDatabase
	newID   func() uuid.UUID
	journal finalizationJournal
}

func NewFinalizationRepository(
	database finalizationSQLDatabase,
) (*FinalizationRepository, error) {
	if database == nil {
		return nil, ports.ErrFinalizationUnavailable
	}
	return &FinalizationRepository{
		db:      database,
		newID:   uuid.New,
		journal: newDurableFinalizationJournal(),
	}, nil
}

// NewFinalizationRepositoryFromEnt borrows the process SQL pool and never
// closes it. All finalization mutations use one caller-owned raw transaction.
func NewFinalizationRepositoryFromEnt(
	client *dbent.EntClient,
) (*FinalizationRepository, error) {
	if client == nil {
		return nil, ports.ErrFinalizationUnavailable
	}
	driver, ok := client.DialectDriver()
	if !ok {
		return nil, ports.ErrFinalizationUnavailable
	}
	sqlDriver, ok := driver.(*entsql.Driver)
	if !ok || sqlDriver.DB() == nil {
		return nil, ports.ErrFinalizationUnavailable
	}
	return NewFinalizationRepository(sqlDriver.DB())
}

type lockedFinalization struct {
	submissionID      uuid.UUID
	runID             uuid.UUID
	runNumber         int64
	jobState          string
	jobLeaseOwner     sql.NullString
	jobLeaseTokenHash []byte
	jobLeaseUntil     sql.NullTime
	originCID         string
	leaseEpoch        int64

	attemptID             uuid.UUID
	attemptSubmissionID   uuid.UUID
	attemptRunNumber      int64
	attemptRunID          uuid.UUID
	attemptState          string
	attemptLeaseOwner     string
	attemptLeaseTokenHash []byte
	workerID              uuid.UUID
	workerBootID          uuid.UUID
	workerBootCurrent     bool

	userID                        uuid.UUID
	problemID                     uuid.UUID
	problemVersionID              uuid.UUID
	testsetRevisionID             uuid.UUID
	runExecutionChecksum          []byte
	rewardSnapshot                json.RawMessage
	rewardSnapshotChecksum        []byte
	runtimeProfileVersion         string
	compilerVersion               string
	runtimeBootstrapVersion       string
	supervisorProtocolVersion     string
	sandboxImageDigest            string
	artifactManifestChecksum      string
	releaseID                     string
	approvedManifestChecksum      string
	checkerImplementationChecksum string

	submissionVersion    int64
	latestRunNumber      int64
	latestPhase          string
	latestOutcome        sql.NullString
	currentStatusID      int
	activeRunID          uuid.NullUUID
	activeRunNumber      sql.NullInt64
	activeStatusID       sql.NullInt64
	submittedAt          time.Time
	contestID            uuid.NullUUID
	contestProblemID     uuid.NullUUID
	contestPolicyVersion sql.NullInt64
	contestElapsedMS     sql.NullInt64
	contestSequence      sql.NullInt64
}

func (repository *FinalizationRepository) FinalizeContestantEvaluation(
	ctx context.Context,
	request ports.FinalizationRequest,
) (ports.FinalizationResult, error) {
	if repository == nil || repository.db == nil || repository.newID == nil ||
		repository.journal == nil || ctx == nil ||
		request.ExpectedSubmissionVersion < 1 ||
		request.RunResult.Validate() != nil ||
		!request.RunResult.Verdict.Contestant() {
		return ports.FinalizationResult{}, ports.ErrInvalidFinalization
	}
	tx, err := repository.db.BeginTx(
		ctx,
		&sql.TxOptions{Isolation: sql.LevelReadCommitted},
	)
	if err != nil {
		return ports.FinalizationResult{}, fmt.Errorf(
			"begin contestant finalization: %w",
			err,
		)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := lockRewardTimelineForTransition(ctx, tx); err != nil {
		return ports.FinalizationResult{}, err
	}
	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	locked, err := lockFinalization(ctx, tx, request.Lease)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	if locked.jobState == string(entity.DispatchDone) {
		result, duplicateErr := repository.readIdempotentFinalization(
			ctx,
			tx,
			locked,
			request.Lease,
			request.RunResult,
			request.TestResults,
			false,
		)
		if duplicateErr != nil {
			return ports.FinalizationResult{}, duplicateErr
		}
		if err := tx.Commit(); err != nil {
			return ports.FinalizationResult{}, fmt.Errorf(
				"commit contestant finalization replay: %w",
				err,
			)
		}
		return result, nil
	}
	if err := validateLiveFinalizationFence(
		locked,
		request.Lease,
		request.ExpectedSubmissionVersion,
		now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	runID, err := lockSubmissionRun(ctx, tx, request.Lease, now)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	runResult, err := canonicalRunResult(
		locked,
		request.Lease,
		request.RunResult,
		runID,
		now,
	)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := validatePersistedFinalizationResults(
		ctx,
		tx,
		locked,
		runResult,
		request.TestResults,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := insertCompactTestResults(
		ctx, tx, repository.newID, runID, request.TestResults, now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	previous := locked.submissionState()
	next, err := entity.FinishRun(previous, entity.RunCompletion{
		RunNumber: runResult.RunNumber,
		Outcome:   string(runResult.Verdict),
		RunResult: &runResult,
	})
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := updateContestantSubmission(
		ctx,
		tx,
		locked,
		runResult,
		next,
		now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := finishSubmissionRun(
		ctx, tx, runID, int64(request.Lease.Attempt.AttemptNumber),
		runResult.Verdict, runResult.PassedCount, runResult.CompileDiagnosticSummary, now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := adjustAcceptedCounters(
		ctx,
		tx,
		locked,
		runResult.Verdict,
		now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := repository.rebuildContestStanding(
		ctx,
		tx,
		locked,
		now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	solveChange, solveEvent, err := repository.reconcileSolve(
		ctx,
		tx,
		locked,
		now,
	)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := releaseFinalizationCapacity(
		ctx,
		tx,
		request.Lease,
		now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	events, entry, err := repository.contestantJournalRecords(
		ctx,
		locked,
		previous,
		next,
		runResult,
		now,
		solveEvent,
	)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := repository.journal.Append(ctx, tx, events, entry); err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ports.FinalizationResult{}, fmt.Errorf(
			"commit contestant finalization: %w",
			err,
		)
	}
	result := ports.FinalizationResult{
		SubmissionID:         locked.submissionID,
		RunID:                runResult.RunID,
		AggregateVersion:     next.AggregateVersion,
		ActiveVerdictChanged: true,
		FinalizedAt:          now,
		State:                next,
	}
	if solveChange != nil {
		eventID := solveChange.EventID
		result.SolveEventID = &eventID
	}
	return result, nil
}

func lockRewardTimelineForTransition(ctx context.Context, tx *sql.Tx) error {
	var ignored any
	if err := tx.QueryRowContext(
		ctx,
		"SELECT pg_advisory_xact_lock_shared($1)",
		platformtx.RewardTimelineAdvisoryLock,
	).Scan(&ignored); err != nil {
		return fmt.Errorf("lock reward timeline for solve change: %w", err)
	}
	return nil
}

func (repository *FinalizationRepository) FinalizeSystemError(
	ctx context.Context,
	request ports.FatalRunNumberRequest,
) (ports.FinalizationResult, error) {
	if repository == nil || repository.db == nil || repository.newID == nil ||
		repository.journal == nil || ctx == nil ||
		request.ExpectedSubmissionVersion < 1 ||
		request.RunResult.Validate() != nil ||
		request.RunResult.Verdict != entity.VerdictSystemError {
		return ports.FinalizationResult{}, ports.ErrInvalidFinalization
	}
	tx, err := repository.db.BeginTx(
		ctx,
		&sql.TxOptions{Isolation: sql.LevelReadCommitted},
	)
	if err != nil {
		return ports.FinalizationResult{}, fmt.Errorf(
			"begin system-error finalization: %w",
			err,
		)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return ports.FinalizationResult{}, err
	}
	now, err := jobDatabaseNow(ctx, tx)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	locked, err := lockFinalization(ctx, tx, request.Lease)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	if locked.jobState == string(entity.DispatchDead) {
		result, duplicateErr := repository.readIdempotentFinalization(
			ctx,
			tx,
			locked,
			request.Lease,
			request.RunResult,
			nil,
			true,
		)
		if duplicateErr != nil {
			return ports.FinalizationResult{}, duplicateErr
		}
		if err := tx.Commit(); err != nil {
			return ports.FinalizationResult{}, fmt.Errorf(
				"commit system-error finalization replay: %w",
				err,
			)
		}
		return result, nil
	}
	if err := validateLiveFinalizationFence(
		locked,
		request.Lease,
		request.ExpectedSubmissionVersion,
		now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	runID, err := lockSubmissionRun(ctx, tx, request.Lease, now)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	runResult, err := canonicalRunResult(
		locked,
		request.Lease,
		request.RunResult,
		runID,
		now,
	)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	previous := locked.submissionState()
	next, err := entity.FinishRun(previous, entity.RunCompletion{
		RunNumber: runResult.RunNumber,
		Outcome:   string(entity.VerdictSystemError),
		RunResult: &runResult,
	})
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := updateSystemErrorSubmission(
		ctx,
		tx,
		locked,
		runResult,
		next,
		now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := finishSubmissionRun(
		ctx, tx, runID, int64(request.Lease.Attempt.AttemptNumber),
		runResult.Verdict, 0, runResult.CompileDiagnosticSummary, now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := releaseFinalizationCapacity(
		ctx,
		tx,
		request.Lease,
		now,
	); err != nil {
		return ports.FinalizationResult{}, err
	}
	events, entry, err := repository.systemErrorJournalRecords(
		ctx,
		locked,
		previous,
		next,
		runResult,
		request.Failure,
		now,
	)
	if err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := repository.journal.Append(ctx, tx, events, entry); err != nil {
		return ports.FinalizationResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ports.FinalizationResult{}, fmt.Errorf(
			"commit system-error finalization: %w",
			err,
		)
	}
	return ports.FinalizationResult{
		SubmissionID:     locked.submissionID,
		RunID:            runResult.RunID,
		AggregateVersion: next.AggregateVersion,
		FinalizedAt:      now,
		State:            next,
	}, nil
}

func lockFinalization(
	ctx context.Context,
	tx *sql.Tx,
	lease ports.RunLease,
) (lockedFinalization, error) {
	if tx == nil || lease.Dispatch.RunID == uuid.Nil ||
		lease.Attempt.ID == uuid.Nil {
		return lockedFinalization{}, ports.ErrInvalidFinalization
	}

	var value lockedFinalization
	err := tx.QueryRowContext(ctx, `
		SELECT
			 spec.id, spec.submission_id, run.id, spec.run_number,
			CASE
				WHEN run.status_id = $4 THEN 'cancelled'
				WHEN run.status_id = $5 THEN 'dead'
				WHEN run.status_id BETWEEN $6 AND $7 THEN 'done'
				WHEN run.status_id = $8 THEN 'leased'
				WHEN run.retry_at > clock_timestamp() THEN 'retry_wait'
				ELSE 'ready'
			END,
			run.lease_owner, run.lease_token_hash, run.lease_until,
			spec.origin_cid, run.lease_epoch,
			 run.id, spec.submission_id, spec.run_number,
			CASE WHEN run.status_id = $8 THEN 'finalizing' ELSE 'succeeded' END,
			COALESCE(run.lease_owner, ''), run.lease_token_hash,
			COALESCE(run.worker_id, $2::uuid),
			COALESCE(run.worker_boot_id, $3::uuid),
			COALESCE(
				worker.id IS NOT NULL AND NOT EXISTS (
					SELECT 1
					FROM judge_worker_instances AS newer
					WHERE newer.worker_key = worker.worker_key
						AND (
							newer.boot_started_at > worker.boot_started_at
							OR (
								newer.boot_started_at = worker.boot_started_at
								AND newer.id > worker.id
							)
						)
				),
				FALSE
			) AS worker_boot_current,
			spec.user_id, spec.problem_id, spec.problem_version_id,
			spec.testset_revision_id, spec.execution_checksum,
			spec.reward_snapshot, spec.reward_snapshot_checksum,
			spec.runtime_profile_version, spec.compiler_version,
			spec.runtime_bootstrap_version,
			spec.supervisor_protocol_version, spec.sandbox_image_digest,
			spec.artifact_manifest_checksum, spec.release_id,
			spec.approved_release_manifest_checksum, spec.checker_implementation_checksum,
			submission.version,
			(SELECT MAX(latest.run_number) FROM submission_runs AS latest WHERE latest.submission_id = submission.id),
			run.status_id,
			active.id, active.run_number, active.status_id,
			submission.created_at, submission.contest_id,
			submission.contest_problem_id,
			submission.contest_scoring_policy_version,
			submission.contest_elapsed_ms,
			submission.contest_submission_sequence
		FROM submission_run_execution AS spec
		JOIN submission_runs AS run ON run.id = spec.id
		JOIN submissions AS submission ON submission.id = run.submission_id
		LEFT JOIN judge_worker_instances AS worker
			ON worker.id = run.worker_id
			AND worker.boot_id = run.worker_boot_id
		LEFT JOIN LATERAL (
			SELECT candidate.id, candidate.run_number, candidate.status_id
			FROM submission_runs AS candidate
			WHERE candidate.submission_id = submission.id
				AND candidate.status_id BETWEEN $6 AND $7
			ORDER BY candidate.run_number DESC
			LIMIT 1
		) AS active ON TRUE
		WHERE spec.id = $1
		FOR UPDATE OF submission, run`,
		lease.Dispatch.RunID, lease.Attempt.WorkerID, lease.Attempt.WorkerBootID,
		status.SubmissionCancelled, status.SubmissionSystemError,
		status.SubmissionAccepted, status.SubmissionOutputLimitExceeded,
		status.SubmissionJudging,
	).Scan(
		&value.submissionID,
		&value.runID,
		&value.runNumber,
		&value.jobState,
		&value.jobLeaseOwner,
		&value.jobLeaseTokenHash,
		&value.jobLeaseUntil,
		&value.originCID,
		&value.leaseEpoch,
		&value.attemptSubmissionID,
		&value.attemptRunNumber,
		&value.attemptRunID,
		&value.attemptState,
		&value.attemptLeaseOwner,
		&value.attemptLeaseTokenHash,
		&value.workerID,
		&value.workerBootID,
		&value.workerBootCurrent,
		&value.userID,
		&value.problemID,
		&value.problemVersionID,
		&value.testsetRevisionID,
		&value.runExecutionChecksum,
		&value.rewardSnapshot,
		&value.rewardSnapshotChecksum,
		&value.runtimeProfileVersion,
		&value.compilerVersion,
		&value.runtimeBootstrapVersion,
		&value.supervisorProtocolVersion,
		&value.sandboxImageDigest,
		&value.artifactManifestChecksum,
		&value.releaseID,
		&value.approvedManifestChecksum,
		&value.checkerImplementationChecksum,
		&value.submissionVersion,
		&value.latestRunNumber,
		&value.currentStatusID,
		&value.activeRunID,
		&value.activeRunNumber,
		&value.activeStatusID,
		&value.submittedAt,
		&value.contestID,
		&value.contestProblemID,
		&value.contestPolicyVersion,
		&value.contestElapsedMS,
		&value.contestSequence,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return lockedFinalization{}, ports.ErrLeaseLost
	}
	if err != nil {
		return lockedFinalization{}, fmt.Errorf("lock finalization lease: %w", err)
	}
	value.attemptID = attemptIdentity(value.runID, value.leaseEpoch)
	value.latestPhase = finalizationPhase(value.currentStatusID, value.attemptState)
	if outcome := outcomeForStatus(value.currentStatusID); outcome != "" {
		value.latestOutcome = sql.NullString{String: outcome, Valid: true}
	}
	if err := value.validateIdentity(lease); err != nil {
		return lockedFinalization{}, err
	}
	return value, nil
}

func (locked lockedFinalization) validateIdentity(
	lease ports.RunLease,
) error {
	if locked.submissionID != lease.Dispatch.SubmissionID ||
		locked.runID != lease.Dispatch.RunID ||
		locked.runNumber != lease.Dispatch.RunNumber ||
		locked.leaseEpoch != int64(lease.Attempt.AttemptNumber) ||
		locked.attemptID != attemptIdentity(locked.runID, locked.leaseEpoch) ||
		locked.attemptID != lease.Attempt.ID ||
		locked.attemptSubmissionID != lease.Dispatch.SubmissionID ||
		locked.attemptRunNumber != lease.Dispatch.RunNumber ||
		locked.attemptRunID != lease.Dispatch.RunID ||
		locked.jobState == string(entity.DispatchLeased) &&
			(locked.workerID != lease.Attempt.WorkerID ||
				locked.workerBootID != lease.Attempt.WorkerBootID) ||
		locked.originCID != lease.Dispatch.OriginCID ||
		locked.userID != lease.RunExecution.UserID ||
		locked.problemVersionID != lease.RunExecution.ProblemVersionID ||
		locked.testsetRevisionID != lease.RunExecution.TestsetRevisionID ||
		locked.runID != lease.RunExecution.RunID ||
		locked.runtimeProfileVersion != lease.RunExecution.RuntimeProfileVersion ||
		locked.compilerVersion != lease.RunExecution.CompilerVersion ||
		locked.runtimeBootstrapVersion != lease.RunExecution.RuntimeBootstrapVersion ||
		locked.supervisorProtocolVersion != lease.RunExecution.SupervisorProtocol ||
		locked.sandboxImageDigest != lease.RunExecution.SandboxImageDigest ||
		locked.artifactManifestChecksum != lease.RunExecution.ArtifactManifestChecksum ||
		locked.releaseID != lease.RunExecution.ReleaseID ||
		locked.approvedManifestChecksum != lease.RunExecution.ApprovedManifestChecksum ||
		locked.checkerImplementationChecksum != lease.RunExecution.CheckerImplementationChecksum ||
		!bytes.Equal(
			locked.runExecutionChecksum,
			lease.RunExecution.SpecChecksum,
		) ||
		!bytes.Equal(
			locked.rewardSnapshotChecksum,
			lease.RunExecution.RewardSnapshotChecksum,
		) ||
		len(locked.runExecutionChecksum) != sha256.Size ||
		len(locked.rewardSnapshotChecksum) != sha256.Size ||
		locked.problemID == uuid.Nil ||
		locked.userID == uuid.Nil {
		return ports.ErrLeaseLost
	}
	return nil
}

func validateLiveFinalizationFence(
	locked lockedFinalization,
	lease ports.RunLease,
	expectedVersion int64,
	now time.Time,
) error {
	if locked.jobState != string(entity.DispatchLeased) ||
		!locked.jobLeaseOwner.Valid ||
		!locked.jobLeaseUntil.Valid ||
		!constantTimeTextEqual(
			locked.jobLeaseOwner.String,
			lease.LeaseOwner,
		) ||
		!constantTimeTextEqual(
			locked.attemptLeaseOwner,
			lease.LeaseOwner,
		) ||
		len(lease.LeaseToken) != leaseTokenBytes ||
		len(locked.jobLeaseTokenHash) != sha256.Size ||
		len(locked.attemptLeaseTokenHash) != sha256.Size ||
		!locked.workerBootCurrent ||
		!locked.jobLeaseUntil.Time.After(now) ||
		locked.latestRunNumber != locked.runNumber ||
		locked.leaseEpoch != int64(lease.Attempt.AttemptNumber) ||
		locked.latestOutcome.Valid ||
		locked.submissionVersion != expectedVersion {
		return ports.ErrLeaseLost
	}
	hash := sha256.Sum256(lease.LeaseToken)
	if subtle.ConstantTimeCompare(
		hash[:],
		locked.jobLeaseTokenHash,
	) != 1 || subtle.ConstantTimeCompare(
		hash[:],
		locked.attemptLeaseTokenHash,
	) != 1 {
		return ports.ErrLeaseLost
	}
	return nil
}

func canonicalRunResult(
	locked lockedFinalization,
	lease ports.RunLease,
	request entity.RunResult,
	runID uuid.UUID,
	now time.Time,
) (entity.RunResult, error) {
	if runID == uuid.Nil || request.RunID == uuid.Nil ||
		request.SubmissionID != locked.submissionID ||
		request.RunNumber != locked.runNumber ||
		request.RunID != locked.runID ||
		request.ProblemVersionID != locked.problemVersionID ||
		request.TestsetRevisionID != locked.testsetRevisionID {
		return entity.RunResult{}, ports.ErrInvalidFinalization
	}
	if request.WinningAttemptID != nil &&
		*request.WinningAttemptID != lease.Attempt.ID {
		return entity.RunResult{}, ports.ErrInvalidFinalization
	}
	runResult := request
	// The run is the durable identity of one completed evaluation.
	runResult.RunID = runID
	copy(runResult.RunExecutionChecksum[:], locked.runExecutionChecksum)
	runResult.RewardSnapshot = append(
		json.RawMessage(nil),
		locked.rewardSnapshot...,
	)
	copy(
		runResult.RewardSnapshotChecksum[:],
		locked.rewardSnapshotChecksum,
	)
	runResult.RuntimeProfileVersion = locked.runtimeProfileVersion
	runResult.CompilerVersion = locked.compilerVersion
	runResult.RuntimeBootstrapVersion = locked.runtimeBootstrapVersion
	runResult.SupervisorProtocolVersion = locked.supervisorProtocolVersion
	runResult.SandboxImageDigest = locked.sandboxImageDigest
	runResult.ArtifactManifestChecksum = locked.artifactManifestChecksum
	runResult.ReleaseID = locked.releaseID
	runResult.ApprovedReleaseManifestChecksum = locked.approvedManifestChecksum
	runResult.CheckerImplementationChecksum = locked.checkerImplementationChecksum
	runResult.CompletedAt = now.UTC()
	runResult.OriginCID = locked.originCID
	if runResult.Verdict.Contestant() {
		attemptID := lease.Attempt.ID
		runResult.WinningAttemptID = &attemptID
	}
	if runResult.Validate() != nil {
		return entity.RunResult{}, ports.ErrInvalidFinalization
	}
	return runResult, nil
}

func (locked lockedFinalization) submissionState() entity.SubmissionState {
	state := entity.SubmissionState{
		ID:               locked.submissionID,
		LatestRunNumber:  locked.latestRunNumber,
		LatestPhase:      entity.Phase(locked.latestPhase),
		AggregateVersion: locked.submissionVersion,
	}
	if locked.latestOutcome.Valid {
		state.LatestOutcome = locked.latestOutcome.String
	}
	if locked.activeRunID.Valid {
		value := locked.activeRunID.UUID
		state.ActiveRunID = &value
	}
	if locked.activeRunNumber.Valid {
		value := locked.activeRunNumber.Int64
		state.ActiveRunNumber = &value
	}
	if locked.activeStatusID.Valid {
		if activeStatus, ok := status.SubmissionStateByID(int(locked.activeStatusID.Int64)); ok {
			value := entity.Verdict(activeStatus.Code)
			state.ActiveVerdict = &value
		}
	}
	return state
}

func finalizationPhase(statusID int, attemptState string) string {
	switch statusID {
	case status.SubmissionQueued:
		return string(entity.PhaseQueued)
	case status.SubmissionJudging:
		if attemptState == "created" || attemptState == "preparing" {
			return string(entity.PhaseClaimed)
		}
		return attemptState
	case status.SubmissionCancelled:
		return string(entity.PhaseCancelled)
	default:
		return string(entity.PhaseTerminal)
	}
}
