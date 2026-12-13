//go:build integration

package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/huynhanx03/judgify/internal/constant"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	_ "github.com/huynhanx03/judgify/internal/ent/generate/runtime"
	"github.com/huynhanx03/judgify/internal/testutil/dbtest"
)

func TestDailyRankingRefreshPublishesDeterministicTopTenForEveryBoardPostgres(t *testing.T) {
	ctx, database, client := openDailyRankingPostgres(t)
	repository, err := NewDailyRankingRepository(client)
	require.NoError(t, err)

	users := make([]rankingIntegrationUser, 14)
	for index := range users {
		users[index] = rankingIntegrationUser{
			id:       uuid.MustParse(fmt.Sprintf("00000000-0000-4000-8000-%012x", index+1)),
			username: fmt.Sprintf("daily-ranking-%02d", index+1),
		}
	}
	cleanupDailyRankingUsers(t, ctx, database, users)

	elementIDs := []string{
		constant.CultivationElementIDMetal,
		constant.CultivationElementIDWood,
		constant.CultivationElementIDWater,
		constant.CultivationElementIDFire,
		constant.CultivationElementIDEarth,
	}
	for index, user := range users {
		statusID := constant.UserStatusActiveID
		profilePublic := false
		deletedAt := any(nil)
		if index == 12 {
			statusID = constant.UserStatusSuspendedID
		}
		if index == 13 {
			deletedAt = time.Now().UTC()
		}
		_, err := database.ExecContext(ctx, `
			INSERT INTO users (id, username, status_id, profile_public, deleted_at)
			VALUES ($1, $2, $3, $4, $5)`,
			user.id, user.username, statusID, profilePublic, deletedAt,
		)
		require.NoError(t, err)

		totalExperience := rankingIntegrationScore(1000, index)
		rating := rankingIntegrationScore(2000, index)
		if index >= 12 {
			totalExperience += 100_000
			rating += 100_000
		}
		_, err = database.ExecContext(ctx, `
			INSERT INTO user_stats (id, user_id, total_exp, rating)
			VALUES ($1, $2, $3, $4)`, uuid.New(), user.id, totalExperience, rating)
		require.NoError(t, err)

		for elementIndex, elementID := range elementIDs {
			score := rankingIntegrationScore(int64(3000+elementIndex*1000), index)
			if index >= 12 {
				score += 100_000
			}
			_, err = database.ExecContext(ctx, `
				INSERT INTO user_element_exps (id, user_id, element_id, exp)
				VALUES ($1, $2, $3, $4)`, uuid.New(), user.id, elementID, score)
			require.NoError(t, err)
		}
	}
	assertDailyRankingIndexesUsed(t, ctx, database, elementIDs)

	day := nextDailyRankingDay(t, ctx, database)
	require.NoError(t, repository.Refresh(ctx, day))

	boards := []struct {
		board      entity.RankingBoard
		firstScore int64
	}{
		{entity.RankingBoardTotalExperience, 1000},
		{entity.RankingBoardContestRating, 2000},
		{entity.RankingBoardMetalExperience, 3000},
		{entity.RankingBoardWoodExperience, 4000},
		{entity.RankingBoardWaterExperience, 5000},
		{entity.RankingBoardFireExperience, 6000},
		{entity.RankingBoardEarthExperience, 7000},
	}
	for _, testCase := range boards {
		entries, err := repository.Find(ctx, testCase.board)
		require.NoError(t, err)
		require.Len(t, entries, 10, "board %d should cap the result at ten", testCase.board)
		require.Equal(t, users[0].id, entries[0].UserID)
		require.Equal(t, users[1].id, entries[1].UserID, "equal scores must break ties by user ID")
		require.Equal(t, testCase.firstScore, entries[0].Score, "board %d must use its own source", testCase.board)
		require.Equal(t, testCase.firstScore, entries[1].Score)
		require.Equal(t, users[0].username, entries[0].Username, "private profiles remain present on the ranking")
		require.Equal(t, 10, entries[9].Position)
	}

	// A same-day retry must leave the published snapshot intact.
	_, err = database.ExecContext(ctx, `UPDATE user_stats SET total_exp = 50_000 WHERE user_id = $1`, users[11].id)
	require.NoError(t, err)
	require.NoError(t, repository.Refresh(ctx, day))
	entries, err := repository.Find(ctx, entity.RankingBoardTotalExperience)
	require.NoError(t, err)
	require.Equal(t, users[0].id, entries[0].UserID)
	for _, entry := range entries {
		require.NotEqual(t, users[11].id, entry.UserID, "same-day retry must not replace the published snapshot")
	}

	for _, user := range users[5:12] {
		_, err := database.ExecContext(ctx, `UPDATE users SET status_id = $1 WHERE id = $2`, constant.UserStatusSuspendedID, user.id)
		require.NoError(t, err)
	}
	nextDay := mustParseDailyRankingDay(t, day).AddDate(0, 0, 1).Format(time.DateOnly)
	require.NoError(t, repository.Refresh(ctx, nextDay))
	for _, testCase := range boards {
		entries, err := repository.Find(ctx, testCase.board)
		require.NoError(t, err)
		require.Len(t, entries, 5, "stale slots must be removed when fewer users qualify")
		for index, entry := range entries {
			require.Equal(t, users[index].id, entry.UserID)
			require.Equal(t, index+1, entry.Position)
		}
	}
}

func assertDailyRankingIndexesUsed(
	t *testing.T,
	ctx context.Context,
	database *sql.DB,
	elementIDs []string,
) {
	t.Helper()
	transaction, err := database.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = transaction.Rollback() }()
	_, err = transaction.ExecContext(ctx, `SET LOCAL enable_seqscan = off`)
	require.NoError(t, err)
	_, err = transaction.ExecContext(ctx, `SET LOCAL enable_bitmapscan = off`)
	require.NoError(t, err)

	rows, err := transaction.QueryContext(
		ctx,
		"EXPLAIN (COSTS OFF) "+dailyRankingCandidatesQuery,
		constant.UserStatusActiveID,
		elementIDs[0], elementIDs[1], elementIDs[2], elementIDs[3], elementIDs[4],
	)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	var plan strings.Builder
	for rows.Next() {
		var line string
		require.NoError(t, rows.Scan(&line))
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	require.NoError(t, rows.Err())
	for _, indexName := range []string{
		"user_stats_total_exp_ranking_idx",
		"user_stats_rating_ranking_idx",
		"user_element_exps_ranking_idx",
	} {
		require.Contains(t, plan.String(), indexName)
	}
}

type rankingIntegrationUser struct {
	id       uuid.UUID
	username string
}

func openDailyRankingPostgres(t *testing.T) (context.Context, *sql.DB, *dbent.EntClient) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	database, err := sql.Open("postgres", dbtest.RequireDatabaseURL(t))
	require.NoError(t, err)
	database.SetMaxOpenConns(4)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	require.NoError(t, database.PingContext(ctx))

	driver := entsql.OpenDB(dialect.Postgres, database)
	generated := generate.NewClient(generate.Driver(driver))
	client := dbent.WrapClientWithDriver(generated, driver, nil)
	t.Cleanup(func() { require.NoError(t, client.Shutdown(context.Background())) })
	return ctx, database, client
}

func cleanupDailyRankingUsers(t *testing.T, ctx context.Context, database *sql.DB, users []rankingIntegrationUser) {
	t.Helper()
	t.Cleanup(func() {
		for _, user := range users {
			_, err := database.ExecContext(ctx, `DELETE FROM ranking_entries WHERE user_id = $1`, user.id)
			require.NoError(t, err)
			_, err = database.ExecContext(ctx, `DELETE FROM user_element_exps WHERE user_id = $1`, user.id)
			require.NoError(t, err)
			_, err = database.ExecContext(ctx, `DELETE FROM user_stats WHERE user_id = $1`, user.id)
			require.NoError(t, err)
			_, err = database.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, user.id)
			require.NoError(t, err)
		}
	})
}

func rankingIntegrationScore(base int64, index int) int64 {
	if index < 2 {
		return base
	}
	return base - int64(index*10)
}

func nextDailyRankingDay(t *testing.T, ctx context.Context, database *sql.DB) string {
	t.Helper()
	var latest sql.NullString
	err := database.QueryRowContext(ctx, `
		SELECT MAX(scope_id)
		FROM command_receipts
		WHERE receipt_type = 'cultivation.ranking.refresh.v1'
		  AND scope_type = 'global' AND tenant_id IS NULL`).Scan(&latest)
	require.NoError(t, err)
	candidate := time.Now().UTC().AddDate(1, 0, 0)
	if latest.Valid {
		lastDay := mustParseDailyRankingDay(t, latest.String)
		if !candidate.After(lastDay) {
			candidate = lastDay.AddDate(0, 0, 1)
		}
	}
	return candidate.Format(time.DateOnly)
}

func mustParseDailyRankingDay(t *testing.T, day string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.DateOnly, day)
	require.NoError(t, err)
	return parsed
}
