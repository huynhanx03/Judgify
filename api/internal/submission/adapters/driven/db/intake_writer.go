package db

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/platform/correlation"

	intake "github.com/huynhanx03/judgify/internal/application/workflow/submissionintake"
	contestcontract "github.com/huynhanx03/judgify/internal/contest/contract"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	"github.com/huynhanx03/judgify/internal/platform/tracing"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
	"github.com/huynhanx03/judgify/pkg/judging"
)

const (
	maximumInitialRunAttempts = 100

	contestRegistrationAggregateType = contestcontract.AggregateRegistration
	contestRegistrationChangedV1     = contestcontract.EventRegistrationChangedV1
	implicitRegistrationAuditReason  = "implicit open-contest registration during submission admission"
)

type DurableIntakeWriter struct {
	client      *dbent.EntClient
	outbox      eventing.OutboxAppender
	audit       audit.Appender
	maxAttempts uint32
	newID       func() (uuid.UUID, error)
}

func NewDurableIntakeWriter(
	client *dbent.EntClient,
	outbox eventing.OutboxAppender,
	auditAppender audit.Appender,
	maxAttempts uint32,
) (*DurableIntakeWriter, error) {
	if client == nil || outbox == nil || auditAppender == nil ||
		maxAttempts < 1 || maxAttempts > maximumInitialRunAttempts {
		return nil, intake.ErrPersistence
	}
	return &DurableIntakeWriter{
		client:      client,
		outbox:      outbox,
		audit:       auditAppender,
		maxAttempts: maxAttempts,
		newID:       uuid.NewV7,
	}, nil
}

func (writer *DurableIntakeWriter) Persist(
	ctx context.Context,
	accepted intake.AcceptedSubmission,
) (intake.Result, error) {
	if writer == nil || writer.client == nil || writer.outbox == nil ||
		writer.audit == nil || writer.newID == nil || ctx == nil ||
		!validAcceptedSubmission(accepted) {
		return intake.Result{}, intake.ErrPersistence
	}
	if _, err := platformtx.Client(ctx, nil); err != nil {
		return intake.Result{}, err
	}

	submissionID, err := writer.newID()
	if err != nil {
		return intake.Result{}, fmt.Errorf(
			"create durable submission identity: %w",
			err,
		)
	}
	runID, err := writer.newID()
	if err != nil {
		return intake.Result{}, fmt.Errorf("create submission run identity: %w", err)
	}
	queuedEventID, err := writer.newID()
	if err != nil {
		return intake.Result{}, fmt.Errorf(
			"create submission event identity: %w",
			err,
		)
	}
	dispatchEventID, err := writer.newID()
	if err != nil {
		return intake.Result{}, fmt.Errorf("create judge dispatch event identity: %w", err)
	}
	if submissionID == uuid.Nil || runID == uuid.Nil || queuedEventID == uuid.Nil || dispatchEventID == uuid.Nil {
		return intake.Result{}, intake.ErrPersistence
	}

	specChecksum, err := submissioncontract.ComputeRunExecutionChecksum(
		runExecutionChecksumInput(submissionID, accepted),
	)
	if err != nil {
		return intake.Result{}, errors.Join(intake.ErrPersistence, err)
	}
	client := writer.client.DB(ctx)
	lane := "regular"
	if accepted.Contest != nil {
		lane = accepted.Contest.Lane
	}
	if err := insertDurableSubmission(
		ctx,
		client,
		submissionID,
		accepted,
	); err != nil {
		return intake.Result{}, err
	}
	if err := insertInitialSubmissionRun(
		ctx, client, runID, submissionID, accepted, specChecksum, lane,
		writer.maxAttempts, accepted.SubmittedAt,
	); err != nil {
		return intake.Result{}, err
	}
	if err := incrementDurableSubmissionCounters(
		ctx,
		client,
		accepted.Command.UserID,
		accepted.Command.ProblemID,
		accepted.SubmittedAt,
	); err != nil {
		return intake.Result{}, err
	}
	queuedPayload, err := json.Marshal(submissioncontract.SubmissionQueuedV1{
		SubmissionID: submissionID,
		RunNumber:    1,
		RunID:        runID,
		Lane:         lane,
		QueuedAt:     accepted.SubmittedAt.UTC().Format(time.RFC3339Nano),
		CID:          accepted.Command.CorrelationID,
	})
	if err != nil {
		return intake.Result{}, fmt.Errorf(
			"encode submission queued event: %w",
			err,
		)
	}
	events := []eventing.Event{{
		ID:               queuedEventID,
		Type:             submissioncontract.EventSubmissionQueuedV1,
		AggregateType:    submissioncontract.AggregateSubmission,
		AggregateID:      submissionID,
		AggregateVersion: 1,
		CorrelationID:    accepted.Command.CorrelationID,
		Payload:          queuedPayload,
		OccurredAt:       accepted.SubmittedAt,
	}, {
		ID:               dispatchEventID,
		Type:             submissioncontract.EventRunDispatchRequestedV1,
		AggregateType:    submissioncontract.AggregateSubmission,
		AggregateID:      submissionID,
		AggregateVersion: 1,
		CorrelationID:    accepted.Command.CorrelationID,
		Traceparent:      tracing.CaptureTraceparent(ctx),
		Payload:          queuedPayload,
		OccurredAt:       accepted.SubmittedAt,
	}}
	registrationEvent, exists, err := writer.registrationEffect(
		ctx,
		accepted,
	)
	if err != nil {
		return intake.Result{}, err
	}
	if exists {
		events = append(events, registrationEvent)
	}
	if err := writer.outbox.Append(ctx, events...); err != nil {
		return intake.Result{}, fmt.Errorf(
			"append durable submission events: %w",
			err,
		)
	}

	result := intake.Result{
		SubmissionID:     submissionID,
		RunNumber:        1,
		Phase:            entity.PhaseQueued,
		AggregateVersion: 1,
		SubmittedAt:      accepted.SubmittedAt,
		CorrelationID:    accepted.Command.CorrelationID,
	}
	if accepted.Contest != nil {
		sequence := accepted.Contest.ContestSubmissionSequence
		result.ContestSequence = &sequence
	}
	return result, nil
}

func (writer *DurableIntakeWriter) registrationEffect(
	ctx context.Context,
	accepted intake.AcceptedSubmission,
) (eventing.Event, bool, error) {
	if accepted.Contest == nil ||
		accepted.Contest.ImplicitRegistrationChange == nil {
		return eventing.Event{}, false, nil
	}
	change := accepted.Contest.ImplicitRegistrationChange
	if change.ContestID != accepted.Contest.ContestID ||
		change.RegistrationID == uuid.Nil ||
		change.UserID != accepted.Command.UserID ||
		change.RegistrationVersion < 1 ||
		change.ToStatus != "registered" ||
		change.Source != "implicit_open" ||
		change.ActorUserID == nil ||
		*change.ActorUserID != accepted.Command.UserID ||
		change.OccurredAt.IsZero() {
		return eventing.Event{}, false, intake.ErrPersistence
	}
	eventID, err := writer.newID()
	if err != nil {
		return eventing.Event{}, false, fmt.Errorf(
			"create implicit registration event identity: %w",
			err,
		)
	}
	if eventID == uuid.Nil {
		return eventing.Event{}, false, intake.ErrPersistence
	}
	payload, err := json.Marshal(struct {
		ContestID      uuid.UUID `json:"contest_id"`
		RegistrationID uuid.UUID `json:"registration_id"`
		UserID         uuid.UUID `json:"user_id"`
		Status         string    `json:"status"`
		Source         string    `json:"source"`
		Version        int64     `json:"version"`
		OccurredAt     string    `json:"occurred_at"`
	}{
		ContestID:      change.ContestID,
		RegistrationID: change.RegistrationID,
		UserID:         change.UserID,
		Status:         string(change.ToStatus),
		Source:         string(change.Source),
		Version:        change.RegistrationVersion,
		OccurredAt:     change.OccurredAt.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return eventing.Event{}, false, fmt.Errorf(
			"encode implicit registration event: %w",
			err,
		)
	}
	actorID := *change.ActorUserID
	if _, err := writer.audit.Append(ctx, audit.Entry{
		ID:             eventID,
		ActorUserID:    &actorID,
		ActorSessionID: change.ActorSessionID,
		Action:         contestRegistrationChangedV1,
		Resource:       contestRegistrationAggregateType,
		ResourceID:     change.RegistrationID.String(),
		Reason:         implicitRegistrationAuditReason,
		Before: map[string]any{
			"status":  change.FromStatus,
			"version": change.RegistrationVersion - 1,
		},
		After: map[string]any{
			"status":  change.ToStatus,
			"source":  change.Source,
			"version": change.RegistrationVersion,
		},
		CorrelationID: accepted.Command.CorrelationID,
		OccurredAt:    change.OccurredAt,
	}); err != nil {
		return eventing.Event{}, false, fmt.Errorf(
			"append implicit registration audit: %w",
			err,
		)
	}
	return eventing.Event{
		ID:               eventID,
		Type:             contestRegistrationChangedV1,
		AggregateType:    contestRegistrationAggregateType,
		AggregateID:      change.RegistrationID,
		AggregateVersion: change.RegistrationVersion,
		CorrelationID:    accepted.Command.CorrelationID,
		Payload:          payload,
		OccurredAt:       change.OccurredAt,
	}, true, nil
}

func validAcceptedSubmission(accepted intake.AcceptedSubmission) bool {
	expectedRequestHash, requestErr := intake.HashCommand(accepted.Command)
	language, supportedLanguage := judging.ParseLanguage(
		accepted.Capability.Language,
	)
	expectedAttemptWallMilliseconds := int64(
		accepted.Capability.CompileWallTimeMilliseconds,
	) + int64(accepted.Problem.WallTimeMilliseconds)*int64(
		accepted.Problem.TestCount,
	)
	if accepted.Command.UserID == uuid.Nil ||
		accepted.Command.ProblemID == uuid.Nil ||
		accepted.RequestHash == ([32]byte{}) ||
		requestErr != nil ||
		expectedRequestHash != accepted.RequestHash ||
		accepted.SourceSHA256 == ([32]byte{}) ||
		sha256.Sum256(accepted.Command.Source) != accepted.SourceSHA256 ||
		accepted.SubmittedAt.IsZero() ||
		intake.ValidateIdempotencyKey(accepted.Command.IdempotencyKey) != nil ||
		correlation.Validate(accepted.Command.CorrelationID) != nil ||
		judging.ValidateSourceCode(string(accepted.Command.Source)) != nil ||
		accepted.Problem.ProblemID != accepted.Command.ProblemID ||
		accepted.Problem.ProblemVersionID == uuid.Nil ||
		accepted.Problem.TestsetRevisionID == uuid.Nil ||
		accepted.Problem.TestPackageSHA256 == ([32]byte{}) ||
		accepted.Problem.RewardSnapshotChecksum == ([32]byte{}) ||
		!supportedLanguage ||
		string(language) != accepted.Capability.Language ||
		accepted.Capability.ReleaseID == "" ||
		accepted.Capability.ApprovedReleaseManifestChecksum == "" ||
		accepted.Capability.CheckerImplementationChecksum == "" ||
		accepted.Problem.TestCount < 1 ||
		accepted.Problem.WallTimeMilliseconds < 1 ||
		accepted.Capability.CompileWallTimeMilliseconds < 1 ||
		expectedAttemptWallMilliseconds < int64(accepted.Capability.CompileWallTimeMilliseconds) ||
		expectedAttemptWallMilliseconds > int64(24*time.Hour/time.Millisecond) ||
		int64(accepted.Capability.TotalAttemptWallMilliseconds) != expectedAttemptWallMilliseconds {
		return false
	}
	if accepted.Contest == nil {
		return accepted.Command.ContestID == nil &&
			accepted.Command.ContestProblemID == nil
	}
	return accepted.Command.ContestID != nil &&
		accepted.Command.ContestProblemID != nil &&
		accepted.Contest.ContestID == *accepted.Command.ContestID &&
		accepted.Contest.ContestProblemID == *accepted.Command.ContestProblemID &&
		accepted.Contest.ProblemID == accepted.Command.ProblemID &&
		accepted.Contest.ProblemVersionID == accepted.Problem.ProblemVersionID &&
		accepted.Contest.TestsetRevisionID == accepted.Problem.TestsetRevisionID &&
		accepted.Contest.ScoringPolicy.Valid() &&
		accepted.Contest.ScoringPolicyVersion >= 1 &&
		accepted.Contest.Lane == "contest" &&
		accepted.Contest.SubmittedAt.Equal(accepted.SubmittedAt) &&
		accepted.Contest.SubmissionElapsedMillis >= 0 &&
		accepted.Contest.ContestSubmissionSequence >= 1 &&
		accepted.Contest.ProblemSnapshotChecksum != ([32]byte{})
}

func runExecutionChecksumInput(
	submissionID uuid.UUID,
	accepted intake.AcceptedSubmission,
) submissioncontract.RunExecutionChecksumInput {
	return submissioncontract.RunExecutionChecksumInput{
		SubmissionID:                    submissionID,
		UserID:                          accepted.Command.UserID,
		ProblemID:                       accepted.Command.ProblemID,
		RunNumber:                       1,
		ProblemVersionID:                accepted.Problem.ProblemVersionID,
		TestsetRevisionID:               accepted.Problem.TestsetRevisionID,
		TestPackageSHA256:               accepted.Problem.TestPackageSHA256,
		TestCount:                       accepted.Problem.TestCount,
		Language:                        accepted.Capability.Language,
		RuntimeKey:                      accepted.Command.RuntimeKey,
		RuntimeProfileVersion:           accepted.Capability.RuntimeProfileVersion,
		CompilerVersion:                 accepted.Capability.CompilerVersion,
		RuntimeBootstrapVersion:         accepted.Capability.RuntimeBootstrapVersion,
		SandboxImageDigest:              accepted.Capability.SandboxImageDigest,
		CompileCommandID:                accepted.Capability.CompileCommandID,
		RunCommandID:                    accepted.Capability.RunCommandID,
		ArtifactManifestVersion:         accepted.Capability.ArtifactManifestVersion,
		ArtifactManifestChecksum:        accepted.Capability.ArtifactManifestChecksum,
		ArtifactManifest:                accepted.Capability.ArtifactManifest,
		SupervisorProtocol:              accepted.Capability.SupervisorProtocolVersion,
		CheckerKey:                      accepted.Problem.CheckerKey,
		CheckerVersion:                  accepted.Problem.CheckerVersion,
		CheckerConfig:                   accepted.Problem.CheckerConfig,
		ReleaseID:                       accepted.Capability.ReleaseID,
		ApprovedReleaseManifestChecksum: accepted.Capability.ApprovedReleaseManifestChecksum,
		CheckerImplementationChecksum:   accepted.Capability.CheckerImplementationChecksum,
		CapabilityProfileHash:           accepted.Capability.CapabilityProfileHash,
		RewardSnapshot:                  accepted.Problem.RewardSnapshot,
		RewardSnapshotChecksum:          accepted.Problem.RewardSnapshotChecksum,
		CPUTimeMilliseconds:             accepted.Problem.CPUTimeMilliseconds,
		WallTimeMilliseconds:            accepted.Problem.WallTimeMilliseconds,
		MemoryKilobytes:                 accepted.Problem.MemoryKilobytes,
		OutputBytes:                     accepted.Problem.OutputBytes,
		ProcessCount:                    accepted.Problem.ProcessCount,
		CompileCPUMilliseconds:          accepted.Capability.CompileCPUTimeMilliseconds,
		CompileWallMilliseconds:         accepted.Capability.CompileWallTimeMilliseconds,
		TotalWallMilliseconds:           accepted.Capability.TotalAttemptWallMilliseconds,
		SourceSHA256:                    accepted.SourceSHA256,
		RunExecutionProtocol:            accepted.Capability.RunExecutionProtocol,
	}
}

func insertDurableSubmission(
	ctx context.Context,
	client *generate.Client,
	submissionID uuid.UUID,
	accepted intake.AcceptedSubmission,
) error {
	var contestID *uuid.UUID
	var contestProblemID *uuid.UUID
	var scoringPolicyVersion *int64
	var contestElapsed *int64
	var contestSequence *int64
	if accepted.Contest != nil {
		contestID = &accepted.Contest.ContestID
		contestProblemID = &accepted.Contest.ContestProblemID
		scoringPolicyVersion = &accepted.Contest.ScoringPolicyVersion
		contestElapsed = &accepted.Contest.SubmissionElapsedMillis
		contestSequence = &accepted.Contest.ContestSubmissionSequence
	}
	result, err := client.Submission.ExecContext(ctx, `
INSERT INTO submissions
    (id, problem_id, user_id, contest_id, contest_problem_id,
     contest_scoring_policy_version, contest_elapsed_ms,
     contest_submission_sequence, language, runtime_key, source_code,
     idempotency_key, request_hash, origin_cid, created_at, updated_at)
VALUES
    ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
     1, $12, $13, $14, $15, $15)`,
		submissionID,
		accepted.Command.ProblemID,
		accepted.Command.UserID,
		contestID,
		contestProblemID,
		scoringPolicyVersion,
		contestElapsed,
		contestSequence,
		accepted.Capability.Language,
		accepted.Command.RuntimeKey,
		string(accepted.Command.Source),
		accepted.Command.IdempotencyKey,
		accepted.RequestHash[:],
		accepted.Command.CorrelationID,
		accepted.SubmittedAt,
	)
	if err != nil {
		return fmt.Errorf("insert durable submission: %w", err)
	}
	if err := requireOneRow(result); err != nil {
		return fmt.Errorf("insert durable submission: %w", err)
	}
	return nil
}

// incrementDurableSubmissionCounters counts immutable submission aggregates,
// not judge run_numbers. It runs in the same intake transaction as the
// idempotency-protected insert, so retries and administrative rejudges cannot
// inflate either projection.
func incrementDurableSubmissionCounters(
	ctx context.Context,
	client *generate.Client,
	userID uuid.UUID,
	problemID uuid.UUID,
	submittedAt time.Time,
) error {
	if client == nil || userID == uuid.Nil || problemID == uuid.Nil ||
		submittedAt.IsZero() {
		return intake.ErrPersistence
	}
	userResult, err := client.Submission.ExecContext(ctx, `
UPDATE user_stats
SET total_submissions = total_submissions + 1,
    updated_at = $2
WHERE user_id = $1
  AND deleted_at IS NULL`,
		userID,
		submittedAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("increment durable user submission count: %w", err)
	}
	if err := requireOneRow(userResult); err != nil {
		return fmt.Errorf(
			"increment durable user submission count: %w",
			err,
		)
	}
	problemResult, err := client.Submission.ExecContext(ctx, `
INSERT INTO problem_stats (id, problem_id, submission_count, accepted_count)
VALUES ($1, $2, 1, 0)
ON CONFLICT (problem_id) DO UPDATE
SET submission_count = problem_stats.submission_count + 1`,
		problemID,
		problemID,
	)
	if err != nil {
		return fmt.Errorf(
			"increment durable problem submission count: %w",
			err,
		)
	}
	if err := requireOneRow(problemResult); err != nil {
		return fmt.Errorf(
			"increment durable problem submission count: %w",
			err,
		)
	}
	return nil
}

func requireOneRow(result interface {
	RowsAffected() (int64, error)
}) error {
	if result == nil {
		return intake.ErrPersistence
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return intake.ErrPersistence
	}
	return nil
}

var _ intake.Writer = (*DurableIntakeWriter)(nil)
