package db

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/authchallenge"
	"github.com/huynhanx03/judgify/internal/ent/generate/user"
	"github.com/huynhanx03/judgify/internal/ent/generate/userrecoverycontact"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/platform/correlation"
	"github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	securityEmailRepositoryName = "security email"
	maximumSecurityEmailBatch   = 100
	maximumSecurityEmailLease   = 10 * time.Minute
	maximumSecurityEmailPayload = 64 << 10
	passwordResetEventType      = "identity.security_email.password_reset.v1"
	recoveryContactEventType    = "identity.security_email.recovery_contact_verification.v1"
)

type SecurityEmailRepository struct{ client *dbent.EntClient }

func NewSecurityEmailRepository(client *dbent.EntClient) *SecurityEmailRepository {
	return &SecurityEmailRepository{client: client}
}

func (repository *SecurityEmailRepository) Enqueue(ctx context.Context, intent ports.SecurityEmailDeliveryIntent) error {
	if repository == nil || repository.client == nil || ctx == nil || !validSecurityEmailIntent(intent) {
		return fmt.Errorf("%s: invalid enqueue request", securityEmailRepositoryName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return err
	}
	challengeID, eventType := intent.ChallengeID, securityEmailEventType(intent.Kind)
	ctx = correlation.EnsureContext(ctx)
	correlationID := correlation.FromContext(ctx)
	if challengeID == uuid.Nil || eventType == "" || !validSecurityEmailText(correlationID, 128) {
		return fmt.Errorf("%s: invalid event identity", securityEmailRepositoryName)
	}
	now := time.Now().UTC()
	query := "INSERT INTO outbox_events (" +
		"id, event_type, aggregate_type, aggregate_id, aggregate_version, correlation_id, " +
		"payload, payload_expires_at, occurred_at, created_at, state, attempt_count, next_attempt_at) " +
		"VALUES ($1, $2, 'auth_challenge', $3, 1, $4, $5::jsonb, $6, $7, $7, 'pending', 0, $8)"
	_, err := repository.client.DB(ctx).OutboxEvent.ExecContext(ctx, query,
		intent.ID, eventType, challengeID, correlationID,
		json.RawMessage(intent.Payload), intent.PayloadExpiresAt.UTC(), now, intent.AvailableAt.UTC())
	if err != nil {
		return commonent.MapEntError(err, securityEmailRepositoryName)
	}
	return nil
}

func (repository *SecurityEmailRepository) Claim(ctx context.Context, claim ports.SecurityEmailClaim) ([]ports.SecurityEmailLease, error) {
	if repository == nil || repository.client == nil || ctx == nil || !validSecurityEmailClaim(claim) {
		return nil, fmt.Errorf("%s: invalid claim request", securityEmailRepositoryName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return nil, err
	}
	client := repository.client.DB(ctx)
	now := claim.Now.UTC()
	query := "SELECT id, event_type, aggregate_id, payload, payload_expires_at, attempt_count " +
		"FROM outbox_events WHERE event_type IN ($1, $2) AND payload IS NOT NULL AND payload_expires_at > $3 " +
		"AND ((state = 'pending' AND next_attempt_at <= $3) OR (state = 'leased' AND leased_until <= $3)) " +
		"ORDER BY next_attempt_at, occurred_at, id LIMIT $4 FOR UPDATE SKIP LOCKED"
	rows, err := client.OutboxEvent.QueryContext(ctx, query,
		passwordResetEventType, recoveryContactEventType, now, claim.Limit)
	if err != nil {
		return nil, commonent.MapEntError(err, securityEmailRepositoryName)
	}
	defer func() { _ = rows.Close() }()
	leases := make([]ports.SecurityEmailLease, 0, claim.Limit)
	leasedUntil := now.Add(claim.LeaseDuration)
	for rows.Next() {
		var id, challengeID uuid.UUID
		var eventType string
		var payload []byte
		var expiresAt time.Time
		var attempt uint32
		if err := rows.Scan(&id, &eventType, &challengeID, &payload, &expiresAt, &attempt); err != nil {
			return nil, fmt.Errorf("%s: scan claimed event: %w", securityEmailRepositoryName, err)
		}
		kind, ok := securityEmailKind(eventType)
		if !ok || id == uuid.Nil || challengeID == uuid.Nil || !json.Valid(payload) || attempt == math.MaxUint32 {
			return nil, fmt.Errorf("%s: invalid claimed event", securityEmailRepositoryName)
		}
		leaseToken, err := uuid.NewV7()
		if err != nil {
			return nil, fmt.Errorf("%s: generate lease token: %w", securityEmailRepositoryName, err)
		}
		attempt++
		update := "UPDATE outbox_events SET state = 'leased', attempt_count = $2, " +
			"lease_owner = $3, lease_token = $4, leased_until = $5, last_attempt_at = $6 " +
			"WHERE id = $1 AND state IN ('pending', 'leased')"
		result, err := client.OutboxEvent.ExecContext(ctx, update,
			id, attempt, claim.Owner, leaseToken.String(), leasedUntil, now)
		if err != nil {
			return nil, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		updated, err := result.RowsAffected()
		if err != nil || updated != 1 {
			return nil, ports.ErrSecurityEmailLeaseLost
		}
		lease := ports.SecurityEmailLease{
			ID: id, Kind: kind, ProviderIdempotencyKey: securityEmailProviderKey(id),
			Payload: append([]byte(nil), payload...), PayloadExpiresAt: expiresAt.UTC(),
			Attempt: attempt, Owner: claim.Owner, LeaseToken: leaseToken, LeasedUntil: leasedUntil,
		}
		lease.ChallengeID = challengeID
		leases = append(leases, lease)
	}
	if err := rows.Err(); err != nil {
		return nil, commonent.MapEntError(err, securityEmailRepositoryName)
	}
	return leases, nil
}

func (repository *SecurityEmailRepository) PrepareForSend(ctx context.Context, command ports.SecurityEmailPrepareCommand) (bool, error) {
	if repository == nil || repository.client == nil || ctx == nil || !validSecurityEmailPrepareCommand(command) {
		return false, fmt.Errorf("%s: invalid prepare command", securityEmailRepositoryName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return false, err
	}
	client := repository.client.DB(ctx)
	valid, err := currentSecurityChallenge(ctx, client, command)
	if err != nil {
		return false, err
	}
	if !valid {
		return false, repository.cancelLease(ctx, client, command)
	}
	query := "SELECT id FROM outbox_events WHERE id = $1 AND aggregate_type = 'auth_challenge' " +
		"AND aggregate_id = $2 AND event_type = $3 AND state = 'leased' AND lease_owner = $4 " +
		"AND lease_token = $5 AND attempt_count = $6 AND leased_until > $7 " +
		"AND payload_expires_at > $7 AND payload IS NOT NULL FOR UPDATE"
	rows, err := client.OutboxEvent.QueryContext(ctx, query, command.ID, command.ChallengeID,
		securityEmailEventType(command.Kind), command.Owner, command.LeaseToken.String(),
		command.Attempt, command.Now.UTC())
	if err != nil {
		return false, commonent.MapEntError(err, securityEmailRepositoryName)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		return false, ports.ErrSecurityEmailLeaseLost
	}
	return true, rows.Err()
}

func currentSecurityChallenge(ctx context.Context, client *generate.Client, command ports.SecurityEmailPrepareCommand) (bool, error) {
	switch command.Kind {
	case ports.SecurityEmailKindPasswordReset:
		var userID, contactID uuid.UUID
		var contactVersion, securityVersion int64
		rows, err := client.AuthChallenge.QueryContext(ctx,
			"SELECT user_id, contact_id, contact_version, user_security_version FROM auth_challenges WHERE id = $1 AND purpose = 'password_reset'",
			command.ChallengeID)
		if err != nil {
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		if !rows.Next() {
			_ = rows.Close()
			return false, nil
		}
		if err := rows.Scan(&userID, &contactID, &contactVersion, &securityVersion); err != nil {
			_ = rows.Close()
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		_ = rows.Close()
		owner, err := client.User.Query().Where(user.ID(userID)).ForUpdate().Only(ctx)
		if err != nil {
			if generate.IsNotFound(err) {
				return false, nil
			}
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		contact, err := client.UserRecoveryContact.Query().Where(
			userrecoverycontact.ID(contactID), userrecoverycontact.UserID(userID),
		).ForUpdate().Only(ctx)
		if err != nil {
			if generate.IsNotFound(err) {
				return false, nil
			}
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		challenge, err := client.AuthChallenge.Query().Where(
			authchallenge.ID(command.ChallengeID),
			authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
		).ForUpdate().Only(ctx)
		if err != nil {
			if generate.IsNotFound(err) {
				return false, nil
			}
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		hasPassword, err := activePasswordCredentialExists(ctx, client, userID)
		if err != nil {
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		latest, err := client.AuthChallenge.Query().Where(
			authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
			authchallenge.UserID(userID), authchallenge.StatusEQ(authchallenge.StatusPending),
		).Order(authchallenge.ByCreatedAt(sql.OrderDesc()), authchallenge.ByID(sql.OrderDesc())).First(ctx)
		if err != nil && !generate.IsNotFound(err) {
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		return err == nil && latest.ID == challenge.ID && hasPassword &&
			owner.StatusID == entity.UserStatusActiveID && owner.DeletedAt == nil &&
			owner.SecurityVersion == securityVersion && challenge.Status == authchallenge.StatusPending &&
			challenge.ExpiresAt.After(command.Now.UTC()) &&
			authChallengeUUID(challenge.UserID) == userID && authChallengeUUID(challenge.ContactID) == contactID &&
			authChallengeInt64(challenge.ContactVersion) == contactVersion &&
			authChallengeInt64(challenge.UserSecurityVersion) == securityVersion &&
			contact.Status == userrecoverycontact.StatusVerified && contact.Version == contactVersion, nil
	case ports.SecurityEmailKindRecoveryContactVerification:
		var contactID uuid.UUID
		var contactVersion int64
		var contactAction string
		rows, err := client.AuthChallenge.QueryContext(ctx,
			"SELECT contact_id, contact_version, contact_action FROM auth_challenges WHERE id = $1 AND purpose = 'recovery_contact_verification'",
			command.ChallengeID)
		if err != nil {
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		if !rows.Next() {
			_ = rows.Close()
			return false, nil
		}
		if err := rows.Scan(&contactID, &contactVersion, &contactAction); err != nil {
			_ = rows.Close()
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		_ = rows.Close()
		contactSnapshot, err := client.UserRecoveryContact.Query().Where(
			userrecoverycontact.ID(contactID),
		).Select(userrecoverycontact.FieldID, userrecoverycontact.FieldUserID).Only(ctx)
		if err != nil {
			if generate.IsNotFound(err) {
				return false, nil
			}
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		owner, err := client.User.Query().Where(user.ID(contactSnapshot.UserID)).ForUpdate().Only(ctx)
		if err != nil {
			if generate.IsNotFound(err) {
				return false, nil
			}
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		contact, err := client.UserRecoveryContact.Query().Where(
			userrecoverycontact.ID(contactID),
			userrecoverycontact.UserID(owner.ID),
		).ForUpdate().Only(ctx)
		if err != nil {
			if generate.IsNotFound(err) {
				return false, nil
			}
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		challenge, err := client.AuthChallenge.Query().Where(
			authchallenge.ID(command.ChallengeID),
			authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		).ForUpdate().Only(ctx)
		if err != nil {
			if generate.IsNotFound(err) {
				return false, nil
			}
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		latest, err := client.AuthChallenge.Query().Where(
			authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
			authchallenge.ContactID(contactID), authchallenge.ContactVersion(contactVersion),
			authchallenge.StatusEQ(authchallenge.StatusPending),
		).Order(authchallenge.ByCreatedAt(sql.OrderDesc()), authchallenge.ByID(sql.OrderDesc())).First(ctx)
		if err != nil && !generate.IsNotFound(err) {
			return false, commonent.MapEntError(err, securityEmailRepositoryName)
		}
		return err == nil && latest.ID == challenge.ID && owner.StatusID == entity.UserStatusActiveID &&
			owner.DeletedAt == nil && contact.Status == userrecoverycontact.StatusPending &&
			contact.Version == contactVersion && string(contact.Purpose) == contactAction &&
			challenge.Status == authchallenge.StatusPending && challenge.ExpiresAt.After(command.Now.UTC()), nil
	default:
		return false, nil
	}
}

func (repository *SecurityEmailRepository) MarkSent(ctx context.Context, outcome ports.SecurityEmailLeaseOutcome) error {
	return repository.finish(ctx, outcome, "published", "", true)
}

func (repository *SecurityEmailRepository) MarkDead(ctx context.Context, outcome ports.SecurityEmailLeaseOutcome) error {
	return repository.finish(ctx, outcome, "dead", outcome.ErrorClass, true)
}

func (repository *SecurityEmailRepository) MarkRetry(ctx context.Context, outcome ports.SecurityEmailLeaseOutcome) error {
	if !outcome.NextAttemptAt.After(outcome.At) {
		return fmt.Errorf("%s: invalid retry time", securityEmailRepositoryName)
	}
	return repository.finish(ctx, outcome, "pending", outcome.ErrorClass, false)
}

func (repository *SecurityEmailRepository) finish(ctx context.Context, outcome ports.SecurityEmailLeaseOutcome, state, errorClass string, erasePayload bool) error {
	if repository == nil || repository.client == nil || ctx == nil ||
		!validSecurityEmailOutcome(outcome, state != "published") {
		return fmt.Errorf("%s: invalid delivery outcome", securityEmailRepositoryName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return err
	}
	payloadClause := "payload = payload"
	if erasePayload {
		payloadClause = "payload = NULL"
	}
	query := fmt.Sprintf(
		"UPDATE outbox_events SET state = $2, %s, "+
			"payload_erased_at = CASE WHEN $3 THEN $4 ELSE payload_erased_at END, "+
			"published_at = CASE WHEN $2 = 'published' THEN $4 ELSE NULL END, "+
			"dead_at = CASE WHEN $2 = 'dead' THEN $4 ELSE NULL END, "+
			"last_error_code = NULLIF($5, ''), "+
			"next_attempt_at = CASE WHEN $2 = 'pending' THEN $6 ELSE next_attempt_at END, "+
			"lease_owner = NULL, lease_token = NULL, leased_until = NULL "+
			"WHERE id = $1 AND state = 'leased' AND lease_owner = $7 AND lease_token = $8 "+
			"AND attempt_count = $9 AND leased_until > $4",
		payloadClause,
	)
	result, err := repository.client.DB(ctx).OutboxEvent.ExecContext(ctx, query,
		outcome.ID, state, erasePayload, outcome.At.UTC(), errorClass,
		outcome.NextAttemptAt.UTC(), outcome.Owner, outcome.LeaseToken.String(), outcome.Attempt)
	if err != nil {
		return commonent.MapEntError(err, securityEmailRepositoryName)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: read delivery outcome result: %w", securityEmailRepositoryName, err)
	}
	if count != 1 {
		return ports.ErrSecurityEmailLeaseLost
	}
	return nil
}

func (repository *SecurityEmailRepository) cancelLease(ctx context.Context, client *generate.Client, command ports.SecurityEmailPrepareCommand) error {
	query := "UPDATE outbox_events SET state = 'cancelled', cancelled_at = $5, " +
		"payload = NULL, payload_erased_at = $5, lease_owner = NULL, lease_token = NULL, leased_until = NULL " +
		"WHERE id = $1 AND state = 'leased' AND lease_owner = $2 AND lease_token = $3 AND attempt_count = $4"
	result, err := client.OutboxEvent.ExecContext(ctx, query,
		command.ID, command.Owner, command.LeaseToken.String(), command.Attempt, command.Now.UTC())
	if err != nil {
		return commonent.MapEntError(err, securityEmailRepositoryName)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: read lease cancellation result: %w", securityEmailRepositoryName, err)
	}
	if count != 1 {
		return ports.ErrSecurityEmailLeaseLost
	}
	return nil
}

func cancelSecurityEmailEvents(ctx context.Context, client *generate.Client, challengeIDs []uuid.UUID, eventType string, now time.Time) error {
	if len(challengeIDs) == 0 {
		return nil
	}
	if eventType != passwordResetEventType && eventType != recoveryContactEventType {
		return fmt.Errorf("%s: invalid email event type", securityEmailRepositoryName)
	}
	query := "UPDATE outbox_events SET state = 'cancelled', cancelled_at = $3, payload = NULL, " +
		"payload_erased_at = $3, lease_owner = NULL, lease_token = NULL, leased_until = NULL " +
		"WHERE aggregate_type = 'auth_challenge' AND aggregate_id = ANY($1::uuid[]) " +
		"AND event_type = $2 AND state IN ('pending', 'leased')"
	_, err := client.OutboxEvent.ExecContext(ctx, query, challengeIDs, eventType, now.UTC())
	if err != nil {
		return commonent.MapEntError(err, securityEmailRepositoryName)
	}
	return nil
}

func securityEmailEventType(kind ports.SecurityEmailKind) string {
	switch kind {
	case ports.SecurityEmailKindPasswordReset:
		return passwordResetEventType
	case ports.SecurityEmailKindRecoveryContactVerification:
		return recoveryContactEventType
	default:
		return ""
	}
}

func securityEmailKind(eventType string) (ports.SecurityEmailKind, bool) {
	switch eventType {
	case passwordResetEventType:
		return ports.SecurityEmailKindPasswordReset, true
	case recoveryContactEventType:
		return ports.SecurityEmailKindRecoveryContactVerification, true
	default:
		return "", false
	}
}

func securityEmailProviderKey(id uuid.UUID) string { return "judgify-security-email/" + id.String() }

func validSecurityEmailIntent(intent ports.SecurityEmailDeliveryIntent) bool {
	return intent.ID != uuid.Nil && intent.ChallengeID != uuid.Nil && securityEmailEventType(intent.Kind) != "" &&
		intent.ProviderIdempotencyKey == securityEmailProviderKey(intent.ID) &&
		json.Valid(intent.Payload) && len(intent.Payload) <= maximumSecurityEmailPayload &&
		!intent.PayloadExpiresAt.IsZero() && !intent.AvailableAt.IsZero() &&
		intent.PayloadExpiresAt.After(intent.AvailableAt)
}

func validSecurityEmailClaim(claim ports.SecurityEmailClaim) bool {
	return validSecurityEmailText(claim.Owner, 256) && !claim.Now.IsZero() &&
		claim.LeaseDuration > 0 && claim.LeaseDuration <= maximumSecurityEmailLease &&
		claim.Limit > 0 && claim.Limit <= maximumSecurityEmailBatch
}

func validSecurityEmailPrepareCommand(command ports.SecurityEmailPrepareCommand) bool {
	return command.ID != uuid.Nil && command.ChallengeID != uuid.Nil &&
		securityEmailEventType(command.Kind) != "" && validSecurityEmailText(command.Owner, 256) &&
		command.LeaseToken != uuid.Nil && command.Attempt > 0 && !command.Now.IsZero()
}

func validSecurityEmailOutcome(outcome ports.SecurityEmailLeaseOutcome, requireClass bool) bool {
	if outcome.ID == uuid.Nil || outcome.LeaseToken == uuid.Nil || outcome.Attempt == 0 ||
		!validSecurityEmailText(outcome.Owner, 256) || outcome.At.IsZero() {
		return false
	}
	if requireClass {
		return validSecurityEmailText(outcome.ErrorClass, 64)
	}
	return outcome.ErrorClass == ""
}

func validSecurityEmailText(value string, maximum int) bool {
	if value == "" || len(value) > maximum || strings.TrimSpace(value) != value {
		return false
	}
	for index := 0; index < len(value); index++ {
		if value[index] <= 0x20 || value[index] >= 0x7f {
			return false
		}
	}
	return true
}

func requireSecurityEmailTransaction(ctx context.Context) error {
	if _, err := transaction.Client(ctx, nil); err != nil {
		return err
	}
	return nil
}

var _ ports.SecurityEmailDeliveryRepository = (*SecurityEmailRepository)(nil)
