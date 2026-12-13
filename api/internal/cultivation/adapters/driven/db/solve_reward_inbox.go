package db

import (
	"context"
	stdsql "database/sql"
	"errors"
	"fmt"
	"time"

	commoninbox "github.com/huynhanx03/go-common/pkg/mq/inbox"
)

type solveRewardTransactionKey struct{}

type solveRewardInboxTransaction struct {
	ctx context.Context
	tx  *stdsql.Tx
}

var _ commoninbox.Store = (*SolveRewardProjector)(nil)
var _ commoninbox.Transaction = (*solveRewardInboxTransaction)(nil)

// Begin inserts the inbox receipt and opens the transaction used by the
// projection. The receipt and projection commit together before JetStream ack.
func (projector *SolveRewardProjector) Begin(
	ctx context.Context,
	key commoninbox.Key,
) (commoninbox.Transaction, bool, error) {
	tx, err := projector.db.BeginTx(ctx, &stdsql.TxOptions{Isolation: stdsql.LevelReadCommitted})
	if err != nil {
		return nil, false, fmt.Errorf("begin solve reward inbox transaction: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO mq_inbox (consumer, message_id)
		VALUES ($1, $2)
		ON CONFLICT (consumer, message_id) DO NOTHING`,
		key.Consumer, key.MessageID,
	)
	if err != nil {
		return nil, false, errors.Join(
			fmt.Errorf("insert solve reward inbox receipt: %w", err), tx.Rollback(),
		)
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return nil, false, errors.Join(
			fmt.Errorf("read solve reward inbox insert result: %w", err), tx.Rollback(),
		)
	}
	if inserted == 0 {
		if err := tx.Rollback(); err != nil {
			return nil, false, fmt.Errorf("rollback duplicate solve reward inbox receipt: %w", err)
		}
		return nil, true, nil
	}
	transactionContext := context.WithValue(ctx, solveRewardTransactionKey{}, tx)
	return &solveRewardInboxTransaction{ctx: transactionContext, tx: tx}, false, nil
}

// PruneSolveRewardInbox removes only expired receipts for the named consumer.
// The processed-transition ledger remains the permanent business idempotency record.
func (projector *SolveRewardProjector) PruneSolveRewardInbox(
	ctx context.Context,
	consumer string,
	before time.Time,
	limit int,
) (int64, error) {
	result, err := projector.db.ExecContext(ctx, `
		WITH expired AS (
			SELECT id
			FROM mq_inbox
			WHERE consumer = $1 AND created_at < $2
			ORDER BY created_at
			LIMIT $3
			FOR UPDATE SKIP LOCKED
		)
		DELETE FROM mq_inbox AS receipt
		USING expired
		WHERE receipt.id = expired.id`,
		consumer, before, limit,
	)
	if err != nil {
		return 0, fmt.Errorf("prune expired solve reward inbox receipts: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read solve reward inbox prune count: %w", err)
	}
	return deleted, nil
}

func (transaction *solveRewardInboxTransaction) Context() context.Context {
	return transaction.ctx
}

func (transaction *solveRewardInboxTransaction) Commit() error {
	return transaction.tx.Commit()
}

func (transaction *solveRewardInboxTransaction) Rollback() error {
	return transaction.tx.Rollback()
}

func solveRewardTransactionFromContext(ctx context.Context) (*stdsql.Tx, bool) {
	tx, ok := ctx.Value(solveRewardTransactionKey{}).(*stdsql.Tx)
	return tx, ok && tx != nil
}
