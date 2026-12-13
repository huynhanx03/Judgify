package transaction

import (
	"context"
	"database/sql"
	"errors"

	"go.uber.org/zap"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	"github.com/huynhanx03/judgify/internal/platform/logging"

	"github.com/huynhanx03/judgify/internal/authctx"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

// EntUnitOfWork implements UnitOfWork with the generated Ent client.
type EntUnitOfWork struct {
	client  *generate.Client
	manager *commonent.TxManager[*generate.Tx]
	options *sql.TxOptions
	join    bool
}

// NewEntUnitOfWork creates a transaction boundary. A nil client is retained as
// an invalid value so dependency-injection mistakes fail through Within rather
// than panicking during process construction.
func NewEntUnitOfWork(client *generate.Client) *EntUnitOfWork {
	if client == nil {
		return &EntUnitOfWork{}
	}
	manager := newEntTxManager(client)
	return &EntUnitOfWork{client: client, manager: manager}
}

// NewEntUnitOfWorkWithOptions creates a transaction boundary with explicit
// database isolation/read-only semantics. The options are copied so callers
// cannot mutate a live unit of work after construction.
func NewEntUnitOfWorkWithOptions(
	client *generate.Client,
	options sql.TxOptions,
) *EntUnitOfWork {
	copy := options
	if client == nil {
		return &EntUnitOfWork{options: &copy}
	}
	manager := newEntTxManager(client)
	return &EntUnitOfWork{client: client, manager: manager, options: &copy}
}

// NewEntUnitOfWorkWithManager binds this boundary to the process-owned
// transaction manager for the Ent client. Reuse the manager across domains so
// nested service calls join the same physical transaction.
func NewEntUnitOfWorkWithManager(
	client *generate.Client,
	manager *commonent.TxManager[*generate.Tx],
) *EntUnitOfWork {
	return &EntUnitOfWork{client: client, manager: manager, join: true}
}

// NewEntUnitOfWorkWithManagerAndOptions applies options only when this unit of
// work opens the outer transaction. Nested calls join their caller's existing
// transaction and keep its isolation settings.
func NewEntUnitOfWorkWithManagerAndOptions(
	client *generate.Client,
	manager *commonent.TxManager[*generate.Tx],
	options sql.TxOptions,
) *EntUnitOfWork {
	copy := options
	return &EntUnitOfWork{client: client, manager: manager, options: &copy, join: true}
}

func newEntTxManager(client *generate.Client) *commonent.TxManager[*generate.Tx] {
	return commonent.NewTxManager(
		client.Tx,
		func(ctx context.Context, tx *generate.Tx) context.Context {
			return generate.NewTxContext(ctx, tx)
		},
	)
}

var _ UnitOfWork = (*EntUnitOfWork)(nil)

// Within commits only after fn succeeds. Transaction callback failure rolls
// back; panic invalidates the scoped context, rolls back, and is re-panicked by
// the shared Ent contract. Completion callbacks run after the physical outcome.
func (unit *EntUnitOfWork) Within(ctx context.Context, fn func(context.Context) error) (resultErr error) {
	if unit == nil || unit.client == nil || unit.manager == nil || ctx == nil || fn == nil {
		return ErrInvalidUnitOfWork
	}
	if current, ok := scopeFrom(ctx); ok {
		if !current.valid.Load() {
			return ErrTransactionClosed
		}
		if current.manager != unit.manager {
			return ErrTransactionMismatch
		}
		if unit.join {
			return fn(ctx)
		}
		return ErrNestedTransaction
	}

	var current *scope
	defer func() {
		recovered := recover()
		if recovered != nil {
			// WithTx has already attempted rollback before re-panicking. Completion
			// callbacks still run exactly once, but their failures never replace
			// the original panic.
			completionErr := finishCompletion(ctx, current, false)
			logCompletionFailure(ctx, completionErr, false)
			panic(recovered)
		}
	}()
	var begin func(context.Context) (*generate.Tx, error)
	if unit.options != nil {
		begin = unit.begin
	}
	transactionErr := unit.manager.DoInTxWith(ctx, begin, func(txCtx context.Context, tx *generate.Tx) error {
		scopeValue := newScope(unit.manager, tx.Client())
		// Assign the outer variable so callbacks remain available only after
		// WithTx has reported a successful physical commit.
		current = scopeValue
		txCtx = bind(txCtx, scopeValue)
		if tenantScope, ok := tenantctx.FromContext(ctx); ok {
			if err := tenantctx.BindSQLScope(txCtx, tx); err != nil {
				return err
			}
			tenantScope.MarkSQLBound()
		}
		if userID, ok := authctx.UserID(ctx); ok {
			if err := tenantctx.BindPrincipalSQL(txCtx, userID, tx); err != nil {
				return err
			}
		}
		if tenantctx.IsOperationWorker(ctx) {
			if err := tenantctx.BindOperationWorkerSQL(txCtx, tx); err != nil {
				return err
			}
		}
		defer scopeValue.close()
		return fn(txCtx)
	})
	committed := transactionErr == nil
	completionErr := finishCompletion(ctx, current, committed)
	if completionErr != nil {
		logCompletionFailure(ctx, completionErr, committed)
	}
	if transactionErr != nil {
		if completionErr != nil {
			return errors.Join(transactionErr, completionErr)
		}
		return transactionErr
	}
	return completionErr
}

func (unit *EntUnitOfWork) begin(ctx context.Context) (*generate.Tx, error) {
	if unit.options == nil {
		return unit.client.Tx(ctx)
	}
	copy := *unit.options
	return unit.client.BeginTx(ctx, &copy)
}

func finishCompletion(ctx context.Context, current *scope, committed bool) error {
	if current == nil {
		return nil
	}
	callbacks := current.drain()
	current.discard()
	return runAfterCompletion(ctx, committed, callbacks)
}

func logCompletionFailure(ctx context.Context, err error, committed bool) {
	if err == nil {
		return
	}
	classification := ErrAfterCompletion
	message := "transaction completion callbacks failed"
	if committed {
		classification = ErrPostCommit
		message = "database committed but post-commit callbacks failed"
	}
	logger.FromContext(ctx).Error(
		message,
		zap.Bool("database_committed", committed),
		zap.Int("failed_callbacks", completionFailureCount(err)),
		zap.Error(classification),
	)
}

func completionFailureCount(err error) int {
	if failure, ok := err.(*PostCommitError); ok && failure != nil {
		return len(failure.causes)
	}
	if failure, ok := err.(*CompletionError); ok && failure != nil {
		return len(failure.causes)
	}
	return 1
}
