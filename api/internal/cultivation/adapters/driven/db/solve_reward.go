package db

import (
	"context"
	"crypto/subtle"
	stdsql "database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/huynhanx03/judgify/internal/platform/correlation"

	cultivationcontract "github.com/huynhanx03/judgify/internal/cultivation/contract"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ports"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const (
	maximumSolveRewardOutboxPayloadBytes = 256 << 10
	maximumSolveRewardReconcileBatch     = 512
)

var (
	ErrInvalidSolveRewardProjector = errors.New("cultivation solve reward projector: invalid operation")
	ErrSolveRewardConflict         = errors.New("cultivation solve reward projector: conflicting event evidence")
	ErrSolveRewardInvariant        = errors.New("cultivation solve reward projector: projection invariant violated")
)

type solveRewardSQLDatabase interface {
	BeginTx(context.Context, *stdsql.TxOptions) (*stdsql.Tx, error)
	ExecContext(context.Context, string, ...any) (stdsql.Result, error)
	QueryContext(context.Context, string, ...any) (*stdsql.Rows, error)
}

type solveRewardCursor struct {
	ID                  uuid.UUID
	SolveID             uuid.UUID
	UserID              uuid.UUID
	ProblemID           uuid.UUID
	LastAppliedVersion  int64
	CurrentStatus       string
	ActiveLedgerEntryID *uuid.UUID
	LastEventID         *uuid.UUID
	LastEventHash       []byte
	ReconciliationState string
	MissingFromVersion  *int64
	MissingToVersion    *int64
}

type solveRewardApplication struct {
	Outcome              ports.SolveRewardOutcome
	LedgerEntryID        *uuid.UUID
	TotalExperienceDelta int64
	ElementDeltaCount    int
}

// SolveRewardProjector serializes every solve aggregate through a cursor and
// writes accounting and projections in one PostgreSQL transaction. JetStream
// delivers promptly; retained outbox events recover gaps and missed messages.
type SolveRewardProjector struct {
	db    solveRewardSQLDatabase
	newID func() uuid.UUID
}

func NewSolveRewardProjector(client *dbent.EntClient) (*SolveRewardProjector, error) {
	if client == nil {
		return nil, ErrInvalidSolveRewardProjector
	}
	driver, ok := client.DialectDriver()
	if !ok {
		return nil, ErrInvalidSolveRewardProjector
	}
	sqlDriver, ok := driver.(*entsql.Driver)
	if !ok || sqlDriver.DB() == nil {
		return nil, ErrInvalidSolveRewardProjector
	}
	return &SolveRewardProjector{db: sqlDriver.DB(), newID: uuid.New}, nil
}

var _ ports.SolveRewardProjector = (*SolveRewardProjector)(nil)

func (projector *SolveRewardProjector) ApplySolveChange(
	ctx context.Context,
	event submissioncontract.ProblemSolveStatusChangedV1,
) (ports.SolveRewardResult, error) {
	if projector == nil || projector.db == nil || projector.newID == nil || ctx == nil {
		return ports.SolveRewardResult{}, ErrInvalidSolveRewardProjector
	}
	if err := ctx.Err(); err != nil {
		return ports.SolveRewardResult{}, err
	}
	scope, ok := tenantctx.FromContext(ctx)
	tenantID, concrete := scope.TenantID()
	if !ok || !concrete || tenantID != event.TenantID {
		return ports.SolveRewardResult{}, permanentSolveReward(ErrSolveRewardConflict)
	}
	incoming, err := cultivationcontract.DecodeSolveRewardChange(event)
	if err != nil {
		return ports.SolveRewardResult{}, ports.PermanentSolveReward(err)
	}

	tx, borrowedTransaction := solveRewardTransactionFromContext(ctx)
	ownsTransaction := !borrowedTransaction
	if ownsTransaction {
		tx, err = projector.db.BeginTx(ctx, &stdsql.TxOptions{Isolation: stdsql.LevelReadCommitted})
		if err != nil {
			return ports.SolveRewardResult{}, fmt.Errorf("begin solve reward projection: %w", err)
		}
	}
	if ownsTransaction {
		defer func() { _ = tx.Rollback() }()
	}
	if err := tenantctx.BindSQLScope(ctx, tx); err != nil {
		return ports.SolveRewardResult{}, err
	}
	now, err := solveRewardDatabaseNow(ctx, tx)
	if err != nil {
		return ports.SolveRewardResult{}, err
	}
	canonical, err := readCanonicalSolveRewardChange(ctx, tx, incoming.EventID)
	if errors.Is(err, stdsql.ErrNoRows) {
		return ports.SolveRewardResult{}, permanentSolveReward(ErrSolveRewardConflict)
	}
	if err != nil {
		return ports.SolveRewardResult{}, err
	}
	if !sameSolveRewardChange(incoming, canonical) {
		return ports.SolveRewardResult{}, permanentSolveReward(ErrSolveRewardConflict)
	}
	cursor, err := projector.lockOrCreateSolveRewardCursor(ctx, tx, canonical, now)
	if err != nil {
		return ports.SolveRewardResult{}, err
	}
	if canonical.To.Version <= cursor.LastAppliedVersion {
		result, err := readDuplicateSolveRewardResult(ctx, tx, cursor, canonical)
		if err != nil {
			return ports.SolveRewardResult{}, err
		}
		if err := commitSolveRewardProjection(tx, ownsTransaction, "commit duplicate solve reward delivery"); err != nil {
			return ports.SolveRewardResult{}, err
		}
		return result, nil
	}
	if canonical.To.Version > cursor.LastAppliedVersion+1 {
		if err := markSolveRewardGap(ctx, tx, cursor, canonical.From.Version, now); err != nil {
			return ports.SolveRewardResult{}, err
		}
		if err := commitSolveRewardProjection(tx, ownsTransaction, "commit solve reward gap"); err != nil {
			return ports.SolveRewardResult{}, err
		}
		return ports.SolveRewardResult{Outcome: ports.SolveRewardGapDeferred}, nil
	}
	if canonical.From.Version != cursor.LastAppliedVersion ||
		canonical.From.Status != cursor.CurrentStatus {
		return ports.SolveRewardResult{}, permanentSolveReward(ErrSolveRewardConflict)
	}

	application, err := projector.applyContiguousSolveReward(ctx, tx, cursor, canonical, now)
	if err != nil {
		return ports.SolveRewardResult{}, err
	}
	if err := advanceSolveRewardCursor(ctx, tx, cursor, canonical, application, now); err != nil {
		return ports.SolveRewardResult{}, err
	}
	if err := commitSolveRewardProjection(tx, ownsTransaction, "commit solve reward projection"); err != nil {
		return ports.SolveRewardResult{}, err
	}
	return ports.SolveRewardResult{
		Outcome: application.Outcome, ChangeApplied: true,
		LedgerEntryID:        application.LedgerEntryID,
		TotalExperienceDelta: application.TotalExperienceDelta,
		ElementDeltaCount:    application.ElementDeltaCount,
	}, nil
}

func commitSolveRewardProjection(tx *stdsql.Tx, owned bool, operation string) error {
	if !owned {
		return nil
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	return nil
}

// ReconcileSolveRewards replays durable solve events retained in the outbox.
// It selects the next aggregate version, so broker delivery order and inbox
// receipt expiry do not affect progression correctness.
func (projector *SolveRewardProjector) ReconcileSolveRewards(
	ctx context.Context,
	limit int,
) (int, error) {
	if projector == nil || projector.db == nil || ctx == nil ||
		limit <= 0 || limit > maximumSolveRewardReconcileBatch {
		return 0, ErrInvalidSolveRewardProjector
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	tx, err := projector.db.BeginTx(ctx, &stdsql.TxOptions{Isolation: stdsql.LevelReadCommitted})
	if err != nil {
		return 0, fmt.Errorf("begin solve reward reconciliation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	tenantRows, err := tx.QueryContext(ctx,
		`SELECT id FROM organizations WHERE type = 'tenant' ORDER BY id`,
	)
	if err != nil {
		return 0, fmt.Errorf("load active tenant scopes for solve reward reconciliation: %w", err)
	}
	tenantIDs := make([]uuid.UUID, 0, 16)
	for tenantRows.Next() {
		var id uuid.UUID
		if err := tenantRows.Scan(&id); err != nil {
			_ = tenantRows.Close()
			return 0, fmt.Errorf("scan tenant scope for solve reward reconciliation: %w", err)
		}
		tenantIDs = append(tenantIDs, id)
	}
	if err := tenantRows.Err(); err != nil {
		_ = tenantRows.Close()
		return 0, fmt.Errorf("iterate tenant scopes for solve reward reconciliation: %w", err)
	}
	if err := tenantRows.Close(); err != nil {
		return 0, fmt.Errorf("close tenant scopes for solve reward reconciliation: %w", err)
	}
	scope, err := tenantctx.All(tenantIDs)
	if err != nil {
		return 0, fmt.Errorf("build tenant scopes for solve reward reconciliation: %w", err)
	}
	scopeCtx := tenantctx.WithContext(ctx, scope)
	if err := tenantctx.BindSQLScope(scopeCtx, tx); err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(
		scopeCtx,
		canonicalSolveRewardEventSelect+`
		LEFT JOIN solve_reward_cursors AS cursor ON cursor.solve_id = event.aggregate_id
		WHERE event.event_type = $1
		  AND event.aggregate_type = $2
		  AND event.payload IS NOT NULL
		  AND (
			(event.aggregate_version = cursor.last_applied_version + 1)
			OR (cursor.id IS NULL AND event.aggregate_version = (
				SELECT MIN(candidate.aggregate_version)
				FROM outbox_events AS candidate
				WHERE candidate.event_type = $1
				  AND candidate.aggregate_type = $2
				  AND candidate.aggregate_id = event.aggregate_id
			))
		  )
		ORDER BY event.aggregate_id, event.aggregate_version
		LIMIT $3`,
		submissioncontract.EventProblemSolveStatusChangedV1,
		submissioncontract.AggregateUserProblemSolve,
		limit,
	)
	if err != nil {
		return 0, fmt.Errorf("query unreconciled solve reward events: %w", err)
	}
	events := make([]submissioncontract.ProblemSolveStatusChangedV1, 0, limit)
	for rows.Next() {
		event, scanErr := scanCanonicalSolveRewardEvent(rows)
		if scanErr != nil {
			_ = rows.Close()
			return 0, scanErr
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("iterate unreconciled solve reward events: %w", err)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close solve reward reconciliation rows: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit solve reward reconciliation read: %w", err)
	}

	processed := 0
	for _, event := range events {
		eventCtx := correlation.WithContext(ctx, event.CorrelationID)
		if !tenantInScope(scope, event.TenantID) {
			return processed, permanentSolveReward(ErrSolveRewardConflict)
		}
		tenantScope, err := tenantctx.Tenant(event.TenantID)
		if err != nil {
			return processed, permanentSolveReward(ErrSolveRewardConflict)
		}
		eventCtx = tenantctx.WithContext(eventCtx, tenantScope)
		_, applyErr := projector.ApplySolveChange(eventCtx, event)
		if applyErr != nil {
			return processed, fmt.Errorf("apply reconciled solve reward transition: %w", applyErr)
		}
		processed++
	}
	return processed, nil
}

func tenantInScope(scope tenantctx.Scope, tenantID uuid.UUID) bool {
	for _, id := range scope.TenantIDs() {
		if id == tenantID {
			return true
		}
	}
	return false
}

func solveRewardDatabaseNow(ctx context.Context, tx *stdsql.Tx) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP").Scan(&now); err != nil {
		return time.Time{}, fmt.Errorf("read solve reward database time: %w", err)
	}
	if now.IsZero() {
		return time.Time{}, permanentSolveReward(ErrSolveRewardInvariant)
	}
	return now.UTC(), nil
}

func (projector *SolveRewardProjector) lockOrCreateSolveRewardCursor(
	ctx context.Context,
	tx *stdsql.Tx,
	transition cultivationcontract.SolveRewardChange,
	now time.Time,
) (solveRewardCursor, error) {
	id := projector.newID()
	if id == uuid.Nil {
		return solveRewardCursor{}, ErrInvalidSolveRewardProjector
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO solve_reward_cursors (
			id, solve_id, user_id, problem_id, last_applied_version,
			current_status, reconciliation_state, created_at, updated_at
		) VALUES ($1,$2,$3,$4,0,'unsolved','ready',$5,$5)
		ON CONFLICT (solve_id) DO NOTHING`,
		id, transition.SolveID, transition.UserID, transition.ProblemID, now,
	); err != nil {
		return solveRewardCursor{}, mapSolveRewardWriteError("create cursor", err)
	}

	var (
		cursor                  solveRewardCursor
		activeLedger, lastEvent uuid.NullUUID
		missingFrom, missingTo  stdsql.NullInt64
	)
	err := tx.QueryRowContext(ctx, `
		SELECT id, solve_id, user_id, problem_id, last_applied_version,
			current_status, active_ledger_entry_id, last_event_id,
			last_event_hash, reconciliation_state,
			missing_from_version, missing_to_version
		FROM solve_reward_cursors
		WHERE solve_id = $1
		FOR UPDATE`, transition.SolveID).Scan(
		&cursor.ID, &cursor.SolveID, &cursor.UserID, &cursor.ProblemID,
		&cursor.LastAppliedVersion, &cursor.CurrentStatus, &activeLedger,
		&lastEvent, &cursor.LastEventHash,
		&cursor.ReconciliationState, &missingFrom, &missingTo,
	)
	if err != nil {
		return solveRewardCursor{}, fmt.Errorf("lock solve reward cursor: %w", err)
	}
	cursor.ActiveLedgerEntryID = nullUUIDPointer(activeLedger)
	cursor.LastEventID = nullUUIDPointer(lastEvent)
	cursor.MissingFromVersion = nullInt64Pointer(missingFrom)
	cursor.MissingToVersion = nullInt64Pointer(missingTo)
	if !validSolveRewardCursor(cursor, transition) {
		return solveRewardCursor{}, permanentSolveReward(ErrSolveRewardConflict)
	}
	return cursor, nil
}

func validSolveRewardCursor(
	cursor solveRewardCursor,
	transition cultivationcontract.SolveRewardChange,
) bool {
	if cursor.ID == uuid.Nil || cursor.SolveID != transition.SolveID ||
		cursor.UserID != transition.UserID || cursor.ProblemID != transition.ProblemID ||
		cursor.LastAppliedVersion < 0 ||
		(cursor.CurrentStatus != "solved" && cursor.CurrentStatus != "unsolved") {
		return false
	}
	if (cursor.CurrentStatus == "solved") != (cursor.ActiveLedgerEntryID != nil) {
		return false
	}
	if cursor.LastAppliedVersion == 0 {
		if cursor.LastEventID != nil || len(cursor.LastEventHash) != 0 {
			return false
		}
	} else if cursor.LastEventID == nil || len(cursor.LastEventHash) != sha256Size {
		return false
	}
	if cursor.ReconciliationState == "ready" {
		return cursor.MissingFromVersion == nil && cursor.MissingToVersion == nil
	}
	return cursor.ReconciliationState == "blocked_gap" &&
		cursor.MissingFromVersion != nil && cursor.MissingToVersion != nil &&
		*cursor.MissingFromVersion == cursor.LastAppliedVersion+1 &&
		*cursor.MissingToVersion >= *cursor.MissingFromVersion
}

func markSolveRewardGap(
	ctx context.Context,
	tx *stdsql.Tx,
	cursor solveRewardCursor,
	missingTo int64,
	now time.Time,
) error {
	if missingTo < cursor.LastAppliedVersion+1 {
		return permanentSolveReward(ErrSolveRewardConflict)
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE solve_reward_cursors
		SET reconciliation_state = 'blocked_gap',
			missing_from_version = last_applied_version + 1,
			missing_to_version = GREATEST(COALESCE(missing_to_version, $3), $3),
			updated_at = $4
		WHERE id = $1 AND last_applied_version = $2`,
		cursor.ID, cursor.LastAppliedVersion, missingTo, now,
	)
	if err != nil {
		return mapSolveRewardWriteError("mark cursor gap", err)
	}
	return requireOneSolveRewardRow(result)
}

func readDuplicateSolveRewardResult(
	ctx context.Context,
	tx *stdsql.Tx,
	cursor solveRewardCursor,
	transition cultivationcontract.SolveRewardChange,
) (ports.SolveRewardResult, error) {
	var (
		ledgerID        uuid.NullUUID
		kind            stdsql.NullString
		sourceAggregate uuid.NullUUID
		sourceUser      uuid.NullUUID
		sourceVersion   stdsql.NullInt64
		sourceEvent     uuid.NullUUID
	)
	err := tx.QueryRowContext(ctx, `
		SELECT id, kind, source_aggregate_id, user_id,
			source_aggregate_version, source_event_id
		FROM progression_ledger_entries
		WHERE source_event_id = $1`, transition.EventID,
	).Scan(&ledgerID, &kind, &sourceAggregate, &sourceUser, &sourceVersion, &sourceEvent)
	if errors.Is(err, stdsql.ErrNoRows) {
		if transition.Kind != cultivationcontract.SolveRewardPointerMove {
			return ports.SolveRewardResult{}, permanentSolveReward(ErrSolveRewardConflict)
		}
	} else if err != nil {
		return ports.SolveRewardResult{}, fmt.Errorf("read duplicate solve reward ledger entry: %w", err)
	} else if transition.Kind == cultivationcontract.SolveRewardPointerMove ||
		!kind.Valid || kind.String != string(transition.Kind) ||
		!sourceAggregate.Valid || sourceAggregate.UUID != transition.SolveID ||
		!sourceUser.Valid || sourceUser.UUID != transition.UserID ||
		!sourceVersion.Valid || sourceVersion.Int64 != transition.To.Version ||
		!sourceEvent.Valid || sourceEvent.UUID != transition.EventID {
		return ports.SolveRewardResult{}, permanentSolveReward(ErrSolveRewardConflict)
	}
	if transition.To.Version > cursor.LastAppliedVersion {
		return ports.SolveRewardResult{}, permanentSolveReward(ErrSolveRewardConflict)
	}
	return ports.SolveRewardResult{
		Outcome:       ports.SolveRewardDuplicate,
		LedgerEntryID: nullUUIDPointer(ledgerID),
	}, nil
}

func advanceSolveRewardCursor(
	ctx context.Context,
	tx *stdsql.Tx,
	cursor solveRewardCursor,
	transition cultivationcontract.SolveRewardChange,
	application solveRewardApplication,
	now time.Time,
) error {
	activeLedger := cursor.ActiveLedgerEntryID
	switch transition.Kind {
	case cultivationcontract.SolveRewardGrant:
		activeLedger = application.LedgerEntryID
	case cultivationcontract.SolveRewardReversal:
		activeLedger = nil
	case cultivationcontract.SolveRewardPointerMove:
	default:
		return permanentSolveReward(ErrSolveRewardInvariant)
	}
	state := "ready"
	var missingFrom, missingTo *int64
	if cursor.ReconciliationState == "blocked_gap" && cursor.MissingToVersion != nil &&
		transition.To.Version < *cursor.MissingToVersion {
		state = "blocked_gap"
		from := transition.To.Version + 1
		to := *cursor.MissingToVersion
		missingFrom, missingTo = &from, &to
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE solve_reward_cursors
		SET last_applied_version = $3, current_status = $4,
			active_ledger_entry_id = $5, last_event_id = $6,
			last_event_hash = $7, reconciliation_state = $8,
			missing_from_version = $9, missing_to_version = $10,
			updated_at = $11
		WHERE id = $1 AND last_applied_version = $2`,
		cursor.ID, cursor.LastAppliedVersion, transition.To.Version,
		transition.To.Status, activeLedger, transition.EventID,
		transition.Digest[:], state, missingFrom, missingTo, now,
	)
	if err != nil {
		return mapSolveRewardWriteError("advance cursor", err)
	}
	return requireOneSolveRewardRow(result)
}

func sameSolveRewardChange(
	left cultivationcontract.SolveRewardChange,
	right cultivationcontract.SolveRewardChange,
) bool {
	return left.EventID == right.EventID &&
		left.SolveID == right.SolveID && left.UserID == right.UserID &&
		left.ProblemID == right.ProblemID && left.To.Version == right.To.Version &&
		equalDigest(left.Digest[:], right.Digest[:])
}

func equalDigest(left, right []byte) bool {
	return len(left) == sha256Size && len(right) == sha256Size &&
		subtle.ConstantTimeCompare(left, right) == 1
}

func permanentSolveReward(cause error) error { return ports.PermanentSolveReward(cause) }

type solveRewardSQLStateError interface {
	error
	SQLState() string
}

func mapSolveRewardWriteError(operation string, err error) error {
	if err == nil {
		return nil
	}
	wrapped := fmt.Errorf("solve reward %s: %w", operation, err)
	var state solveRewardSQLStateError
	if errors.As(err, &state) {
		code := state.SQLState()
		if len(code) >= 2 && code[:2] == "23" {
			return permanentSolveReward(errors.Join(ErrSolveRewardInvariant, wrapped))
		}
	}
	return wrapped
}

func requireOneSolveRewardRow(result stdsql.Result) error {
	if result == nil {
		return permanentSolveReward(ErrSolveRewardInvariant)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read solve reward affected rows: %w", err)
	}
	if affected != 1 {
		return permanentSolveReward(ErrSolveRewardInvariant)
	}
	return nil
}

func nullUUIDPointer(value uuid.NullUUID) *uuid.UUID {
	if !value.Valid || value.UUID == uuid.Nil {
		return nil
	}
	result := value.UUID
	return &result
}

func nullInt64Pointer(value stdsql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	result := value.Int64
	return &result
}
