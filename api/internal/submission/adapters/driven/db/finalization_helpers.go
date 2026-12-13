package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	contestentity "github.com/huynhanx03/judgify/internal/contest/domain"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	"github.com/huynhanx03/judgify/internal/ports"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
	"github.com/huynhanx03/judgify/internal/status"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
	submissionservice "github.com/huynhanx03/judgify/internal/submission/usecase"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

func validatePersistedFinalizationResults(
	ctx context.Context,
	tx *sql.Tx,
	locked lockedFinalization,
	runResult entity.RunResult,
	results []ports.RunTestResult,
) error {
	if tx == nil {
		return ports.ErrInvalidFinalization
	}
	if runResult.Verdict == entity.VerdictCompileError {
		if len(results) != 0 || runResult.PassedCount != 0 {
			return ports.ErrInvalidFinalization
		}
		return nil
	}
	var testCount int
	err := tx.QueryRowContext(ctx, `
		SELECT test_count
		FROM submission_run_execution
		WHERE id = $1 AND testset_revision_id = $2
		`, locked.runID, locked.testsetRevisionID).Scan(&testCount)
	if err != nil {
		return fmt.Errorf("read immutable testcase count for finalization: %w", err)
	}
	if testCount < 1 || testCount > problemcontract.MaximumTestCases ||
		runResult.TotalCount != testCount || len(results) > testCount {
		return ports.ErrInvalidFinalization
	}
	if err := validatePersistedResultShape(locked, runResult, results); err != nil {
		return err
	}
	return validateResultSequence(results)
}

// validatePersistedResultShape duplicates the safety boundary that normally
// lives in the application service. Repositories are a trust boundary too:
// background workers and future call sites must not be able to persist a
// result merely because they bypassed the service validator.
func validatePersistedResultShape(
	locked lockedFinalization,
	runResult entity.RunResult,
	results []ports.RunTestResult,
) error {
	if len(results) == 0 || len(results) > problemcontract.MaximumTestCases {
		return ports.ErrInvalidFinalization
	}
	accepted := 0
	hasTerminalVerdict := false
	for _, result := range results {
		if result.RunID != locked.runID ||
			result.TestsetRevisionID != locked.testsetRevisionID ||
			result.TestcaseRevisionID == uuid.Nil || result.GroupID == uuid.Nil ||
			result.GroupIndex < 0 || result.GroupIndex >= problemcontract.MaximumTestcaseGroups ||
			result.CaseOrder < 0 || result.CaseOrder >= problemcontract.MaximumTestCases ||
			result.ExecutionOrder < 0 || result.ExecutionOrder >= problemcontract.MaximumTestCases ||
			result.TimeMilliseconds < 0 || result.TimeMilliseconds > problemcontract.MaximumWallTimeLimitMilliseconds ||
			result.MemoryKilobytes < 0 || result.MemoryKilobytes > problemcontract.MaximumMemoryLimitKilobytes ||
			result.StdoutBytes < 0 || result.StdoutBytes > problemcontract.MaximumOutputLimitBytes ||
			result.StderrBytes < 0 || result.StderrBytes > problemcontract.MaximumOutputLimitBytes ||
			result.ExecutionStartedAt.IsZero() || result.ExecutionEndedAt.Before(result.ExecutionStartedAt) ||
			result.ExitCode != nil && result.TerminatingSignal != nil ||
			result.TerminatingSignal != nil && *result.TerminatingSignal < 1 ||
			!validPersistedTestVerdict(result.Verdict) || !validJSONObject(result.CheckerMetadata) ||
			result.SafeDiagnostic != nil && (result.Kind != problemcontract.TestKindSample || len(*result.SafeDiagnostic) > 16<<10) {
			return ports.ErrInvalidFinalization
		}
		switch result.Verdict {
		case entity.VerdictAccepted:
			accepted++
		case runResult.Verdict:
			hasTerminalVerdict = true
		}
	}
	if accepted != runResult.PassedCount {
		return ports.ErrInvalidFinalization
	}
	if runResult.Verdict == entity.VerdictAccepted {
		if len(results) != runResult.TotalCount || accepted != runResult.TotalCount {
			return ports.ErrInvalidFinalization
		}
		return nil
	}
	if !hasTerminalVerdict {
		return ports.ErrInvalidFinalization
	}
	return nil
}

func validPersistedTestVerdict(verdict entity.Verdict) bool {
	switch verdict {
	case entity.VerdictAccepted, entity.VerdictWrongAnswer,
		entity.VerdictRuntimeError, entity.VerdictTimeLimitExceeded,
		entity.VerdictMemoryLimitExceeded, entity.VerdictProcessLimitExceeded,
		entity.VerdictOutputLimitExceeded:
		return true
	default:
		return false
	}
}

func validJSONObject(value json.RawMessage) bool {
	if len(value) == 0 || len(value) > problemcontract.MaximumCheckerConfigBytes {
		return false
	}
	var decoded map[string]json.RawMessage
	return json.Unmarshal(value, &decoded) == nil && decoded != nil
}

// validateResultSequence checks the attempt-global and per-group order without
// reintroducing testcase metadata into PostgreSQL. The package digest pins the
// exact manifest; the worker validates each result against that manifest.
func validateResultSequence(results []ports.RunTestResult) error {
	if len(results) == 0 || len(results) > problemcontract.MaximumTestCases {
		return ports.ErrInvalidFinalization
	}
	ordered := append([]ports.RunTestResult(nil), results...)
	sort.SliceStable(ordered, func(left, right int) bool {
		return ordered[left].ExecutionOrder < ordered[right].ExecutionOrder
	})
	groupIndex := 0
	caseOrder := 0
	var groupID uuid.UUID
	var stopOnFailure bool
	for index, result := range ordered {
		if result.ExecutionOrder != index {
			return ports.ErrInvalidFinalization
		}
		if index == 0 {
			if result.GroupIndex != 0 || result.CaseOrder != 0 {
				return ports.ErrInvalidFinalization
			}
			groupIndex, groupID, stopOnFailure = result.GroupIndex, result.GroupID, result.StopOnFailure
			continue
		}
		if result.GroupIndex == groupIndex {
			caseOrder++
			if result.CaseOrder != caseOrder || result.GroupID != groupID ||
				result.StopOnFailure != stopOnFailure {
				return ports.ErrInvalidFinalization
			}
			continue
		}
		if result.GroupIndex != groupIndex+1 || result.CaseOrder != 0 {
			return ports.ErrInvalidFinalization
		}
		groupIndex, groupID, stopOnFailure = result.GroupIndex, result.GroupID, result.StopOnFailure
		caseOrder = 0
	}
	return nil
}

func (repository *FinalizationRepository) readIdempotentFinalization(
	ctx context.Context,
	tx *sql.Tx,
	locked lockedFinalization,
	lease ports.RunLease,
	request entity.RunResult,
	results []ports.RunTestResult,
	system bool,
) (ports.FinalizationResult, error) {
	if tx == nil || request.RunID == uuid.Nil || lease.Dispatch.RunID == uuid.Nil ||
		locked.submissionID != lease.Dispatch.SubmissionID {
		return ports.FinalizationResult{}, ports.ErrFinalizationConflict
	}
	var (
		runID       uuid.UUID
		statusID    int
		completedAt sql.NullTime
		passed      int
		total       int
	)
	err := tx.QueryRowContext(ctx, `
		SELECT run.id, run.status_id, run.completed_at, run.passed_count,
			COALESCE(NULLIF(version.snapshot->>'test_count', '')::integer, 0)
		FROM submission_runs AS run
		JOIN problem_versions AS version ON version.id = run.problem_version_id
		WHERE run.submission_id = $1 AND run.run_number = $2
		-- A completed run is immutable apart from no longer being latest.
		`, locked.submissionID, locked.runNumber).
		Scan(&runID, &statusID, &completedAt, &passed, &total)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.FinalizationResult{}, ports.ErrFinalizationConflict
	}
	if err != nil {
		return ports.FinalizationResult{}, fmt.Errorf("read finalization replay: %w", err)
	}
	wantStatusID, validVerdict := statusIDForVerdict(request.Verdict)
	if runID != lease.Dispatch.RunID || !validVerdict || statusID != wantStatusID ||
		passed != request.PassedCount || total != request.TotalCount ||
		!completedAt.Valid || (system && request.Verdict != entity.VerdictSystemError) ||
		(!system && !request.Verdict.Contestant()) {
		return ports.FinalizationResult{}, ports.ErrFinalizationConflict
	}
	if err := validateReplayCompactTestResults(
		ctx, tx, locked.submissionID, locked.runNumber, results,
	); err != nil {
		return ports.FinalizationResult{}, ports.ErrFinalizationConflict
	}
	state := locked.submissionState()
	if state.LatestPhase != entity.PhaseTerminal ||
		state.LatestOutcome != string(request.Verdict) {
		return ports.FinalizationResult{}, ports.ErrFinalizationConflict
	}
	return ports.FinalizationResult{
		SubmissionID:         locked.submissionID,
		RunID:                runID,
		AggregateVersion:     locked.submissionVersion,
		ActiveVerdictChanged: !system,
		FinalizedAt:          completedAt.Time.UTC(),
		IdempotentReplay:     true,
		State:                state,
	}, nil
}

func validateReplayCompactTestResults(
	ctx context.Context,
	tx *sql.Tx,
	submissionID uuid.UUID,
	runNumber int64,
	expected []ports.RunTestResult,
) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT result.test_number, result.status_id, result.time_ms, result.memory_kb
		FROM submission_test_results AS result
		JOIN submission_runs AS run ON run.id = result.run_id
		WHERE run.submission_id = $1 AND run.run_number = $2
		ORDER BY result.test_number ASC`, submissionID, runNumber)
	if err != nil {
		return fmt.Errorf("read finalization replay results: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ordered := append([]ports.RunTestResult(nil), expected...)
	sort.SliceStable(ordered, func(left, right int) bool {
		return ordered[left].ExecutionOrder < ordered[right].ExecutionOrder
	})
	index := 0
	for rows.Next() {
		if index >= len(ordered) {
			return ports.ErrFinalizationConflict
		}
		var (
			testNumber int
			statusID   int
			timeMS     int
			memoryKB   int
		)
		if err := rows.Scan(&testNumber, &statusID, &timeMS, &memoryKB); err != nil {
			return fmt.Errorf("scan finalization replay result: %w", err)
		}
		result := ordered[index]
		expectedStatusID, ok := statusIDForVerdict(result.Verdict)
		if !ok || testNumber != result.ExecutionOrder+1 || statusID != expectedStatusID ||
			timeMS != result.TimeMilliseconds || memoryKB != result.MemoryKilobytes {
			return ports.ErrFinalizationConflict
		}
		index++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate finalization replay results: %w", err)
	}
	if index != len(ordered) {
		return ports.ErrFinalizationConflict
	}
	return nil
}

func updateContestantSubmission(
	ctx context.Context,
	tx *sql.Tx,
	locked lockedFinalization,
	runResult entity.RunResult,
	next entity.SubmissionState,
	now time.Time,
) error {
	now = now.UTC()
	result, err := tx.ExecContext(ctx, `
		UPDATE submissions
		SET version = version + 1, updated_at = $4
		WHERE id = $1 AND version = $2
			AND EXISTS (
				SELECT 1 FROM submission_runs AS run
				WHERE run.id = $3 AND run.submission_id = submissions.id
					AND run.run_number = $5 AND run.status_id = $6
				AND NOT EXISTS (
					SELECT 1 FROM submission_runs AS newer
					WHERE newer.submission_id = run.submission_id
						AND newer.run_number > run.run_number
				)
			)`,
		locked.submissionID, locked.submissionVersion, locked.runID, now,
		locked.runNumber, status.SubmissionJudging,
	)
	if err != nil {
		return fmt.Errorf("advance contestant submission finalization: %w", err)
	}
	affected, affectErr := result.RowsAffected()
	if affectErr != nil || affected != 1 ||
		next.LatestPhase != entity.PhaseTerminal ||
		next.LatestOutcome != string(runResult.Verdict) ||
		next.AggregateVersion != locked.submissionVersion+1 {
		return ports.ErrFinalizationConflict
	}
	return nil
}

// adjustAcceptedCounters applies only the active-verdict delta. A submission
// aggregate is counted once during durable intake; rejudging it therefore
// changes accepted projections only when the active verdict crosses the
// accepted boundary.
func adjustAcceptedCounters(
	ctx context.Context,
	tx *sql.Tx,
	locked lockedFinalization,
	nextVerdict entity.Verdict,
	now time.Time,
) error {
	if tx == nil || locked.userID == uuid.Nil || locked.problemID == uuid.Nil ||
		now.IsZero() || !nextVerdict.Contestant() {
		return ports.ErrInvalidFinalization
	}
	previousAccepted := locked.activeStatusID.Valid &&
		int(locked.activeStatusID.Int64) == status.SubmissionAccepted
	nextAccepted := nextVerdict == entity.VerdictAccepted
	if previousAccepted == nextAccepted {
		return nil
	}
	delta := -1
	if nextAccepted {
		delta = 1
	}
	now = now.UTC()
	userResult, err := tx.ExecContext(ctx, `
		UPDATE user_stats
		SET accepted_count = accepted_count + $2,
			updated_at = $3
		WHERE user_id = $1
			AND deleted_at IS NULL
			AND accepted_count + $2 >= 0
			AND accepted_count + $2 <= total_submissions`,
		locked.userID,
		delta,
		now,
	)
	if err != nil {
		return fmt.Errorf("adjust active user accepted count: %w", err)
	}
	affected, affectErr := userResult.RowsAffected()
	if affectErr != nil || affected != 1 {
		return ports.ErrFinalizationConflict
	}
	problemResult, err := tx.ExecContext(ctx, `
		UPDATE problem_stats
		SET accepted_count = accepted_count + $2
		WHERE problem_id = $1
			AND accepted_count + $2 >= 0
			AND accepted_count + $2 <= submission_count`,
		locked.problemID,
		delta,
	)
	if err != nil {
		return fmt.Errorf("adjust active problem accepted count: %w", err)
	}
	affected, affectErr = problemResult.RowsAffected()
	if affectErr != nil || affected != 1 {
		return ports.ErrFinalizationConflict
	}
	return nil
}

// rebuildContestStanding advances the canonical normalized attempt, then
// rebuilds the live projection from immutable contest order. It never
// increments score from worker delivery order, so retry and rejudge converge.
func (repository *FinalizationRepository) rebuildContestStanding(
	ctx context.Context,
	tx *sql.Tx,
	locked lockedFinalization,
	now time.Time,
) error {
	hasContest := locked.contestID.Valid
	hasCompleteSnapshot := hasContest &&
		locked.contestProblemID.Valid &&
		locked.contestPolicyVersion.Valid &&
		locked.contestElapsedMS.Valid &&
		locked.contestSequence.Valid
	if !hasContest && !locked.contestProblemID.Valid &&
		!locked.contestPolicyVersion.Valid &&
		!locked.contestElapsedMS.Valid &&
		!locked.contestSequence.Valid {
		return nil
	}
	if repository == nil || repository.newID == nil || tx == nil ||
		!hasCompleteSnapshot || locked.contestID.UUID == uuid.Nil ||
		locked.contestProblemID.UUID == uuid.Nil ||
		locked.contestPolicyVersion.Int64 < 1 ||
		locked.contestElapsedMS.Int64 < 0 ||
		locked.contestSequence.Int64 < 1 ||
		locked.userID == uuid.Nil || locked.problemID == uuid.Nil ||
		now.IsZero() {
		return ports.ErrFinalizationConflict
	}
	now = now.UTC()
	if err := lockContestStanding(
		ctx,
		tx,
		locked.contestID.UUID,
		locked.userID,
	); err != nil {
		return err
	}
	standing, found, err := readLockedContestStanding(
		ctx,
		tx,
		locked.contestID.UUID,
		locked.userID,
	)
	if err != nil {
		return err
	}
	if !found {
		standingID := repository.newID()
		if standingID == uuid.Nil {
			return ports.ErrFinalizationUnavailable
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO contest_standings (
				id, contest_id, user_id, score, penalty_seconds
			) VALUES ($1, $2, $3, 0, 0)`,
			standingID,
			locked.contestID.UUID,
			locked.userID,
		); err != nil {
			return fmt.Errorf("create contest standing projection: %w", err)
		}
		standing, found, err = readLockedContestStanding(
			ctx,
			tx,
			locked.contestID.UUID,
			locked.userID,
		)
		if err != nil {
			return err
		}
		if !found {
			return ports.ErrFinalizationConflict
		}
	}
	submissions, err := loadContestSubmissions(
		ctx,
		tx,
		locked.contestID.UUID,
		locked.userID,
	)
	if err != nil {
		return err
	}
	scoreInputs := make([]contestentity.SubmissionScoreInput, len(submissions))
	for index, submission := range submissions {
		scoreInputs[index] = contestentity.SubmissionScoreInput{
			ProblemID:        submission.problemID,
			ContestProblemID: submission.contestProblemID,
			Points:           submission.points,
			ElapsedMS:        submission.elapsedMS,
			Sequence:         submission.sequence,
			Verdict:          entity.Verdict(submission.terminalVerdict),
		}
	}
	officialScores, official, err := contestentity.RecomputeScores(scoreInputs)
	if err != nil {
		return ports.ErrFinalizationConflict
	}
	affectedScore, ok := officialScores[locked.problemID]
	if !ok || affectedScore.ContestProblemID != locked.contestProblemID.UUID {
		return ports.ErrFinalizationConflict
	}
	if err := repository.upsertContestProblemResult(
		ctx,
		tx,
		locked,
		affectedScore,
		now,
	); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE contest_standings
		SET score = $4,
			penalty_seconds = $5,
			last_accepted_elapsed_ms = $6,
			version = version + 1
		WHERE id = $1 AND contest_id = $2 AND user_id = $3
			AND version = $7`,
		standing.ID,
		standing.ContestID,
		standing.UserID,
		official.Score,
		official.PenaltySeconds,
		official.LastAcceptedElapsedMS,
		standing.Version,
	)
	if err != nil {
		return fmt.Errorf("replace contest standing projection: %w", err)
	}
	affected, affectErr := result.RowsAffected()
	if affectErr != nil || affected != 1 {
		return ports.ErrFinalizationConflict
	}
	var projectionVersion int64
	if err := tx.QueryRowContext(ctx, `
		UPDATE contests
		SET standings_projection_version = standings_projection_version + 1,
			updated_at = $2
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING standings_projection_version`,
		locked.contestID.UUID,
		now,
	).Scan(&projectionVersion); err != nil {
		return fmt.Errorf("advance contest standings projection version: %w", err)
	}
	if projectionVersion < 2 {
		return ports.ErrFinalizationConflict
	}
	return nil
}

type contestSubmissionVerdict struct {
	problemID        uuid.UUID
	contestProblemID uuid.UUID
	submissionID     uuid.UUID
	points           int
	elapsedMS        int64
	sequence         int64
	terminalVerdict  string
}

func loadContestSubmissions(
	ctx context.Context,
	tx *sql.Tx,
	contestID uuid.UUID,
	userID uuid.UUID,
) ([]contestSubmissionVerdict, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT submission.problem_id, submission.contest_problem_id,
			submission.id, COALESCE(problem.points, 100),
			submission.contest_elapsed_ms,
			submission.contest_submission_sequence, active.status_id
		FROM submissions AS submission
		JOIN contest_problems AS problem
			ON problem.id = submission.contest_problem_id
			AND problem.contest_id = submission.contest_id
		JOIN LATERAL (
			SELECT run.status_id
			FROM submission_runs AS run
			WHERE run.submission_id = submission.id
				AND run.status_id BETWEEN $3 AND $4
			ORDER BY run.run_number DESC
			LIMIT 1
		) AS active ON TRUE
		WHERE submission.contest_id = $1 AND submission.user_id = $2
			AND submission.deleted_at IS NULL
		ORDER BY submission.contest_submission_sequence ASC, submission.id ASC`,
		contestID,
		userID,
		status.SubmissionAccepted,
		status.SubmissionOutputLimitExceeded,
	)
	if err != nil {
		return nil, fmt.Errorf("load current contest submissions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	submissions := make([]contestSubmissionVerdict, 0, 16)
	var previousSequence int64
	for rows.Next() {
		var submission contestSubmissionVerdict
		var verdictStatusID int
		if err := rows.Scan(
			&submission.problemID,
			&submission.contestProblemID,
			&submission.submissionID,
			&submission.points,
			&submission.elapsedMS,
			&submission.sequence,
			&verdictStatusID,
		); err != nil {
			return nil, fmt.Errorf("scan current contest submission: %w", err)
		}
		verdictState, ok := status.SubmissionStateByID(verdictStatusID)
		if !ok {
			return nil, ports.ErrFinalizationConflict
		}
		submission.terminalVerdict = verdictState.Code
		if submission.problemID == uuid.Nil || submission.contestProblemID == uuid.Nil ||
			submission.submissionID == uuid.Nil || submission.points <= 0 ||
			submission.elapsedMS < 0 ||
			submission.sequence < 1 || previousSequence >= submission.sequence ||
			!contestentity.ValidContestVerdict(entity.Verdict(submission.terminalVerdict)) {
			return nil, ports.ErrFinalizationConflict
		}
		previousSequence = submission.sequence
		submissions = append(submissions, submission)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate current contest submissions: %w", err)
	}
	return submissions, nil
}

func (repository *FinalizationRepository) upsertContestProblemResult(
	ctx context.Context,
	tx *sql.Tx,
	locked lockedFinalization,
	score contestentity.ProblemScore,
	now time.Time,
) error {
	id := repository.newID()
	if id == uuid.Nil || score.Points < 1 || score.Score < 0 ||
		score.Score > score.Points ||
		(score.AcceptedElapsedMS != nil && score.Score != score.Points) ||
		(score.AcceptedElapsedMS == nil && score.Score != 0) {
		return ports.ErrFinalizationUnavailable
	}
	var acceptedElapsed any
	if score.AcceptedElapsedMS != nil {
		acceptedElapsed = *score.AcceptedElapsedMS
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO contest_problem_results (
			id, contest_id, user_id, contest_problem_id,
			score, accepted_elapsed_ms, wrong_attempts_before_accept,
			version, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, 1, $8, $8
		)
		ON CONFLICT (contest_id, user_id, contest_problem_id) DO UPDATE
		SET score = EXCLUDED.score,
			accepted_elapsed_ms = EXCLUDED.accepted_elapsed_ms,
			wrong_attempts_before_accept =
				EXCLUDED.wrong_attempts_before_accept,
			version = contest_problem_results.version + 1,
			updated_at = EXCLUDED.updated_at
		`,
		id,
		locked.contestID.UUID,
		locked.userID,
		locked.contestProblemID.UUID,
		score.Score,
		acceptedElapsed,
		score.WrongAttempts,
		now,
	)
	if err != nil {
		return fmt.Errorf("replace normalized contest problem result: %w", err)
	}
	affected, affectErr := result.RowsAffected()
	if affectErr != nil || affected != 1 {
		return ports.ErrFinalizationConflict
	}
	return nil
}

func lockContestStanding(
	ctx context.Context,
	tx *sql.Tx,
	contestID uuid.UUID,
	userID uuid.UUID,
) error {
	var ignored any
	if err := tx.QueryRowContext(
		ctx,
		"SELECT pg_advisory_xact_lock(hashtextextended($1, $2))",
		contestID.String()+":"+userID.String(),
		submissioncontract.ContestStandingAdvisorySeed,
	).Scan(&ignored); err != nil {
		return fmt.Errorf("lock contest standing projection: %w", err)
	}
	return nil
}

func readLockedContestStanding(
	ctx context.Context,
	tx *sql.Tx,
	contestID uuid.UUID,
	userID uuid.UUID,
) (contestentity.ContestStanding, bool, error) {
	var (
		standing     contestentity.ContestStanding
		lastAccepted sql.NullInt64
	)
	err := tx.QueryRowContext(ctx, `
		SELECT id, contest_id, user_id, score, penalty_seconds,
			last_accepted_elapsed_ms, version
		FROM contest_standings
		WHERE contest_id = $1 AND user_id = $2
		FOR UPDATE`,
		contestID,
		userID,
	).Scan(
		&standing.ID,
		&standing.ContestID,
		&standing.UserID,
		&standing.Score,
		&standing.PenaltySeconds,
		&lastAccepted,
		&standing.Version,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return contestentity.ContestStanding{}, false, nil
	}
	if err != nil {
		return contestentity.ContestStanding{}, false,
			fmt.Errorf("lock contest standing projection row: %w", err)
	}
	if standing.Version < 1 {
		return contestentity.ContestStanding{}, false, ports.ErrFinalizationConflict
	}
	if lastAccepted.Valid {
		value := lastAccepted.Int64
		if value < 0 {
			return contestentity.ContestStanding{}, false,
				ports.ErrFinalizationConflict
		}
		standing.LastAcceptedElapsedMS = &value
	}
	return standing, true, nil
}

func updateSystemErrorSubmission(
	ctx context.Context,
	tx *sql.Tx,
	locked lockedFinalization,
	runResult entity.RunResult,
	next entity.SubmissionState,
	now time.Time,
) error {
	now = now.UTC()
	result, err := tx.ExecContext(ctx, `
		UPDATE submissions
		SET version = version + 1, updated_at = $4
		WHERE id = $1 AND version = $2
			AND EXISTS (
				SELECT 1 FROM submission_runs AS run
				WHERE run.id = $3 AND run.submission_id = submissions.id
					AND run.run_number = $5 AND run.status_id = $6
				AND NOT EXISTS (
					SELECT 1 FROM submission_runs AS newer
					WHERE newer.submission_id = run.submission_id
						AND newer.run_number > run.run_number
				)
			)`,
		locked.submissionID, locked.submissionVersion, locked.runID, now,
		locked.runNumber, status.SubmissionJudging,
	)
	if err != nil {
		return fmt.Errorf("advance system-error submission finalization: %w", err)
	}
	affected, affectErr := result.RowsAffected()
	if affectErr != nil || affected != 1 ||
		runResult.Verdict != entity.VerdictSystemError ||
		next.LatestPhase != entity.PhaseTerminal ||
		next.LatestOutcome != string(entity.VerdictSystemError) ||
		next.AggregateVersion != locked.submissionVersion+1 {
		return ports.ErrFinalizationConflict
	}
	return nil
}

func releaseFinalizationCapacity(
	ctx context.Context,
	tx *sql.Tx,
	lease ports.RunLease,
	now time.Time,
) error {
	return releaseWorkerCapacity(ctx, tx, expiredJob{
		runID: lease.Dispatch.RunID, submissionID: lease.Dispatch.SubmissionID,
		runNumber: lease.Dispatch.RunNumber, attemptID: lease.Attempt.ID,
		workerID: lease.Attempt.WorkerID, workerBootID: lease.Attempt.WorkerBootID,
	}, now.UTC())
}

func (repository *FinalizationRepository) contestantJournalRecords(
	ctx context.Context,
	locked lockedFinalization,
	previous entity.SubmissionState,
	next entity.SubmissionState,
	runResult entity.RunResult,
	now time.Time,
	solveEvent *eventing.Event,
) ([]eventing.Event, audit.Entry, error) {
	now = now.UTC()
	eventID := repository.newID()
	payload, err := json.Marshal(submissioncontract.SubmissionRunCompletedV1{
		EventID: eventID, SubmissionID: locked.submissionID,
		UserID: locked.userID, ProblemID: locked.problemID,
		RunNumber: locked.runNumber, RunID: runResult.RunID,
		ProblemVersionID:  runResult.ProblemVersionID,
		TestsetRevisionID: runResult.TestsetRevisionID,
		AggregateVersion:  next.AggregateVersion, LatestPhase: string(next.LatestPhase),
		LatestOutcome: next.LatestOutcome, Verdict: string(runResult.Verdict),
		PassedCount: runResult.PassedCount, TotalCount: runResult.TotalCount,
		MaximumTimeMS:   runResult.MaximumTimeMilliseconds,
		MaximumMemoryKB: runResult.MaximumMemoryKilobytes,
		BecameActive:    true, PreviousActive: activeRunResultDTO(previous),
		ResultingActive: activeRunResultDTO(next), Contest: contestSnapshot(locked),
		SubmittedAt: locked.submittedAt.UTC(), OccurredAt: now,
		CorrelationID: locked.originCID,
	})
	if err != nil {
		return nil, audit.Entry{}, err
	}
	events := []eventing.Event{{
		ID: eventID, Type: submissioncontract.EventSubmissionRunCompletedV1,
		AggregateType: submissioncontract.AggregateSubmission,
		AggregateID:   locked.submissionID, AggregateVersion: next.AggregateVersion,
		CorrelationID: locked.originCID, Payload: payload, OccurredAt: now,
	}}
	if solveEvent != nil {
		events = append(events, *solveEvent)
	}
	return events, audit.Entry{
		Action: "submission.finalized", Resource: submissioncontract.AggregateSubmission,
		ResourceID: locked.submissionID.String(), Reason: "judge contestant evaluation finalized",
		Before:        map[string]any{"run_number": previous.LatestRunNumber, "phase": previous.LatestPhase, "outcome": previous.LatestOutcome},
		After:         map[string]any{"run_number": next.LatestRunNumber, "phase": next.LatestPhase, "outcome": next.LatestOutcome, "run_id": runResult.RunID.String(), "verdict": runResult.Verdict},
		CorrelationID: locked.originCID, OccurredAt: now,
	}, nil
}

func (repository *FinalizationRepository) systemErrorJournalRecords(
	ctx context.Context,
	locked lockedFinalization,
	previous entity.SubmissionState,
	next entity.SubmissionState,
	runResult entity.RunResult,
	failure ports.InfrastructureFailure,
	now time.Time,
) ([]eventing.Event, audit.Entry, error) {
	now = now.UTC()
	eventID := repository.newID()
	payload, err := json.Marshal(submissioncontract.SubmissionRunCompletedV1{
		EventID: eventID, SubmissionID: locked.submissionID,
		UserID: locked.userID, ProblemID: locked.problemID,
		RunNumber: locked.runNumber, RunID: runResult.RunID,
		ProblemVersionID:  runResult.ProblemVersionID,
		TestsetRevisionID: runResult.TestsetRevisionID,
		AggregateVersion:  next.AggregateVersion, LatestPhase: string(next.LatestPhase),
		LatestOutcome: next.LatestOutcome, Verdict: string(runResult.Verdict),
		PassedCount: 0, TotalCount: 0, BecameActive: false,
		PreviousActive: activeRunResultDTO(previous), ResultingActive: activeRunResultDTO(next),
		Contest: contestSnapshot(locked), SubmittedAt: locked.submittedAt.UTC(),
		OccurredAt: now, CorrelationID: locked.originCID,
	})
	if err != nil {
		return nil, audit.Entry{}, err
	}
	return []eventing.Event{{
			ID: eventID, Type: submissioncontract.EventSubmissionRunCompletedV1,
			AggregateType: submissioncontract.AggregateSubmission,
			AggregateID:   locked.submissionID, AggregateVersion: next.AggregateVersion,
			CorrelationID: locked.originCID, Payload: payload, OccurredAt: now,
		}}, audit.Entry{
			Action: "submission.system_error", Resource: submissioncontract.AggregateSubmission,
			ResourceID: locked.submissionID.String(), Reason: failure.Code,
			Before:        map[string]any{"run_number": previous.LatestRunNumber, "phase": previous.LatestPhase, "outcome": previous.LatestOutcome},
			After:         map[string]any{"run_number": next.LatestRunNumber, "phase": next.LatestPhase, "outcome": next.LatestOutcome, "run_id": runResult.RunID.String(), "failure_classification": failure.Classification, "failure_code": failure.Code},
			CorrelationID: locked.originCID, OccurredAt: now,
		}, nil
}

func activeRunResultDTO(state entity.SubmissionState) *submissioncontract.ActiveRunResultV1 {
	if state.ActiveRunID == nil || state.ActiveRunNumber == nil ||
		state.ActiveVerdict == nil {
		return nil
	}
	return &submissioncontract.ActiveRunResultV1{
		RunID: *state.ActiveRunID, RunNumber: *state.ActiveRunNumber,
		Verdict: string(*state.ActiveVerdict),
	}
}

func contestSnapshot(locked lockedFinalization) *submissioncontract.ContestSubmissionSnapshotV1 {
	if !locked.contestID.Valid || !locked.contestProblemID.Valid ||
		!locked.contestPolicyVersion.Valid || !locked.contestElapsedMS.Valid ||
		!locked.contestSequence.Valid {
		return nil
	}
	return &submissioncontract.ContestSubmissionSnapshotV1{
		ContestID: locked.contestID.UUID, ContestProblemID: locked.contestProblemID.UUID,
		ScoringPolicyVersion: locked.contestPolicyVersion.Int64,
		ElapsedMilliseconds:  locked.contestElapsedMS.Int64,
		SubmissionSequence:   locked.contestSequence.Int64,
	}
}

func solveLock(ctx context.Context, tx *sql.Tx, userID uuid.UUID, problemID uuid.UUID) error {
	var ignored any
	if err := tx.QueryRowContext(ctx,
		"SELECT pg_advisory_xact_lock(hashtextextended($1, $2))",
		userID.String()+":"+problemID.String(),
		submissioncontract.SolveProjectionAdvisorySeed,
	).Scan(&ignored); err != nil {
		return fmt.Errorf("lock solve projection: %w", err)
	}
	return nil
}

// reconcileSolve serializes the projection by its stable user/problem key,
// then derives it from all active Accepted runResults. It intentionally does
// not trust the just-finalized submission: an older submission can remain the
// canonical first solve after a later accepted submission is finalized.
func (repository *FinalizationRepository) reconcileSolve(
	ctx context.Context,
	tx *sql.Tx,
	locked lockedFinalization,
	now time.Time,
) (*entity.SolveChange, *eventing.Event, error) {
	if repository == nil || repository.newID == nil || tx == nil ||
		locked.userID == uuid.Nil || locked.problemID == uuid.Nil ||
		locked.originCID == "" {
		return nil, nil, ports.ErrFinalizationUnavailable
	}
	if err := solveLock(ctx, tx, locked.userID, locked.problemID); err != nil {
		return nil, nil, err
	}
	current, err := repository.lockOrCreateSolve(ctx, tx, locked, now.UTC())
	if err != nil {
		return nil, nil, err
	}
	candidate, err := selectAcceptedSolveCandidate(ctx, tx, locked.userID, locked.problemID)
	if err != nil {
		return nil, nil, err
	}
	desired, err := submissionservice.DesiredSolveSelection(candidate)
	if err != nil {
		return nil, nil, fmt.Errorf("derive canonical solve selection: %w", err)
	}
	changed, err := submissionservice.SolvedStateChanges(current, desired)
	if err != nil {
		return nil, nil, fmt.Errorf("compare canonical solve state: %w", err)
	}
	if !changed {
		return nil, nil, nil
	}
	eventID := repository.newID()
	if eventID == uuid.Nil {
		return nil, nil, ports.ErrFinalizationUnavailable
	}
	next, change, changed, err := submissionservice.PlanSolvedState(
		current,
		desired,
		entity.SolveChangeMetadata{
			EventID: eventID, Provenance: entity.SolveChangeLive,
			OccurredAt: now.UTC(), CorrelationID: locked.originCID,
		},
	)
	if err != nil {
		return nil, nil, fmt.Errorf("plan canonical solve change: %w", err)
	}
	if !changed {
		return nil, nil, nil
	}
	if err := updateSolveProjection(ctx, tx, current, next, now.UTC()); err != nil {
		return nil, nil, err
	}
	event, err := repository.solveChangeEvent(ctx, *change)
	if err != nil {
		return nil, nil, err
	}
	return change, &event, nil
}

func (repository *FinalizationRepository) lockOrCreateSolve(
	ctx context.Context,
	tx *sql.Tx,
	locked lockedFinalization,
	now time.Time,
) (entity.UserProblemSolve, error) {
	current, found, err := readLockedSolve(ctx, tx, locked.userID, locked.problemID)
	if err != nil || found {
		return current, err
	}
	solveID := repository.newID()
	if solveID == uuid.Nil {
		return entity.UserProblemSolve{}, ports.ErrFinalizationUnavailable
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO user_problem_solves (
			id, created_at, updated_at, user_id, problem_id, status, version
		) VALUES ($1, $2, $2, $3, $4, 'unsolved', 0)`,
		solveID, now, locked.userID, locked.problemID,
	); err != nil {
		return entity.UserProblemSolve{}, fmt.Errorf("create solve projection: %w", err)
	}
	current, found, err = readLockedSolve(ctx, tx, locked.userID, locked.problemID)
	if err != nil || !found {
		if err != nil {
			return entity.UserProblemSolve{}, err
		}
		return entity.UserProblemSolve{}, ports.ErrFinalizationConflict
	}
	return current, nil
}

func readLockedSolve(
	ctx context.Context,
	tx *sql.Tx,
	userID uuid.UUID,
	problemID uuid.UUID,
) (entity.UserProblemSolve, bool, error) {
	var (
		value                                       entity.UserProblemSolve
		status                                      string
		submissionID, activeRunID, runID, versionID uuid.NullUUID
		grantID                                     uuid.NullUUID
		runNumber                                   sql.NullInt64
		rewardFacts                                 json.RawMessage
		rewardChecksum                              [32]byte
		versionSnapshot                             json.RawMessage
		provenance                                  sql.NullString
		solvedAt                                    sql.NullTime
	)
	err := tx.QueryRowContext(ctx, `
		SELECT solve.id, solve.user_id, solve.problem_id, solve.version, solve.status,
			solve.active_submission_id, solve.active_run_id,
			solve.reward_grant_source_id, solve.reward_provenance, solve.solved_at,
			run.run_number, run.id, run.problem_version_id, version.snapshot
		FROM user_problem_solves AS solve
		LEFT JOIN submission_runs AS run
			ON run.id = solve.active_run_id
			AND run.submission_id = solve.active_submission_id
		LEFT JOIN problem_versions AS version ON version.id = run.problem_version_id
		WHERE solve.user_id = $1 AND solve.problem_id = $2
		FOR UPDATE OF solve`, userID, problemID).Scan(
		&value.ID, &value.UserID, &value.ProblemID, &value.Version, &status,
		&submissionID, &activeRunID, &grantID, &provenance, &solvedAt,
		&runNumber, &runID, &versionID, &versionSnapshot,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return entity.UserProblemSolve{}, false, nil
	}
	if err != nil {
		return entity.UserProblemSolve{}, false, fmt.Errorf("lock solve projection: %w", err)
	}
	value.Selection.Status = entity.SolveStatus(status)
	if value.Selection.Status == entity.SolveUnsolved {
		if submissionID.Valid || activeRunID.Valid || runID.Valid || runNumber.Valid || versionID.Valid ||
			len(versionSnapshot) != 0 || provenance.Valid ||
			solvedAt.Valid || grantID.Valid || value.Validate() != nil {
			return entity.UserProblemSolve{}, false, ports.ErrFinalizationConflict
		}
		return value, true, nil
	}
	if !submissionID.Valid || !activeRunID.Valid || !runID.Valid ||
		activeRunID.UUID != runID.UUID || !runNumber.Valid || !versionID.Valid ||
		len(versionSnapshot) == 0 ||
		!provenance.Valid || !solvedAt.Valid || !grantID.Valid {
		return entity.UserProblemSolve{}, false, ports.ErrFinalizationConflict
	}
	rewardFacts, rewardChecksum, err = rewardFactsFromProblemVersion(versionSnapshot)
	if err != nil {
		return entity.UserProblemSolve{}, false, fmt.Errorf("read solve reward snapshot: %w", err)
	}
	value.Selection = entity.SolveSelection{
		Status: entity.SolveSolved, SubmissionID: uuidPointer(submissionID.UUID),
		RunID: uuidPointer(activeRunID.UUID), RunNumber: int64Pointer(runNumber.Int64),
		ProblemVersionID:    uuidPointer(versionID.UUID),
		RewardFacts:         append(json.RawMessage(nil), rewardFacts...),
		RewardFactsChecksum: &rewardChecksum,
		RewardGrantSourceID: uuidPointer(grantID.UUID),
		RewardProvenance:    rewardProvenancePointer(entity.RewardProvenance(provenance.String)),
		SolvedAt:            timePointer(solvedAt.Time.UTC()),
	}
	if value.Validate() != nil {
		return entity.UserProblemSolve{}, false, ports.ErrFinalizationConflict
	}
	return value, true, nil
}

func selectAcceptedSolveCandidate(
	ctx context.Context,
	tx *sql.Tx,
	userID uuid.UUID,
	problemID uuid.UUID,
) (*submissionservice.AcceptedSolveCandidate, error) {
	var candidate submissionservice.AcceptedSolveCandidate
	var snapshot json.RawMessage
	err := tx.QueryRowContext(ctx, `
		SELECT submission.id, run.id, run.run_number,
			run.problem_version_id, version.snapshot, run.completed_at
		FROM submissions AS submission
		JOIN LATERAL (
			SELECT candidate.*
			FROM submission_runs AS candidate
			WHERE candidate.submission_id = submission.id
				AND candidate.status_id BETWEEN $3 AND $4
			ORDER BY candidate.run_number DESC
			LIMIT 1
		) AS run ON run.status_id = $3
		JOIN problem_versions AS version ON version.id = run.problem_version_id
		WHERE submission.user_id = $1 AND submission.problem_id = $2
		ORDER BY submission.created_at ASC, submission.id ASC
		LIMIT 1
		FOR SHARE OF submission`, userID, problemID,
		status.SubmissionAccepted, status.SubmissionOutputLimitExceeded).Scan(
		&candidate.SubmissionID, &candidate.RunID, &candidate.RunNumber,
		&candidate.ProblemVersionID, &snapshot, &candidate.SolvedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("select canonical accepted solve: %w", err)
	}
	candidate.RewardFacts, candidate.RewardFactsChecksum, err = rewardFactsFromProblemVersion(snapshot)
	if err != nil {
		return nil, fmt.Errorf("read accepted solve reward snapshot: %w", err)
	}
	candidate.SolvedAt = candidate.SolvedAt.UTC()
	return &candidate, nil
}

func rewardFactsFromProblemVersion(snapshot json.RawMessage) (json.RawMessage, [32]byte, error) {
	var version struct {
		Reward         problementity.RewardSnapshot `json:"reward"`
		RewardChecksum [32]byte                     `json:"reward_snapshot_checksum"`
	}
	if len(snapshot) == 0 || json.Unmarshal(snapshot, &version) != nil ||
		version.RewardChecksum == ([32]byte{}) {
		return nil, [32]byte{}, ports.ErrFinalizationConflict
	}
	version.Reward.Checksum = version.RewardChecksum
	if err := version.Reward.Validate(); err != nil {
		return nil, [32]byte{}, fmt.Errorf("validate immutable problem reward snapshot: %w", err)
	}
	facts, err := json.Marshal(version.Reward)
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("encode immutable problem reward snapshot: %w", err)
	}
	return facts, version.RewardChecksum, nil
}

func updateSolveProjection(
	ctx context.Context,
	tx *sql.Tx,
	current entity.UserProblemSolve,
	next entity.UserProblemSolve,
	now time.Time,
) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE user_problem_solves
		SET status = $3, active_submission_id = $4, active_run_id = $5,
			reward_grant_source_id = $6, reward_provenance = $7,
			solved_at = $8, version = $9, updated_at = $10
		WHERE id = $1 AND version = $2`,
		current.ID, current.Version, string(next.Selection.Status),
		sqlUUID(next.Selection.SubmissionID), sqlUUID(next.Selection.RunID),
		sqlUUID(next.Selection.RewardGrantSourceID),
		sqlRewardProvenance(next.Selection.RewardProvenance),
		sqlTime(next.Selection.SolvedAt), next.Version, now.UTC(),
	)
	if err != nil {
		return fmt.Errorf("update solve projection: %w", err)
	}
	affected, affectErr := result.RowsAffected()
	if affectErr != nil || affected != 1 {
		return ports.ErrFinalizationConflict
	}
	return nil
}

func (repository *FinalizationRepository) solveChangeEvent(
	ctx context.Context,
	value entity.SolveChange,
) (eventing.Event, error) {
	scope, ok := tenantctx.FromContext(ctx)
	tenantID, concrete := scope.TenantID()
	if value.EventID == uuid.Nil || !ok || !concrete {
		return eventing.Event{}, ports.ErrFinalizationUnavailable
	}
	payload, err := json.Marshal(submissioncontract.ProblemSolveStatusChangedV1{
		EventID: value.EventID, TenantID: tenantID, SolveID: value.SolveID,
		UserID: value.UserID, ProblemID: value.ProblemID,
		From:       solveStateDTO(value.From, value.FromVersion),
		To:         solveStateDTO(value.To, value.ToVersion),
		Provenance: string(value.Provenance), OccurredAt: value.OccurredAt.UTC(),
		CorrelationID: value.CorrelationID,
	})
	if err != nil {
		return eventing.Event{}, fmt.Errorf("marshal solve change event: %w", err)
	}
	return eventing.Event{
		ID: value.EventID, Type: submissioncontract.EventProblemSolveStatusChangedV1,
		AggregateType: submissioncontract.AggregateUserProblemSolve,
		AggregateID:   value.SolveID, AggregateVersion: value.ToVersion,
		CorrelationID: value.CorrelationID, Payload: payload, OccurredAt: value.OccurredAt.UTC(),
	}, nil
}

func solveStateDTO(value entity.SolveSelection, version int64) submissioncontract.SolveStateV1 {
	state := submissioncontract.SolveStateV1{
		Version: version, Status: string(value.Status),
		SubmissionID: value.SubmissionID, RunID: value.RunID,
		RunNumber: value.RunNumber, ProblemVersionID: value.ProblemVersionID,
		RewardGrantSourceID: value.RewardGrantSourceID, RewardFacts: append(json.RawMessage(nil), value.RewardFacts...),
		SolvedAt: value.SolvedAt,
	}
	if value.RewardProvenance != nil {
		provenance := string(*value.RewardProvenance)
		state.RewardProvenance = &provenance
	}
	if value.RewardFactsChecksum != nil {
		checksum := fmt.Sprintf("%x", value.RewardFactsChecksum[:])
		state.RewardFactsChecksum = &checksum
	}
	return state
}

func uuidPointer(value uuid.UUID) *uuid.UUID                                         { return &value }
func int64Pointer(value int64) *int64                                                { return &value }
func timePointer(value time.Time) *time.Time                                         { return &value }
func rewardProvenancePointer(value entity.RewardProvenance) *entity.RewardProvenance { return &value }
func sqlUUID(value *uuid.UUID) any {
	if value == nil {
		return nil
	}
	return *value
}
func sqlInt64(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}
func sqlTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC()
}
func sqlJSON(value json.RawMessage) any {
	if len(value) == 0 {
		return nil
	}
	return value
}
func sqlChecksum(value *[32]byte) any {
	if value == nil {
		return nil
	}
	return value[:]
}
func sqlRewardProvenance(value *entity.RewardProvenance) any {
	if value == nil {
		return nil
	}
	return string(*value)
}
