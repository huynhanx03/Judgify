package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"entgo.io/ent/dialect/sql"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/authchallenge"
	"github.com/huynhanx03/judgify/internal/ent/generate/commandreceipt"
	"github.com/huynhanx03/judgify/internal/ent/generate/outboxevent"
	"github.com/huynhanx03/judgify/internal/ent/generate/userrecoverycontact"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	receiptCleanupRepoName = "receipt cleanup"
	cleanupWorkKinds       = ports.MinimumReceiptCleanupBatchSize
	erasedRecoveryKeyID    = "erased"
	expiredDeliveryClass   = "expired"
)

type cleanupLimits struct {
	pendingContacts        int
	revokedContactSecrets  int
	terminalContacts       int
	authChallengeExpiry    int
	terminalAuthChallenges int
	expiredEmailEvents     int
	terminalEmailEvents    int
	sessionIssuance        int
	refreshRotation        int
	commandReceipts        int
	sessionCommandReceipts int
}

// ReceiptCleanupRepository performs one short, transaction-scoped cleanup
// batch. FOR UPDATE SKIP LOCKED is the lease: locks disappear on commit or
// rollback, so there is no durable lease state to strand after a crash.
type ReceiptCleanupRepository struct {
	client *dbent.EntClient
}

func NewReceiptCleanupRepository(client *dbent.EntClient) ports.ReceiptCleanupRepository {
	return &ReceiptCleanupRepository{client: client}
}

func (repository *ReceiptCleanupRepository) EraseExpired(
	ctx context.Context,
	request ports.ReceiptCleanupRequest,
) (ports.ReceiptCleanupResult, error) {
	if repository == nil || repository.client == nil || ctx == nil || request.Now.IsZero() ||
		request.TerminalBefore.IsZero() || !request.TerminalBefore.Before(request.Now) ||
		request.BatchSize < ports.MinimumReceiptCleanupBatchSize ||
		request.BatchSize > ports.MaximumReceiptCleanupBatchSize {
		return ports.ReceiptCleanupResult{}, fmt.Errorf("%s: invalid cleanup request", receiptCleanupRepoName)
	}
	if err := ctx.Err(); err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	// Row locks only protect the subsequent erasure while the query and update
	// share one physical transaction. Refuse an ordinary context rather than
	// silently degrading to a racy two-statement operation.
	if _, err := platformtx.Client(ctx, nil); err != nil {
		return ports.ReceiptCleanupResult{}, errors.Join(
			platformtx.ErrTransactionRequired,
			fmt.Errorf("%s: transaction required", receiptCleanupRepoName),
		)
	}

	client := repository.client.DB(ctx)
	now := request.Now.UTC()
	terminalBefore := request.TerminalBefore.UTC()
	limits := cleanupBatchShares(request.BatchSize)

	// Acquire recovery locks in aggregate order (contacts -> challenges ->
	// outbox events). Domain commands use the same direction, so a janitor can
	// never hold a child while waiting on a parent locked by a request.
	pendingContactIDs, err := client.UserRecoveryContact.Query().
		Where(
			userrecoverycontact.StatusEQ(userrecoverycontact.StatusPending),
			userrecoverycontact.CreatedAtLTE(now),
			userrecoverycontact.Not(userrecoverycontact.HasAuthChallengesWith(
				authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
				authchallenge.StatusEQ(authchallenge.StatusPending),
				authchallenge.ExpiresAtGT(now),
			)),
		).
		Order(userrecoverycontact.ByUpdatedAt(), userrecoverycontact.ByID()).
		Limit(limits.pendingContacts).
		Select(userrecoverycontact.FieldID).
		Modify(forUpdateSkipLocked).
		IDs(ctx)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	revokedSecretContactIDs, err := client.UserRecoveryContact.Query().
		Where(
			userrecoverycontact.StatusEQ(userrecoverycontact.StatusRevoked),
			userrecoverycontact.Or(
				userrecoverycontact.AddressCiphertextNEQ(recoveryErasureSentinel()),
				userrecoverycontact.LookupHashNEQ(recoveryErasureSentinel()),
				userrecoverycontact.FingerprintHashNEQ(recoveryErasureSentinel()),
			),
		).
		Order(userrecoverycontact.ByUpdatedAt(), userrecoverycontact.ByID()).
		Limit(limits.revokedContactSecrets).
		Select(userrecoverycontact.FieldID).
		Modify(forUpdateSkipLocked).
		IDs(ctx)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	terminalContactIDs, err := client.UserRecoveryContact.Query().
		Where(
			userrecoverycontact.StatusEQ(userrecoverycontact.StatusRevoked),
			userrecoverycontact.UpdatedAtLTE(terminalBefore),
			userrecoverycontact.AddressCiphertextEQ(recoveryErasureSentinel()),
			userrecoverycontact.Not(userrecoverycontact.HasAuthChallenges()),
		).
		Order(userrecoverycontact.ByUpdatedAt(), userrecoverycontact.ByID()).
		Limit(limits.terminalContacts).
		Select(userrecoverycontact.FieldID).
		Modify(forUpdateSkipLocked).
		IDs(ctx)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}

	authChallengeExpiryIDs, err := client.AuthChallenge.Query().
		Where(
			authchallenge.StatusEQ(authchallenge.StatusPending),
			authchallenge.ExpiresAtLTE(now),
		).
		Order(authchallenge.ByExpiresAt(), authchallenge.ByID()).
		Limit(limits.authChallengeExpiry).
		Select(authchallenge.FieldID).
		Modify(forUpdateSkipLocked).
		IDs(ctx)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	terminalChallengeIDs, err := terminalAuthChallengeIDs(
		ctx, client, terminalBefore, limits.terminalAuthChallenges,
	)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}

	expiredEmailEventIDs, err := expiredSecurityEmailEventIDs(ctx, client, now, limits.expiredEmailEvents)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	terminalEmailEventIDs, err := terminalSecurityEmailEventIDs(ctx, client, terminalBefore, limits.terminalEmailEvents)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}

	issuanceIDs, err := client.CommandReceipt.Query().
		Where(
			commandreceipt.ReceiptTypeEQ(commandReceiptSessionIssuance),
			commandreceipt.ExpiresAtLTE(now),
			commandreceipt.ErasedAtIsNil(),
		).
		Order(
			commandreceipt.ByExpiresAt(),
			commandreceipt.ByID(),
		).
		Limit(limits.sessionIssuance).
		Select(commandreceipt.FieldID).
		Modify(forUpdateSkipLocked).
		IDs(ctx)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}

	refreshIDs, err := client.CommandReceipt.Query().
		Where(
			commandreceipt.ReceiptTypeEQ(commandReceiptRefresh),
			commandreceipt.ExpiresAtLTE(now),
			commandreceipt.ErasedAtIsNil(),
		).
		Order(
			commandreceipt.ByExpiresAt(),
			commandreceipt.ByID(),
		).
		Limit(limits.refreshRotation).
		Select(commandreceipt.FieldID).
		Modify(forUpdateSkipLocked).
		IDs(ctx)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}

	commandReceiptIDs, err := client.CommandReceipt.Query().
		Where(
			commandreceipt.ReceiptTypeEQ(commandReceiptRecoveryContact),
			commandreceipt.ExpiresAtLTE(now),
		).
		Order(commandreceipt.ByExpiresAt(), commandreceipt.ByID()).
		Limit(limits.commandReceipts).
		Select(commandreceipt.FieldID).
		Modify(forUpdateSkipLocked).
		IDs(ctx)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	sessionCommandReceiptIDs, err := client.CommandReceipt.Query().
		Where(
			commandreceipt.ReceiptTypeEQ(commandReceiptSessionCommand),
			commandreceipt.ExpiresAtLTE(now),
		).
		Order(commandreceipt.ByExpiresAt(), commandreceipt.ByID()).
		Limit(limits.sessionCommandReceipts).
		Select(commandreceipt.FieldID).
		Modify(forUpdateSkipLocked).
		IDs(ctx)
	if err != nil {
		return ports.ReceiptCleanupResult{}, commonent.MapEntError(err, receiptCleanupRepoName)
	}

	pendingRevoked, err := revokeStaleRecoveryContacts(ctx, client, pendingContactIDs, now)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	revokedErased, err := eraseRevokedRecoveryContacts(ctx, client, revokedSecretContactIDs)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	authChallengesExpired, err := expireAuthChallenges(ctx, client, authChallengeExpiryIDs, now)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	emailEventsCancelled, err := cancelExpiredSecurityEmailEvents(ctx, client, expiredEmailEventIDs, now)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	terminalEmailEventsDeleted, err := deleteTerminalSecurityEmailEvents(
		ctx, client, terminalEmailEventIDs, terminalBefore,
	)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	terminalAuthChallengesDeleted, err := deleteTerminalAuthChallenges(
		ctx, client, terminalChallengeIDs, terminalBefore,
	)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	terminalContactsDeleted, err := deleteTerminalRecoveryContacts(
		ctx, client, terminalContactIDs, terminalBefore,
	)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	commandReceiptsDeleted, err := deleteExpiredRecoveryCommandReceipts(
		ctx, client, commandReceiptIDs, now,
	)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	sessionCommandReceiptsDeleted, err := deleteExpiredSessionCommandReceipts(
		ctx, client, sessionCommandReceiptIDs, now,
	)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}

	erasedAt := now
	issuanceErased, err := eraseSessionIssuanceReceipts(ctx, client, issuanceIDs, erasedAt)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	refreshErased, err := eraseRefreshRotationReceipts(ctx, client, refreshIDs, erasedAt)
	if err != nil {
		return ports.ReceiptCleanupResult{}, err
	}
	return ports.ReceiptCleanupResult{
		SessionIssuanceErased:              issuanceErased,
		RefreshRotationErased:              refreshErased,
		RecoveryCommandReceiptsDeleted:     commandReceiptsDeleted,
		SessionCommandReceiptsDeleted:      sessionCommandReceiptsDeleted,
		AuthChallengesExpired:              authChallengesExpired,
		SecurityEmailEventsCancelled:       emailEventsCancelled,
		PendingRecoveryContactsRevoked:     pendingRevoked,
		RevokedRecoveryContactsErased:      revokedErased,
		TerminalSecurityEmailEventsDeleted: terminalEmailEventsDeleted,
		TerminalAuthChallengesDeleted:      terminalAuthChallengesDeleted,
		TerminalRecoveryContactsDeleted:    terminalContactsDeleted,
		MayHaveMore: len(pendingContactIDs) == limits.pendingContacts ||
			len(revokedSecretContactIDs) == limits.revokedContactSecrets ||
			len(terminalContactIDs) == limits.terminalContacts ||
			len(authChallengeExpiryIDs) == limits.authChallengeExpiry ||
			len(terminalChallengeIDs) == limits.terminalAuthChallenges ||
			len(expiredEmailEventIDs) == limits.expiredEmailEvents ||
			len(terminalEmailEventIDs) == limits.terminalEmailEvents ||
			len(issuanceIDs) == limits.sessionIssuance ||
			len(refreshIDs) == limits.refreshRotation ||
			len(commandReceiptIDs) == limits.commandReceipts ||
			len(sessionCommandReceiptIDs) == limits.sessionCommandReceipts,
	}, nil
}

func forUpdateSkipLocked(selector *sql.Selector) {
	selector.ForUpdate(sql.WithLockAction(sql.SkipLocked))
}

func terminalAuthChallengeIDs(
	ctx context.Context,
	client *generate.Client,
	terminalBefore time.Time,
	limit int,
) ([]uuid.UUID, error) {
	return selectOutboxLinkedIDs(ctx, client, `
		SELECT challenge.id FROM auth_challenges AS challenge
		WHERE challenge.status IN ('consumed', 'superseded', 'expired', 'exhausted')
			AND challenge.updated_at <= $1
			AND NOT EXISTS (
				SELECT 1 FROM outbox_events AS event
				WHERE event.aggregate_type = 'auth_challenge' AND event.aggregate_id = challenge.id
					AND event.event_type IN (
						'identity.security_email.password_reset.v1',
						'identity.security_email.recovery_contact_verification.v1'
					)
					AND event.state IN ('pending', 'leased')
			)
		ORDER BY challenge.updated_at, challenge.id LIMIT $2 FOR UPDATE SKIP LOCKED`,
		terminalBefore.UTC(), limit)
}

func expiredSecurityEmailEventIDs(
	ctx context.Context,
	client *generate.Client,
	now time.Time,
	limit int,
) ([]uuid.UUID, error) {
	return selectOutboxLinkedIDs(ctx, client, `
		SELECT id FROM outbox_events
		WHERE event_type IN (
			'identity.security_email.password_reset.v1',
			'identity.security_email.recovery_contact_verification.v1'
		) AND state IN ('pending', 'leased') AND payload_expires_at <= $1
		ORDER BY payload_expires_at, id LIMIT $2 FOR UPDATE SKIP LOCKED`, now.UTC(), limit)
}

func terminalSecurityEmailEventIDs(
	ctx context.Context,
	client *generate.Client,
	terminalBefore time.Time,
	limit int,
) ([]uuid.UUID, error) {
	return selectOutboxLinkedIDs(ctx, client, `
		SELECT id FROM outbox_events
		WHERE event_type IN (
			'identity.security_email.password_reset.v1',
			'identity.security_email.recovery_contact_verification.v1'
		) AND state IN ('published', 'dead', 'cancelled') AND payload IS NULL
			AND payload_erased_at IS NOT NULL AND created_at <= $1
		ORDER BY created_at, id LIMIT $2 FOR UPDATE SKIP LOCKED`, terminalBefore.UTC(), limit)
}

func selectOutboxLinkedIDs(
	ctx context.Context,
	client *generate.Client,
	query string,
	args ...any,
) ([]uuid.UUID, error) {
	rows, err := client.OutboxEvent.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	defer func() { _ = rows.Close() }()
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("%s: scan event identifier: %w", receiptCleanupRepoName, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return ids, nil
}

func cleanupBatchShares(batchSize int) cleanupLimits {
	base := batchSize / cleanupWorkKinds
	limits := cleanupLimits{
		pendingContacts: base, revokedContactSecrets: base, terminalContacts: base,
		authChallengeExpiry: base, terminalAuthChallenges: base,
		expiredEmailEvents: base, terminalEmailEvents: base,
		sessionIssuance: base, refreshRotation: base,
		commandReceipts: base, sessionCommandReceipts: base,
	}
	shares := []*int{
		&limits.pendingContacts, &limits.revokedContactSecrets, &limits.terminalContacts,
		&limits.authChallengeExpiry, &limits.terminalAuthChallenges,
		&limits.expiredEmailEvents, &limits.terminalEmailEvents,
		&limits.sessionIssuance, &limits.refreshRotation,
		&limits.commandReceipts, &limits.sessionCommandReceipts,
	}
	for index := 0; index < batchSize%cleanupWorkKinds; index++ {
		(*shares[index])++
	}
	return limits
}

func recoveryErasureSentinel() []byte { return []byte{0} }

func revokeStaleRecoveryContacts(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	now time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	updated, err := client.UserRecoveryContact.Update().
		Where(
			userrecoverycontact.IDIn(ids...),
			userrecoverycontact.StatusEQ(userrecoverycontact.StatusPending),
			userrecoverycontact.Not(userrecoverycontact.HasAuthChallengesWith(
				authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
				authchallenge.StatusEQ(authchallenge.StatusPending),
				authchallenge.ExpiresAtGT(now),
			)),
		).
		SetUpdatedAt(now).
		SetStatus(userrecoverycontact.StatusRevoked).
		SetRevokedAt(now).
		SetAddressCiphertext(recoveryErasureSentinel()).
		SetKeyID(erasedRecoveryKeyID).
		Modify(eraseRecoveryContactBlindIndexes).
		Save(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return requireCleanupFence("pending recovery contact revocation", updated, len(ids))
}

func eraseRevokedRecoveryContacts(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	updated, err := client.UserRecoveryContact.Update().
		Where(
			userrecoverycontact.IDIn(ids...),
			userrecoverycontact.StatusEQ(userrecoverycontact.StatusRevoked),
			userrecoverycontact.Or(
				userrecoverycontact.AddressCiphertextNEQ(recoveryErasureSentinel()),
				userrecoverycontact.LookupHashNEQ(recoveryErasureSentinel()),
				userrecoverycontact.FingerprintHashNEQ(recoveryErasureSentinel()),
			),
		).
		SetAddressCiphertext(recoveryErasureSentinel()).
		SetKeyID(erasedRecoveryKeyID).
		Modify(eraseRecoveryContactBlindIndexes).
		Save(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return requireCleanupFence("revoked recovery contact erasure", updated, len(ids))
}

func eraseRecoveryContactBlindIndexes(update *sql.UpdateBuilder) {
	update.Set(userrecoverycontact.FieldLookupHash, recoveryErasureSentinel())
	update.Set(userrecoverycontact.FieldFingerprintHash, recoveryErasureSentinel())
}

func expireAuthChallenges(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	now time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	updated, err := client.AuthChallenge.Update().Where(
		authchallenge.IDIn(ids...),
		authchallenge.StatusEQ(authchallenge.StatusPending),
		authchallenge.ExpiresAtLTE(now),
	).SetStatus(authchallenge.StatusExpired).SetExpiredAt(now).SetUpdatedAt(now).Save(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return requireCleanupFence("auth challenge expiry", updated, len(ids))
}

func cancelExpiredSecurityEmailEvents(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	now time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	update := client.OutboxEvent.Update().Where(
		outboxevent.IDIn(ids...),
		outboxevent.StateIn(outboxevent.StatePending, outboxevent.StateLeased),
		outboxevent.PayloadExpiresAtLTE(now.UTC()),
	).SetState(outboxevent.StateCancelled).SetCancelledAt(now.UTC()).
		SetLastErrorCode(expiredDeliveryClass).
		ClearLeaseOwner().ClearLeaseToken().ClearLeasedUntil().
		Modify(func(update *sql.UpdateBuilder) {
			update.Set(outboxevent.FieldPayloadErasedAt, now.UTC())
		})
	update.Mutation().ClearPayload()
	updated, err := update.Save(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return requireCleanupFence("security email event expiry", updated, len(ids))
}

func deleteTerminalSecurityEmailEvents(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	terminalBefore time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	deleted, err := client.OutboxEvent.Delete().Where(
		outboxevent.IDIn(ids...),
		outboxevent.EventTypeIn(
			"identity.security_email.password_reset.v1",
			"identity.security_email.recovery_contact_verification.v1",
		),
		outboxevent.StateIn(outboxevent.StatePublished, outboxevent.StateDead, outboxevent.StateCancelled),
		outboxevent.PayloadIsNil(),
		outboxevent.PayloadErasedAtNotNil(),
		outboxevent.CreatedAtLTE(terminalBefore.UTC()),
	).Exec(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return requireCleanupFence("terminal security email deletion", deleted, len(ids))
}

func deleteTerminalAuthChallenges(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	terminalBefore time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	deleted, err := client.AuthChallenge.Delete().
		Where(
			authchallenge.IDIn(ids...),
			authchallenge.StatusIn(
				authchallenge.StatusConsumed,
				authchallenge.StatusSuperseded,
				authchallenge.StatusExpired,
				authchallenge.StatusExhausted,
			),
			authchallenge.UpdatedAtLTE(terminalBefore),
		).
		Exec(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return requireCleanupFence("terminal auth challenge deletion", deleted, len(ids))
}

func deleteTerminalRecoveryContacts(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	terminalBefore time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	deleted, err := client.UserRecoveryContact.Delete().
		Where(
			userrecoverycontact.IDIn(ids...),
			userrecoverycontact.StatusEQ(userrecoverycontact.StatusRevoked),
			userrecoverycontact.UpdatedAtLTE(terminalBefore),
			userrecoverycontact.AddressCiphertextEQ(recoveryErasureSentinel()),
			userrecoverycontact.Not(userrecoverycontact.HasAuthChallenges()),
		).
		Exec(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return requireCleanupFence("terminal recovery contact deletion", deleted, len(ids))
}

func deleteExpiredRecoveryCommandReceipts(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	now time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	deleted, err := client.CommandReceipt.Delete().
		Where(
			commandreceipt.IDIn(ids...),
			commandreceipt.ReceiptTypeEQ(commandReceiptRecoveryContact),
			commandreceipt.ExpiresAtLTE(now),
		).
		Exec(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return requireCleanupFence("recovery command receipt deletion", deleted, len(ids))
}

func deleteExpiredSessionCommandReceipts(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	now time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	deleted, err := client.CommandReceipt.Delete().
		Where(
			commandreceipt.IDIn(ids...),
			commandreceipt.ReceiptTypeEQ(commandReceiptSessionCommand),
			commandreceipt.ExpiresAtLTE(now),
		).
		Exec(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	return requireCleanupFence("session command receipt deletion", deleted, len(ids))
}

func requireCleanupFence(operation string, affected, expected int) (int, error) {
	if affected != expected {
		return 0, fmt.Errorf("%s: %s fence changed", receiptCleanupRepoName, operation)
	}
	return affected, nil
}

func eraseSessionIssuanceReceipts(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	erasedAt time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	updated, err := client.CommandReceipt.Update().
		Where(
			commandreceipt.IDIn(ids...),
			commandreceipt.ReceiptTypeEQ(commandReceiptSessionIssuance),
			commandreceipt.ExpiresAtLTE(erasedAt),
			commandreceipt.ErasedAtIsNil(),
		).
		SetErasedAt(erasedAt).
		Modify(func(update *sql.UpdateBuilder) {
			// The schema keeps recovery_ciphertext immutable to ordinary domain
			// mutations. This privacy-specific adapter is the sole deliberate
			// exception and overwrites it with a non-secret NotEmpty sentinel.
			update.Set(commandreceipt.FieldResponseCiphertext, []byte{0})
		}).
		Save(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	if updated != len(ids) {
		return 0, fmt.Errorf("%s: session issuance cleanup fence changed", receiptCleanupRepoName)
	}
	return updated, nil
}

func eraseRefreshRotationReceipts(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
	erasedAt time.Time,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	updated, err := client.CommandReceipt.Update().
		Where(
			commandreceipt.IDIn(ids...),
			commandreceipt.ReceiptTypeEQ(commandReceiptRefresh),
			commandreceipt.ExpiresAtLTE(erasedAt),
			commandreceipt.ErasedAtIsNil(),
		).
		SetErasedAt(erasedAt).
		Modify(func(update *sql.UpdateBuilder) {
			update.Set(commandreceipt.FieldResponseCiphertext, []byte{0})
		}).
		Save(ctx)
	if err != nil {
		return 0, commonent.MapEntError(err, receiptCleanupRepoName)
	}
	if updated != len(ids) {
		return 0, fmt.Errorf("%s: refresh rotation cleanup fence changed", receiptCleanupRepoName)
	}
	return updated, nil
}

var _ ports.ReceiptCleanupRepository = (*ReceiptCleanupRepository)(nil)
