package db

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	intake "github.com/huynhanx03/judgify/internal/application/workflow/submissionintake"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/platform/tracing"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/status"
)

func resolveRuntimeProfileID(
	ctx context.Context,
	client *generate.Client,
	runtimeKey string,
	profileVersion string,
) (uuid.UUID, error) {
	rows, err := client.RuntimeProfile.QueryContext(ctx, `
		SELECT id FROM runtime_profiles
		WHERE runtime_key = $1 AND profile_version = $2`,
		runtimeKey, profileVersion,
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("resolve pinned runtime profile: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var id uuid.UUID
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return uuid.Nil, fmt.Errorf("resolve pinned runtime profile: %w", err)
		}
		return uuid.Nil, ports.ErrOperationConflict
	}
	if err := rows.Scan(&id); err != nil {
		return uuid.Nil, fmt.Errorf("resolve pinned runtime profile: %w", err)
	}
	if rows.Next() || rows.Err() != nil || id == uuid.Nil {
		return uuid.Nil, ports.ErrOperationConflict
	}
	return id, nil
}

func insertSubmissionRun(
	ctx context.Context,
	client *generate.Client,
	runID uuid.UUID,
	submissionID uuid.UUID,
	runNumber int64,
	problemVersionID uuid.UUID,
	runtimeProfileID uuid.UUID,
	activatedCapabilityID uuid.UUID,
	executionChecksum [32]byte,
	lane string,
	originCID string,
	originTraceparent string,
	maxAttempts uint32,
	statusID int,
	now time.Time,
) error {
	result, err := client.SubmissionRun.ExecContext(ctx, `
		INSERT INTO submission_runs (
			id, created_at, updated_at, submission_id, run_number,
			problem_version_id, runtime_profile_id, activated_capability_id, execution_checksum,
			lane, base_priority, max_attempts, origin_cid, origin_traceparent, status_id
		) VALUES ($1, $2, $2, $3, $4, $5, $6, $7, $8, $9, 0, $10, $11, NULLIF($12, ''), $13)`,
		runID, now, submissionID, runNumber, problemVersionID,
		runtimeProfileID, activatedCapabilityID, executionChecksum[:], lane, maxAttempts,
		originCID, originTraceparent, statusID,
	)
	if err != nil {
		return fmt.Errorf("insert submission run: %w", err)
	}
	if err := requireOneRow(result); err != nil {
		return fmt.Errorf("insert submission run: %w", err)
	}
	return nil
}

func insertInitialSubmissionRun(
	ctx context.Context,
	client *generate.Client,
	runID uuid.UUID,
	submissionID uuid.UUID,
	accepted intake.AcceptedSubmission,
	executionChecksum [32]byte,
	lane string,
	maxAttempts uint32,
	now time.Time,
) error {
	runtimeProfileID, err := resolveRuntimeProfileID(
		ctx, client, accepted.Command.RuntimeKey,
		accepted.Capability.RuntimeProfileVersion,
	)
	if err != nil {
		return err
	}
	return insertSubmissionRun(
		ctx, client, runID, submissionID, 1,
		accepted.Problem.ProblemVersionID, runtimeProfileID,
		accepted.Capability.ActivatedCapabilityID, executionChecksum,
		lane, accepted.Command.CorrelationID, tracing.CaptureTraceparent(ctx), maxAttempts,
		status.SubmissionQueued, now,
	)
}
