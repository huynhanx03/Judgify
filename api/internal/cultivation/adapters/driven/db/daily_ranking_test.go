package db

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/huynhanx03/judgify/internal/constant"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
)

func TestDailyRankingFindReturnsOrderedActiveBoardEntries(t *testing.T) {
	t.Parallel()

	repository, mock := newDailyRankingMockRepository(t)
	firstID, secondID := uuid.New(), uuid.New()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT ROW_NUMBER() OVER (ORDER BY ranking.position)::integer,
			ranking.user_id, account.username, ranking.score
		FROM ranking_entries AS ranking
		JOIN users AS account ON account.id = ranking.user_id
		WHERE ranking.board = $1
		  AND account.status_id = $2
		  AND account.deleted_at IS NULL
		  AND ranking.position <= $3
		ORDER BY ranking.position ASC
		LIMIT $3`)).
		WithArgs(int(entity.RankingBoardTotalExperience), constant.UserStatusActiveID, dailyRankingLimit).
		WillReturnRows(sqlmock.NewRows([]string{"position", "user_id", "username", "score"}).
			AddRow(1, firstID, "alice", int64(500)).
			AddRow(2, secondID, "bob", int64(350)))

	entries, err := repository.Find(context.Background(), entity.RankingBoardTotalExperience)
	require.NoError(t, err)
	require.Equal(t, []entity.DailyRankingEntry{
		{Position: 1, UserID: firstID, Username: "alice", Score: 500},
		{Position: 2, UserID: secondID, Username: "bob", Score: 350},
	}, entries)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDailyRankingRefreshPublishesSnapshotAndReceiptInOneTransaction(t *testing.T) {
	t.Parallel()

	repository, mock := newDailyRankingMockRepository(t)
	userID := uuid.New()
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock\(\$1, \$2\)`).
		WithArgs(dailyRankingRefreshLockNamespace, dailyRankingRefreshLockKey).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT MAX\(scope_id\)`).
		WithArgs(dailyRankingReceiptType, dailyRankingReceiptScope).
		WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(nil))
	mock.ExpectQuery(`WITH candidates AS`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"board", "position", "user_id", "score"}).
			AddRow(int(entity.RankingBoardTotalExperience), 1, userID, int64(500)))
	mock.ExpectQuery(`SELECT id, board, position, created_at\s+FROM ranking_entries\s+FOR UPDATE`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "board", "position", "created_at"}))
	mock.ExpectExec(`DELETE FROM ranking_entries`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`INSERT INTO ranking_entries`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO command_receipts`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repository.Refresh(context.Background(), "2026-12-05")
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDailyRankingRefreshSkipsAlreadyPublishedDay(t *testing.T) {
	t.Parallel()

	repository, mock := newDailyRankingMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock\(\$1, \$2\)`).
		WithArgs(dailyRankingRefreshLockNamespace, dailyRankingRefreshLockKey).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT MAX\(scope_id\)`).
		WithArgs(dailyRankingReceiptType, dailyRankingReceiptScope).
		WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow("2026-12-05"))
	mock.ExpectCommit()

	err := repository.Refresh(context.Background(), "2026-12-05")
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDailyRankingRefreshRollsBackWhenCandidateQueryFails(t *testing.T) {
	t.Parallel()

	repository, mock := newDailyRankingMockRepository(t)
	dbErr := errors.New("ranking source query failed")
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock\(\$1, \$2\)`).
		WithArgs(dailyRankingRefreshLockNamespace, dailyRankingRefreshLockKey).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT MAX\(scope_id\)`).
		WithArgs(dailyRankingReceiptType, dailyRankingReceiptScope).
		WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(nil))
	mock.ExpectQuery(`WITH candidates AS`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repository.Refresh(context.Background(), "2026-12-05")
	require.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func newDailyRankingMockRepository(t *testing.T) (*DailyRankingRepository, sqlmock.Sqlmock) {
	t.Helper()
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	client := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	t.Cleanup(func() { _ = client.Close() })
	return &DailyRankingRepository{client: dbent.WrapClient(client, nil)}, mock
}
