package db

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"

	entity "github.com/huynhanx03/judgify/internal/contest/domain"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ports"
)

func TestLifecycleRepositoryLocksContestUsesDatabaseTimeAndPersistsReceipt(t *testing.T) {
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	driver := entsql.OpenDB(dialect.Postgres, database)
	client := generate.NewClient(generate.Driver(driver))
	t.Cleanup(func() { _ = client.Close() })
	wrapped := dbent.WrapClient(client, nil)
	repository, err := NewLifecycleRepository(wrapped)
	require.NoError(t, err)

	contestID, commandID, actorID := uuid.New(), uuid.New(), uuid.New()
	now := time.Date(2026, time.July, 28, 2, 0, 0, 0, time.UTC)
	commandHash := [32]byte{1}
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM contests.*FOR UPDATE`).WillReturnRows(sqlmock.NewRows([]string{
		"id", "status_id", "version", "start_time", "end_time", "registration_mode",
		"registration_opens_at", "registration_closes_at", "max_participants",
		"next_submission_sequence", "scoring_policy", "scoring_policy_version",
		"standings_projection_version", "rated", "rating_algorithm_version",
	}).AddRow(contestID, 50, 1, now.Add(time.Hour), now.Add(2*time.Hour), "open",
		nil, nil, nil, 1, "icpc", 1, 1, true, entity.RatingAlgorithmExpectedScoreV2))
	mock.ExpectQuery(`FROM command_receipts`).WillReturnRows(sqlmock.NewRows([]string{
		"request_fingerprint", "result_payload",
	}))
	mock.ExpectQuery(`SELECT clock_timestamp\(\)`).WillReturnRows(sqlmock.NewRows([]string{"clock_timestamp"}).AddRow(now))
	mock.ExpectQuery(`SELECT COUNT\(\*\).*FROM contest_problems`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec(`(?s)UPDATE contests\s+SET status_id = \$3::bigint.*published_at = CASE WHEN \$3::bigint = \$7::bigint.*started_at = CASE WHEN \$3::bigint = \$8::bigint.*ended_at = CASE WHEN \$3::bigint = \$9::bigint.*cancelled_at = CASE WHEN \$3::bigint = \$10::bigint`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO command_receipts`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	var result ports.TransitionResult
	err = wrapped.UnitOfWork().Within(context.Background(), func(txCtx context.Context) error {
		var transitionErr error
		result, transitionErr = repository.Transition(txCtx, ports.TransitionCommand{
			ContestID: contestID, Target: entity.ContestUpcoming, ExpectedVersion: 1,
			IdempotencyKey: commandID, ActorUserID: actorID,
			Reason: "publish reviewed contest", CommandHash: commandHash,
		})
		return transitionErr
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Version)
	require.Equal(t, now, result.OccurredAt)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestLifecycleRepositoryFreezesExactContestProblemsBeforePublishing(t *testing.T) {
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	driver := entsql.OpenDB(dialect.Postgres, database)
	client := generate.NewClient(generate.Driver(driver))
	t.Cleanup(func() { _ = client.Close() })
	wrapped := dbent.WrapClient(client, nil)
	repository, err := NewLifecycleRepository(wrapped)
	require.NoError(t, err)

	contestID, commandID, actorID := uuid.New(), uuid.New(), uuid.New()
	problemID, revisionID, testsetID := uuid.New(), uuid.New(), uuid.New()
	now := time.Date(2026, time.July, 28, 2, 0, 0, 0, time.UTC)
	contentChecksum := make([]byte, 32)
	contentChecksum[0] = 1
	var problemVersionChecksum [32]byte
	copy(problemVersionChecksum[:], contentChecksum)
	problemSnapshot, err := json.Marshal(map[string]any{
		"problem_version_id":   revisionID,
		"testset_revision_id":  testsetID,
		"content_checksum":     problemVersionChecksum,
		"checker_key":          "exact",
		"checker_version":      "v1",
		"checker_config":       json.RawMessage(`{}`),
		"allowed_runtime_keys": []string{"go"},
	})
	require.NoError(t, err)
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM contests.*FOR UPDATE`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"status_id",
			"version",
			"start_time",
			"end_time",
			"registration_mode",
			"registration_opens_at",
			"registration_closes_at",
			"max_participants",
			"next_submission_sequence",
			"scoring_policy",
			"scoring_policy_version",
			"standings_projection_version",
			"rated",
			"rating_algorithm_version",
		}).AddRow(
			contestID,
			50,
			1,
			now.Add(time.Hour),
			now.Add(2*time.Hour),
			"open",
			nil,
			nil,
			nil,
			1,
			"icpc",
			1,
			1,
			true,
			entity.RatingAlgorithmExpectedScoreV2,
		))
	mock.ExpectQuery(`FROM command_receipts`).
		WillReturnRows(sqlmock.NewRows([]string{
			"request_fingerprint",
			"result_payload",
		}))
	mock.ExpectQuery(`SELECT clock_timestamp\(\)`).
		WillReturnRows(
			sqlmock.NewRows([]string{"clock_timestamp"}).AddRow(now),
		)
	mock.ExpectQuery(`SELECT COUNT\(\*\).*FROM contest_problems`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT COUNT\(\*\).*FROM contest_problems.*problem_version_id IS NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`(?s)FROM contest_problems AS selected.*current_problem\.status_id = \$3`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"display_order",
			"alias",
			"points",
			"visible_before_start",
			"problem_id",
			"problem_version_id",
			"problem_snapshot",
		}).AddRow(
			uuid.New(),
			1,
			"A",
			nil,
			true,
			problemID,
			revisionID,
			problemSnapshot,
		))
	mock.ExpectExec(`UPDATE contest_problems`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE contests`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO command_receipts`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err = wrapped.UnitOfWork().Within(
		context.Background(),
		func(txCtx context.Context) error {
			_, transitionErr := repository.Transition(
				txCtx,
				ports.TransitionCommand{
					ContestID:       contestID,
					Target:          entity.ContestUpcoming,
					ExpectedVersion: 1,
					IdempotencyKey:  commandID,
					ActorUserID:     actorID,
					Reason:          "publish reviewed contest",
					CommandHash:     [32]byte{1},
				},
			)
			return transitionErr
		},
	)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
