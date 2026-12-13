package db

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/status"
)

func lockSubmissionRun(
	ctx context.Context,
	tx *sql.Tx,
	lease ports.RunLease,
	now time.Time,
) (uuid.UUID, error) {
	var (
		runID      uuid.UUID
		epoch      int64
		statusID   int
		leaseUntil sql.NullTime
	)
	err := tx.QueryRowContext(ctx, `
		SELECT run.id, run.lease_epoch, run.status_id, run.lease_until
		FROM submissions AS submission
		JOIN submission_runs AS run ON run.submission_id = submission.id
		WHERE submission.id = $1 AND run.run_number = $2
			AND NOT EXISTS (
				SELECT 1 FROM submission_runs AS newer
				WHERE newer.submission_id = run.submission_id
					AND newer.run_number > run.run_number
			)
		FOR UPDATE OF submission, run`,
		lease.Dispatch.SubmissionID, lease.Dispatch.RunNumber,
	).Scan(&runID, &epoch, &statusID, &leaseUntil)
	if err != nil {
		if err == sql.ErrNoRows {
			return uuid.Nil, ports.ErrLeaseLost
		}
		return uuid.Nil, fmt.Errorf("lock submission run for finalization: %w", err)
	}
	if runID == uuid.Nil || runID != lease.Dispatch.RunID ||
		epoch != int64(lease.Attempt.AttemptNumber) ||
		statusID != status.SubmissionJudging || !leaseUntil.Valid ||
		!leaseUntil.Time.After(now) {
		return uuid.Nil, ports.ErrLeaseLost
	}
	return runID, nil
}

func insertCompactTestResults(
	ctx context.Context,
	tx *sql.Tx,
	newID func() uuid.UUID,
	runID uuid.UUID,
	results []ports.RunTestResult,
	now time.Time,
) error {
	if len(results) == 0 {
		return nil
	}
	if newID == nil || runID == uuid.Nil || len(results) > 256 {
		return ports.ErrInvalidFinalization
	}
	ordered := append([]ports.RunTestResult(nil), results...)
	sort.Slice(ordered, func(left, right int) bool {
		return ordered[left].ExecutionOrder < ordered[right].ExecutionOrder
	})
	const columnsPerResult = 7
	arguments := make([]any, 0, len(ordered)*columnsPerResult)
	var statement strings.Builder
	statement.WriteString(`INSERT INTO submission_test_results (
		id, created_at, run_id, test_number, status_id, time_ms, memory_kb
	) VALUES `)
	for index, result := range ordered {
		id := newID()
		statusID, ok := statusIDForVerdict(result.Verdict)
		if id == uuid.Nil || !ok || result.ExecutionOrder < 0 {
			return ports.ErrInvalidFinalization
		}
		if index > 0 {
			statement.WriteByte(',')
		}
		statement.WriteByte('(')
		for column := 0; column < columnsPerResult; column++ {
			if column > 0 {
				statement.WriteByte(',')
			}
			statement.WriteByte('$')
			statement.WriteString(strconv.Itoa(index*columnsPerResult + column + 1))
		}
		statement.WriteByte(')')
		arguments = append(arguments, id, now, runID, result.ExecutionOrder+1,
			statusID, int(result.TimeMilliseconds), int(result.MemoryKilobytes))
	}
	if _, err := tx.ExecContext(ctx, statement.String(), arguments...); err != nil {
		return fmt.Errorf("insert compact submission test results: %w", err)
	}
	return nil
}
