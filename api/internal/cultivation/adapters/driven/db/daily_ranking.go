package db

import (
	"context"
	stdsql "database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	"github.com/huynhanx03/judgify/internal/constant"
	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	dailyRankingRefreshLockNamespace = 198721
	dailyRankingRefreshLockKey       = 7
	dailyRankingLimit                = 10
	dailyRankingReceiptType          = "cultivation.ranking.refresh.v1"
	dailyRankingReceiptScope         = "global"
)

const dailyRankingCandidatesQuery = `
	WITH candidates AS (
	(SELECT 1::smallint AS board, stats.user_id, stats.total_exp AS score
	FROM user_stats AS stats
	WHERE stats.deleted_at IS NULL
	  AND EXISTS (
		SELECT 1 FROM users AS account
		WHERE account.id = stats.user_id
		  AND account.status_id = $1 AND account.deleted_at IS NULL
	  )
	ORDER BY stats.total_exp DESC, stats.user_id ASC
	LIMIT 10)
	UNION ALL
	(SELECT 2::smallint AS board, stats.user_id, stats.rating::bigint AS score
	FROM user_stats AS stats
	WHERE stats.deleted_at IS NULL
	  AND EXISTS (
		SELECT 1 FROM users AS account
		WHERE account.id = stats.user_id
		  AND account.status_id = $1 AND account.deleted_at IS NULL
	  )
	ORDER BY stats.rating DESC, stats.user_id ASC
	LIMIT 10)
	UNION ALL
	(SELECT 3::smallint AS board, stats.user_id, stats.exp AS score
	FROM user_element_exps AS stats
	JOIN users AS account ON account.id = stats.user_id
	JOIN elements ON elements.id = stats.element_id AND elements.deleted_at IS NULL
	WHERE stats.deleted_at IS NULL AND stats.element_id = $2::uuid
	  AND account.status_id = $1 AND account.deleted_at IS NULL
	ORDER BY stats.exp DESC, stats.user_id ASC
	LIMIT 10)
	UNION ALL
	(SELECT 4::smallint AS board, stats.user_id, stats.exp AS score
	FROM user_element_exps AS stats
	JOIN users AS account ON account.id = stats.user_id
	JOIN elements ON elements.id = stats.element_id AND elements.deleted_at IS NULL
	WHERE stats.deleted_at IS NULL AND stats.element_id = $3::uuid
	  AND account.status_id = $1 AND account.deleted_at IS NULL
	ORDER BY stats.exp DESC, stats.user_id ASC
	LIMIT 10)
	UNION ALL
	(SELECT 5::smallint AS board, stats.user_id, stats.exp AS score
	FROM user_element_exps AS stats
	JOIN users AS account ON account.id = stats.user_id
	JOIN elements ON elements.id = stats.element_id AND elements.deleted_at IS NULL
	WHERE stats.deleted_at IS NULL AND stats.element_id = $4::uuid
	  AND account.status_id = $1 AND account.deleted_at IS NULL
	ORDER BY stats.exp DESC, stats.user_id ASC
	LIMIT 10)
	UNION ALL
	(SELECT 6::smallint AS board, stats.user_id, stats.exp AS score
	FROM user_element_exps AS stats
	JOIN users AS account ON account.id = stats.user_id
	JOIN elements ON elements.id = stats.element_id AND elements.deleted_at IS NULL
	WHERE stats.deleted_at IS NULL AND stats.element_id = $5::uuid
	  AND account.status_id = $1 AND account.deleted_at IS NULL
	ORDER BY stats.exp DESC, stats.user_id ASC
	LIMIT 10)
	UNION ALL
	(SELECT 7::smallint AS board, stats.user_id, stats.exp AS score
	FROM user_element_exps AS stats
	JOIN users AS account ON account.id = stats.user_id
	JOIN elements ON elements.id = stats.element_id AND elements.deleted_at IS NULL
	WHERE stats.deleted_at IS NULL AND stats.element_id = $6::uuid
	  AND account.status_id = $1 AND account.deleted_at IS NULL
	ORDER BY stats.exp DESC, stats.user_id ASC
	LIMIT 10)
)
SELECT board,
	ROW_NUMBER() OVER (PARTITION BY board ORDER BY score DESC, user_id ASC)::integer AS position,
	user_id, score
FROM candidates
ORDER BY board, position`

type dailyRankingSlot struct {
	ID        uuid.UUID
	CreatedAt time.Time
}

type DailyRankingRepository struct {
	client *internalent.EntClient
}

func NewDailyRankingRepository(client *internalent.EntClient) (*DailyRankingRepository, error) {
	if client == nil || client.Client() == nil {
		return nil, entity.ErrInvalidRankingQuery
	}
	return &DailyRankingRepository{client: client}, nil
}

var _ ports.DailyRankingRepository = (*DailyRankingRepository)(nil)

func (repository *DailyRankingRepository) Find(
	ctx context.Context,
	board entity.RankingBoard,
) ([]entity.DailyRankingEntry, error) {
	if ctx == nil || !board.Valid() {
		return nil, entity.ErrInvalidRankingQuery
	}
	rows, err := repository.client.DB(ctx).RankingEntry.QueryContext(ctx, `
		SELECT ROW_NUMBER() OVER (ORDER BY ranking.position)::integer,
			ranking.user_id, account.username, ranking.score
		FROM ranking_entries AS ranking
		JOIN users AS account ON account.id = ranking.user_id
		WHERE ranking.board = $1
		  AND account.status_id = $2
		  AND account.deleted_at IS NULL
		  AND ranking.position <= $3
		ORDER BY ranking.position ASC
		LIMIT $3`, int(board), constant.UserStatusActiveID, dailyRankingLimit)
	if err != nil {
		return nil, fmt.Errorf("find daily ranking: %w", err)
	}
	defer func() { _ = rows.Close() }()

	entries := make([]entity.DailyRankingEntry, 0, dailyRankingLimit)
	for rows.Next() {
		var entry entity.DailyRankingEntry
		if err := rows.Scan(&entry.Position, &entry.UserID, &entry.Username, &entry.Score); err != nil {
			return nil, fmt.Errorf("scan daily ranking: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate daily ranking: %w", err)
	}
	return entries, nil
}

func (repository *DailyRankingRepository) Refresh(ctx context.Context, scheduledDay string) error {
	if ctx == nil {
		return entity.ErrInvalidRankingQuery
	}
	if _, err := time.Parse(time.DateOnly, scheduledDay); err != nil {
		return entity.ErrInvalidRankingQuery
	}
	return repository.client.DoInTx(ctx, func(txCtx context.Context) error {
		executor := repository.client.DB(txCtx).RankingEntry
		if _, err := executor.ExecContext(txCtx,
			`SELECT pg_advisory_xact_lock($1, $2)`,
			dailyRankingRefreshLockNamespace, dailyRankingRefreshLockKey,
		); err != nil {
			return fmt.Errorf("lock daily ranking refresh: %w", err)
		}

		latestDay, err := latestDailyRankingDay(txCtx, executor)
		if err != nil {
			return fmt.Errorf("read latest daily ranking receipt: %w", err)
		}
		if latestDay >= scheduledDay {
			return nil
		}

		rows, err := executor.QueryContext(
			txCtx, dailyRankingCandidatesQuery,
			constant.UserStatusActiveID,
			constant.CultivationElementIDMetal,
			constant.CultivationElementIDWood,
			constant.CultivationElementIDWater,
			constant.CultivationElementIDFire,
			constant.CultivationElementIDEarth,
		)
		if err != nil {
			return fmt.Errorf("select daily ranking candidates: %w", err)
		}
		entries, readErr := readDailyRankingCandidates(rows)
		closeErr := rows.Close()
		if readErr != nil || closeErr != nil {
			return errors.Join(readErr, closeErr)
		}

		previous, err := existingDailyRankingSlots(txCtx, executor)
		if err != nil {
			return fmt.Errorf("read existing daily ranking slots: %w", err)
		}
		if _, err := executor.ExecContext(txCtx, `DELETE FROM ranking_entries`); err != nil {
			return fmt.Errorf("replace daily ranking entries: %w", err)
		}
		if len(entries) > 0 {
			statement, arguments := insertDailyRankingEntries(entries, previous, time.Now().UTC())
			if _, err := executor.ExecContext(txCtx, statement, arguments...); err != nil {
				return fmt.Errorf("publish daily ranking entries: %w", err)
			}
		}
		if err := createDailyRankingReceipt(txCtx, executor, scheduledDay, len(entries)); err != nil {
			return fmt.Errorf("record daily ranking publish: %w", err)
		}
		return nil
	})
}

func existingDailyRankingSlots(ctx context.Context, executor interface {
	QueryContext(context.Context, string, ...any) (*stdsql.Rows, error)
}) (map[[2]int]dailyRankingSlot, error) {
	rows, err := executor.QueryContext(ctx, `
		SELECT id, board, position, created_at
		FROM ranking_entries
		FOR UPDATE`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	slots := make(map[[2]int]dailyRankingSlot, dailyRankingLimit*entity.RankingBoardCount)
	for rows.Next() {
		var slot dailyRankingSlot
		var board, position int
		if err := rows.Scan(&slot.ID, &board, &position, &slot.CreatedAt); err != nil {
			return nil, err
		}
		slots[[2]int{board, position}] = slot
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return slots, nil
}

func latestDailyRankingDay(ctx context.Context, executor interface {
	QueryContext(context.Context, string, ...any) (*stdsql.Rows, error)
}) (string, error) {
	rows, err := executor.QueryContext(ctx, `
		SELECT MAX(scope_id)
		FROM command_receipts
		WHERE receipt_type = $1 AND scope_type = $2 AND tenant_id IS NULL`,
		dailyRankingReceiptType, dailyRankingReceiptScope,
	)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	var day stdsql.NullString
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", err
		}
		return "", nil
	}
	if err := rows.Scan(&day); err != nil {
		return "", err
	}
	if !day.Valid {
		return "", nil
	}
	return day.String, nil
}

func createDailyRankingReceipt(ctx context.Context, executor interface {
	ExecContext(context.Context, string, ...any) (stdsql.Result, error)
}, scheduledDay string, slotCount int) error {
	key := uuid.NewSHA1(uuid.NameSpaceURL, []byte("judgify:daily-ranking:"+scheduledDay))
	_, err := executor.ExecContext(ctx, `
		INSERT INTO command_receipts (
			id, receipt_type, scope_type, scope_id, tenant_id, idempotency_key, result_payload
		) VALUES ($1, $2, $3, $4, NULL, $5, jsonb_build_object('slot_count', $6::integer))`,
		commonent.NewUUID(), dailyRankingReceiptType, dailyRankingReceiptScope,
		scheduledDay, key, slotCount,
	)
	return err
}

func readDailyRankingCandidates(rows *stdsql.Rows) ([]entity.DailyRankingEntry, error) {
	entries := make([]entity.DailyRankingEntry, 0, entity.RankingBoardCount*dailyRankingLimit)
	for rows.Next() {
		var entry entity.DailyRankingEntry
		var board int
		if err := rows.Scan(&board, &entry.Position, &entry.UserID, &entry.Score); err != nil {
			return nil, fmt.Errorf("scan daily ranking candidate: %w", err)
		}
		if !entity.RankingBoard(board).Valid() || entry.Position < 1 || entry.Position > dailyRankingLimit ||
			entry.UserID == uuid.Nil || entry.Score < 0 {
			return nil, ErrSolveRewardInvariant
		}
		entry.Board = entity.RankingBoard(board)
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate daily ranking candidates: %w", err)
	}
	return entries, nil
}

func insertDailyRankingEntries(
	entries []entity.DailyRankingEntry,
	previous map[[2]int]dailyRankingSlot,
	updatedAt time.Time,
) (string, []any) {
	var statement strings.Builder
	statement.WriteString(`INSERT INTO ranking_entries (id, board, position, user_id, score, created_at, updated_at) VALUES `)
	arguments := make([]any, 0, len(entries)*7)
	for index, entry := range entries {
		if index > 0 {
			statement.WriteByte(',')
		}
		base := index*7 + 1
		fmt.Fprintf(&statement, "($%d, $%d, $%d, $%d, $%d, $%d, $%d)",
			base, base+1, base+2, base+3, base+4, base+5, base+6)
		slot, exists := previous[[2]int{int(entry.Board), entry.Position}]
		if !exists {
			slot = dailyRankingSlot{ID: commonent.NewUUID(), CreatedAt: updatedAt}
		}
		arguments = append(arguments, slot.ID, int(entry.Board), entry.Position, entry.UserID, entry.Score,
			slot.CreatedAt, updatedAt)
	}
	return statement.String(), arguments
}
