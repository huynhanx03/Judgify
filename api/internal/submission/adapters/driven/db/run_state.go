package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/status"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
)

func claimSubmissionRun(
	ctx context.Context,
	tx *sql.Tx,
	submissionID uuid.UUID,
	runNumber int64,
	attempt int64,
	leaseUntil time.Time,
	leaseOwner string,
	leaseTokenHash []byte,
	workerID uuid.UUID,
	workerBootID uuid.UUID,
	now time.Time,
) error {
	var epoch int64
	err := tx.QueryRowContext(ctx, `
		UPDATE submission_runs
		SET status_id = $4, attempt_count = $3, lease_epoch = lease_epoch + 1,
			lease_until = $5, lease_owner = $6, lease_token_hash = $7,
			worker_id = $8, worker_boot_id = $9, heartbeat_at = $10,
			retry_at = NULL, started_at = COALESCE(started_at, $10), updated_at = $10
		WHERE submission_id = $1 AND run_number = $2
			AND status_id = $11 AND lease_epoch = $3 - 1
		RETURNING lease_epoch`,
		submissionID, runNumber, attempt, status.SubmissionJudging,
		leaseUntil, leaseOwner, leaseTokenHash, workerID, workerBootID, now,
		status.SubmissionQueued,
	).Scan(&epoch)
	if errors.Is(err, sql.ErrNoRows) || err == nil && epoch != attempt {
		return ports.ErrLeaseLost
	}
	if err != nil {
		return fmt.Errorf("claim submission run: %w", err)
	}
	return nil
}

func queueSubmissionRun(
	ctx context.Context,
	tx *sql.Tx,
	submissionID uuid.UUID,
	runNumber int64,
	retryAt time.Time,
	now time.Time,
) error {
	var retryDeadline any
	if !retryAt.IsZero() {
		retryDeadline = retryAt.UTC()
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE submission_runs
		SET status_id = $3, lease_until = NULL, lease_owner = NULL,
			lease_token_hash = NULL, worker_id = NULL, worker_boot_id = NULL,
			heartbeat_at = NULL, retry_at = $4, updated_at = $5
		WHERE submission_id = $1 AND run_number = $2 AND status_id = $6`,
		submissionID, runNumber, status.SubmissionQueued, retryDeadline, now,
		status.SubmissionJudging,
	)
	if err != nil {
		return fmt.Errorf("requeue submission run: %w", err)
	}
	if affected, affectErr := result.RowsAffected(); affectErr != nil || affected != 1 {
		return ports.ErrLeaseLost
	}
	return nil
}

func clearCancelledRunLease(
	ctx context.Context,
	tx *sql.Tx,
	runID uuid.UUID,
	epoch int64,
	leaseTokenHash []byte,
	now time.Time,
) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE submission_runs
		SET lease_until = NULL, lease_owner = NULL, lease_token_hash = NULL,
			worker_id = NULL, worker_boot_id = NULL, heartbeat_at = NULL,
			updated_at = $4
		WHERE id = $1 AND lease_epoch = $2 AND status_id = $5
			AND lease_token_hash = $3`,
		runID, epoch, leaseTokenHash, now, status.SubmissionCancelled,
	)
	if err != nil {
		return fmt.Errorf("close cancelled run lease: %w", err)
	}
	if affected, affectErr := result.RowsAffected(); affectErr != nil || affected != 1 {
		return ports.ErrLeaseLost
	}
	return nil
}

func finishSubmissionRun(
	ctx context.Context,
	tx *sql.Tx,
	runID uuid.UUID,
	epoch int64,
	verdict entity.Verdict,
	passedCount int,
	diagnostic *string,
	now time.Time,
) error {
	statusID, ok := statusIDForVerdict(verdict)
	if !ok || runID == uuid.Nil || epoch < 1 || passedCount < 0 ||
		diagnostic != nil && (len(*diagnostic) == 0 ||
			len(*diagnostic) > entity.MaximumJudgeDiagnosticBytes) {
		return ports.ErrInvalidFinalization
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE submission_runs
		SET status_id = $3, passed_count = $4, lease_until = NULL,
			lease_owner = NULL, lease_token_hash = NULL, worker_id = NULL,
			worker_boot_id = NULL, heartbeat_at = NULL, retry_at = NULL,
			compile_diagnostic_summary = $5,
			completed_at = $6, updated_at = $6
		WHERE id = $1 AND status_id = $7 AND lease_epoch = $2`,
		runID, epoch, statusID, passedCount, diagnostic, now, status.SubmissionJudging,
	)
	if err != nil {
		return fmt.Errorf("finalize submission run: %w", err)
	}
	if affected, affectErr := result.RowsAffected(); affectErr != nil || affected != 1 {
		return ports.ErrLeaseLost
	}
	return nil
}

func failExpiredSubmissionRun(
	ctx context.Context,
	tx *sql.Tx,
	submissionID uuid.UUID,
	runNumber int64,
	attempt int64,
	now time.Time,
) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE submission_runs
		SET status_id = $4, lease_until = NULL, lease_owner = NULL,
			lease_token_hash = NULL, worker_id = NULL, worker_boot_id = NULL,
			heartbeat_at = NULL, retry_at = NULL, completed_at = $5, updated_at = $5
		WHERE submission_id = $1 AND run_number = $2
			AND attempt_count = $3 AND lease_epoch = $3 AND status_id = $6`,
		submissionID, runNumber, attempt, status.SubmissionSystemError,
		now, status.SubmissionJudging,
	)
	if err != nil {
		return fmt.Errorf("fail exhausted submission run: %w", err)
	}
	if affected, affectErr := result.RowsAffected(); affectErr != nil || affected != 1 {
		return ports.ErrLeaseLost
	}
	return nil
}

func statusIDForVerdict(verdict entity.Verdict) (int, bool) {
	switch verdict {
	case entity.VerdictAccepted:
		return status.SubmissionAccepted, true
	case entity.VerdictWrongAnswer:
		return status.SubmissionWrongAnswer, true
	case entity.VerdictCompileError:
		return status.SubmissionCompileError, true
	case entity.VerdictRuntimeError:
		return status.SubmissionRuntimeError, true
	case entity.VerdictTimeLimitExceeded:
		return status.SubmissionTimeLimitExceeded, true
	case entity.VerdictMemoryLimitExceeded:
		return status.SubmissionMemoryLimitExceeded, true
	case entity.VerdictProcessLimitExceeded:
		return status.SubmissionProcessLimitExceeded, true
	case entity.VerdictOutputLimitExceeded:
		return status.SubmissionOutputLimitExceeded, true
	case entity.VerdictSystemError:
		return status.SubmissionSystemError, true
	default:
		return 0, false
	}
}
