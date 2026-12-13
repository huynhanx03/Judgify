package db

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"strings"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ent/generate/predicate"
	"github.com/huynhanx03/judgify/internal/ent/generate/submissionrun"
	"github.com/huynhanx03/judgify/internal/status"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
)

func (r *SubmissionRepository) hydrateLatestRuns(
	ctx context.Context,
	submissions []*entity.Submission,
) error {
	byID := make(map[uuid.UUID]*entity.Submission, len(submissions))
	ids := make([]uuid.UUID, 0, len(submissions))
	for _, value := range submissions {
		if value == nil || value.ID == uuid.Nil {
			continue
		}
		byID[value.ID] = value
		ids = append(ids, value.ID)
		if state, ok := status.SubmissionStateByCode(value.Status); ok {
			applySubmissionStatus(value, state.ID, state.Code, state.NameKey, state.DescriptionKey)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	query := fmt.Sprintf(`
		SELECT DISTINCT ON (run.submission_id)
			run.submission_id, run.id, run.run_number, run.status_id, run.created_at,
			status.name, status.description, run.passed_count,
			COALESCE(NULLIF(version.snapshot->>'test_count', '')::integer, 0),
			run.started_at, run.completed_at, metrics.time_ms, metrics.memory_kb,
			active.id, active.run_number, active.status_id
		FROM submission_runs AS run
		JOIN statuses AS status ON status.id = run.status_id
		JOIN problem_versions AS version ON version.id = run.problem_version_id
		LEFT JOIN LATERAL (
			SELECT SUM(result.time_ms)::bigint AS time_ms,
				MAX(result.memory_kb)::bigint AS memory_kb
			FROM submission_test_results AS result
			WHERE result.run_id = run.id
		) AS metrics ON TRUE
		LEFT JOIN LATERAL (
			SELECT candidate.id, candidate.run_number, candidate.status_id
			FROM submission_runs AS candidate
			WHERE candidate.submission_id = run.submission_id
				AND candidate.status_id BETWEEN %d AND %d
			ORDER BY candidate.run_number DESC
			LIMIT 1
		) AS active ON TRUE
		WHERE run.submission_id IN (%s)
		ORDER BY run.submission_id, run.run_number DESC`,
		status.SubmissionAccepted,
		status.SubmissionOutputLimitExceeded,
		uuidPlaceholders(len(ids)),
	)
	rows, err := r.client.DB(ctx).Submission.QueryContext(ctx, query, uuidArgs(ids)...)
	if err != nil {
		return fmt.Errorf("read latest submission runs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var submissionID, runID uuid.UUID
		var runNumber, statusID, passedCount, totalCount int
		var nameKey, descriptionKey string
		var queuedAt, startedAt, completedAt stdsql.NullTime
		var timeMs, memoryKb stdsql.NullInt64
		var activeRunID uuid.NullUUID
		var activeRunNumber stdsql.NullInt64
		var activeStatusID stdsql.NullInt64
		if err := rows.Scan(
			&submissionID, &runID, &runNumber, &statusID, &queuedAt,
			&nameKey, &descriptionKey, &passedCount, &totalCount,
			&startedAt, &completedAt, &timeMs, &memoryKb,
			&activeRunID, &activeRunNumber, &activeStatusID,
		); err != nil {
			return fmt.Errorf("scan latest submission run: %w", err)
		}
		value := byID[submissionID]
		if value == nil {
			continue
		}
		value.LatestRunID = &runID
		value.LatestRunNumber = int64(runNumber)
		value.VerdictVersion = int64(runNumber)
		value.PassedCount = passedCount
		value.TotalCount = totalCount
		value.LatestRunQueuedAt = queuedAt.Time
		value.LatestRunPhase = phaseForStatus(statusID)
		value.LatestRunOutcome = outcomeForStatus(statusID)
		if state, ok := status.SubmissionStateByID(statusID); ok {
			applySubmissionStatus(value, statusID, state.Code, nameKey, descriptionKey)
		} else {
			applySubmissionStatus(value, statusID, value.Status, nameKey, descriptionKey)
		}
		if startedAt.Valid {
			value.LatestRunStartedAt = &startedAt.Time
		}
		if completedAt.Valid {
			value.LatestRunCompletedAt = &completedAt.Time
			value.CompletedAt = &completedAt.Time
		}
		if activeRunID.Valid && activeRunNumber.Valid && activeStatusID.Valid {
			if state, ok := status.SubmissionStateByID(int(activeStatusID.Int64)); ok {
				verdict := entity.Verdict(state.Code)
				runNumber := activeRunNumber.Int64
				value.ActiveRunID = &activeRunID.UUID
				value.ActiveRunNumber = &runNumber
				value.ActiveVerdict = &verdict
			}
		}
		if timeMs.Valid {
			value.TimeMs = integerPointer(int(timeMs.Int64))
		}
		if memoryKb.Valid {
			value.MemoryKb = integerPointer(int(memoryKb.Int64))
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate latest submission runs: %w", err)
	}
	return nil
}

func phaseForStatus(statusID int) entity.Phase {
	switch statusID {
	case status.SubmissionQueued:
		return entity.PhaseQueued
	case status.SubmissionJudging:
		return entity.PhaseClaimed
	case status.SubmissionCancelled:
		return entity.PhaseCancelled
	default:
		return entity.PhaseTerminal
	}
}

func outcomeForStatus(statusID int) string {
	switch statusID {
	case status.SubmissionSystemError:
		return string(entity.VerdictSystemError)
	case status.SubmissionCancelled:
		return "cancelled"
	case status.SubmissionQueued, status.SubmissionJudging:
		return ""
	default:
		if state, ok := status.SubmissionStateByID(statusID); ok {
			return state.Code
		}
		return ""
	}
}

func (r *SubmissionRepository) hydrateLatestRunResultDiagnostic(
	ctx context.Context,
	submissionEntity *entity.Submission,
) error {
	if submissionEntity.LatestRunNumber == 0 {
		return nil
	}
	rows, err := r.client.DB(ctx).Submission.QueryContext(ctx, `
		SELECT compile_diagnostic_summary
		FROM submission_runs
		WHERE submission_id = $1 AND run_number = $2`,
		submissionEntity.ID, submissionEntity.LatestRunNumber,
	)
	if err != nil {
		return fmt.Errorf("read latest submission diagnostic: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return rows.Err()
	}
	var diagnostic stdsql.NullString
	if err := rows.Scan(&diagnostic); err != nil {
		return fmt.Errorf("scan latest submission diagnostic: %w", err)
	}
	if diagnostic.Valid {
		submissionEntity.ErrorMessage = &diagnostic.String
	}
	if rows.Next() {
		return fmt.Errorf("read latest submission diagnostic: duplicate runResult")
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate latest submission diagnostic: %w", err)
	}
	return nil
}

func (r *SubmissionRepository) hydrateTestResults(
	ctx context.Context,
	submissionEntity *entity.Submission,
) error {
	if submissionEntity.LatestRunID == nil {
		return nil
	}
	rows, err := r.client.DB(ctx).Submission.QueryContext(ctx, `
		SELECT result.test_number, result.status_id, status.name,
			status.description, result.time_ms, result.memory_kb
		FROM submission_test_results AS result
		JOIN statuses AS status ON status.id = result.status_id
		WHERE result.run_id = $1
		ORDER BY result.test_number`, *submissionEntity.LatestRunID)
	if err != nil {
		return fmt.Errorf("read submission test results: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var result entity.SubmissionTestResult
		if err := rows.Scan(
			&result.TestNumber, &result.StatusID, &result.StatusNameKey,
			&result.StatusDescriptionKey, &result.TimeMs, &result.MemoryKb,
		); err != nil {
			return fmt.Errorf("scan submission test result: %w", err)
		}
		if state, ok := status.SubmissionStateByID(result.StatusID); ok {
			result.Status = state.Code
		}
		submissionEntity.TestResults = append(submissionEntity.TestResults, result)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate submission test results: %w", err)
	}
	return nil
}

func applySubmissionStatus(value *entity.Submission, id int, code, nameKey, descriptionKey string) {
	value.StatusID = id
	value.Status = code
	value.StatusNameKey = nameKey
	value.StatusDescriptionKey = descriptionKey
}

func latestRunHasStatus(statusID int) predicate.Submission {
	return func(submissionSelector *sql.Selector) {
		run := sql.Table(submissionrun.Table).As("latest_submission_run")
		newerRun := sql.Table(submissionrun.Table).As("newer_submission_run")
		newerRunQuery := sql.Select(newerRun.C(submissionrun.FieldID)).
			From(newerRun).
			Where(sql.And(
				sql.ColumnsEQ(
					newerRun.C(submissionrun.FieldSubmissionID),
					run.C(submissionrun.FieldSubmissionID),
				),
				sql.ColumnsGT(
					newerRun.C(submissionrun.FieldRunNumber),
					run.C(submissionrun.FieldRunNumber),
				),
			))
		latestRunQuery := sql.Select(run.C(submissionrun.FieldID)).
			From(run).
			Where(sql.And(
				sql.ColumnsEQ(
					run.C(submissionrun.FieldSubmissionID),
					submissionSelector.C("id"),
				),
				sql.EQ(run.C(submissionrun.FieldStatusID), statusID),
				sql.NotExists(newerRunQuery),
			))
		submissionSelector.Where(sql.Exists(latestRunQuery))
	}
}

func uuidPlaceholders(count int) string {
	values := make([]string, count)
	for index := range values {
		values[index] = fmt.Sprintf("$%d", index+1)
	}
	return strings.Join(values, ", ")
}

func uuidArgs(ids []uuid.UUID) []any {
	values := make([]any, len(ids))
	for index, id := range ids {
		values[index] = id
	}
	return values
}

func integerPointer(value int) *int { return &value }
