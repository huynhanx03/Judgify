package db

import (
	"context"
	"fmt"
	"math"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/authchallenge"
	"github.com/huynhanx03/judgify/internal/ent/generate/credential"
	"github.com/huynhanx03/judgify/internal/ent/generate/outboxevent"
	"github.com/huynhanx03/judgify/internal/ent/generate/predicate"
	"github.com/huynhanx03/judgify/internal/ent/generate/user"
	"github.com/huynhanx03/judgify/internal/ent/generate/userrecoverycontact"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	passwordResetRepoName             = "password reset"
	maximumPasswordResetSiblingTokens = 256
)

type PasswordResetRepository struct {
	client *dbent.EntClient
}

func NewPasswordResetRepository(client *dbent.EntClient) ports.PasswordResetRepository {
	return &PasswordResetRepository{client: client}
}

func (repository *PasswordResetRepository) EligibleContact(
	ctx context.Context,
	userID uuid.UUID,
	securityVersion uint64,
) (*entity.RecoveryContact, error) {
	if repository == nil || repository.client == nil || ctx == nil || userID == uuid.Nil ||
		securityVersion == 0 || securityVersion > math.MaxInt64 {
		return nil, fmt.Errorf("%s: invalid eligibility lookup", passwordResetRepoName)
	}
	client := repository.client.DB(ctx)
	eligible, err := client.User.Query().Where(
		user.ID(userID),
		user.StatusIDEQ(entity.UserStatusActiveID),
		user.SecurityVersion(int64(securityVersion)),
		user.DeletedAtIsNil(),
	).Exist(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, passwordResetRepoName)
	}
	if !eligible {
		return nil, ports.ErrPasswordResetRejected
	}
	hasPassword, err := activePasswordCredentialExists(ctx, client, userID)
	if err != nil {
		return nil, commonent.MapEntError(err, passwordResetRepoName)
	}
	if !hasPassword {
		return nil, ports.ErrPasswordResetRejected
	}
	contact, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.UserID(userID),
		userrecoverycontact.KindEQ(userrecoverycontact.KindEmail),
		userrecoverycontact.StatusEQ(userrecoverycontact.StatusVerified),
	).Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrPasswordResetRejected
		}
		return nil, commonent.MapEntError(err, passwordResetRepoName)
	}
	return recoveryContactEntity(contact), nil
}

func (repository *PasswordResetRepository) Issue(
	ctx context.Context,
	command ports.PasswordResetIssue,
) error {
	if repository == nil || repository.client == nil || ctx == nil ||
		command.ID == uuid.Nil || command.UserID == uuid.Nil || command.ContactID == uuid.Nil ||
		command.ContactVersion == 0 || command.ContactVersion > math.MaxInt64 ||
		command.UserSecurityVersion == 0 || command.UserSecurityVersion > math.MaxInt64 ||
		!validKeyedTokenHash(command.Token) || command.IssuedAt.IsZero() ||
		!command.ExpiresAt.After(command.IssuedAt) || command.ShortWindowStart.IsZero() ||
		command.DailyWindowStart.IsZero() || !command.DailyWindowStart.Before(command.ShortWindowStart) ||
		!command.ShortWindowStart.Before(command.IssuedAt) || command.MaximumPerShortWindow < 1 ||
		command.ResendCooldown < ports.MinimumSecurityEmailResendCooldown || command.ResendCooldown > time.Hour ||
		command.MaximumPerShortWindow > 100 || command.MaximumPerDay < command.MaximumPerShortWindow ||
		command.MaximumPerDay > 1000 {
		return fmt.Errorf("%s: invalid issue command", passwordResetRepoName)
	}
	if command.ProofFormat == "" {
		command.ProofFormat = entity.PasswordResetProofFormatLink
	}
	if command.ProofFormat != entity.PasswordResetProofFormatLink &&
		command.ProofFormat != entity.PasswordResetProofFormatEmailCode {
		return fmt.Errorf("%s: invalid proof format", passwordResetRepoName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return err
	}
	client := repository.client.DB(ctx)
	owner, err := client.User.Query().Where(user.ID(command.UserID)).ForUpdate().Only(ctx)
	if err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if owner.StatusID != entity.UserStatusActiveID || owner.DeletedAt != nil ||
		owner.SecurityVersion != int64(command.UserSecurityVersion) {
		return ports.ErrPasswordResetRejected
	}
	contact, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.ID(command.ContactID),
		userrecoverycontact.UserID(command.UserID),
		userrecoverycontact.KindEQ(userrecoverycontact.KindEmail),
		userrecoverycontact.StatusEQ(userrecoverycontact.StatusVerified),
		userrecoverycontact.Version(int64(command.ContactVersion)),
	).ForUpdate().Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return ports.ErrPasswordResetRejected
		}
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if contact.ID != command.ContactID {
		return ports.ErrPasswordResetRejected
	}
	hasPassword, err := activePasswordCredentialExists(ctx, client, command.UserID)
	if err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if !hasPassword {
		return ports.ErrPasswordResetRejected
	}

	issuedAt := command.IssuedAt.UTC()
	tokens, err := client.AuthChallenge.Query().Where(
		authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
		authchallenge.UserID(command.UserID),
		authchallenge.Or(
			authchallenge.CreatedAtGTE(command.DailyWindowStart.UTC()),
			authchallenge.StatusEQ(authchallenge.StatusPending),
		),
	).Select(
		authchallenge.FieldID,
		authchallenge.FieldStatus,
		authchallenge.FieldCreatedAt,
	).Order(
		authchallenge.ByCreatedAt(sql.OrderDesc()),
		authchallenge.ByID(sql.OrderDesc()),
	).Limit(command.MaximumPerDay + 9).Modify(func(selector *sql.Selector) {
		selector.ForUpdate()
	}).All(ctx)
	if err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if len(tokens) > 0 && issuedAt.Before(tokens[0].CreatedAt.UTC().Add(command.ResendCooldown)) {
		return ports.ErrPasswordResetRateLimited
	}
	shortCount, dailyCount := 0, 0
	issuedIDs := make([]uuid.UUID, 0, len(tokens))
	for _, token := range tokens {
		createdAt := token.CreatedAt.UTC()
		if !createdAt.Before(command.DailyWindowStart.UTC()) {
			dailyCount++
		}
		if !createdAt.Before(command.ShortWindowStart.UTC()) {
			shortCount++
		}
		if token.Status == authchallenge.StatusPending {
			issuedIDs = append(issuedIDs, token.ID)
		}
	}
	if shortCount >= command.MaximumPerShortWindow || dailyCount >= command.MaximumPerDay {
		return ports.ErrPasswordResetRateLimited
	}
	if err := supersedePasswordResetTokens(ctx, client, issuedIDs, issuedAt); err != nil {
		return err
	}
	if _, err := client.AuthChallenge.Create().
		SetID(command.ID).
		SetPurpose(authchallenge.PurposePasswordReset).
		SetUserID(command.UserID).
		SetContactID(command.ContactID).
		SetContactVersion(int64(command.ContactVersion)).
		SetUserSecurityVersion(int64(command.UserSecurityVersion)).
		SetProofFormat(authchallenge.ProofFormat(command.ProofFormat)).
		SetHashKeyID(command.Token.KeyID).
		SetTokenHash(append([]byte(nil), command.Token.Hash...)).
		SetStatus(authchallenge.StatusPending).
		SetExpiresAt(command.ExpiresAt.UTC()).
		SetCreatedAt(issuedAt).
		SetUpdatedAt(issuedAt).
		Save(ctx); err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	return nil
}

func supersedePasswordResetTokens(
	ctx context.Context,
	client *generate.Client,
	issuedIDs []uuid.UUID,
	now time.Time,
) error {
	if len(issuedIDs) == 0 {
		return nil
	}
	deliveryIDs, err := lockPasswordResetDeliveries(ctx, client, issuedIDs)
	if err != nil {
		return err
	}
	if _, err := client.AuthChallenge.Update().Where(
		authchallenge.IDIn(issuedIDs...),
		authchallenge.StatusEQ(authchallenge.StatusPending),
	).SetStatus(authchallenge.StatusSuperseded).
		SetSupersededAt(now.UTC()).
		Save(ctx); err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	return cancelPasswordResetDeliveries(ctx, client, deliveryIDs, now)
}

func lockPasswordResetDeliveries(
	ctx context.Context,
	client *generate.Client,
	tokenIDs []uuid.UUID,
) ([]uuid.UUID, error) {
	if len(tokenIDs) == 0 || len(tokenIDs) > maximumPasswordResetSiblingTokens+1 {
		return nil, fmt.Errorf("%s: invalid delivery token batch", passwordResetRepoName)
	}
	deliveryIDs, err := client.OutboxEvent.Query().Where(
		outboxevent.AggregateTypeEQ("auth_challenge"),
		outboxevent.AggregateIDIn(tokenIDs...),
		outboxevent.EventTypeEQ("identity.security_email.password_reset.v1"),
		outboxevent.StateIn(outboxevent.StatePending, outboxevent.StateLeased),
	).Order(outboxevent.ByID()).Limit(len(tokenIDs) + 1).
		Modify(func(selector *sql.Selector) { selector.ForUpdate() }).
		IDs(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, passwordResetRepoName)
	}
	if len(deliveryIDs) > len(tokenIDs) {
		return nil, fmt.Errorf("%s: invalid delivery cardinality", passwordResetRepoName)
	}
	return deliveryIDs, nil
}

func cancelPasswordResetDeliveries(
	ctx context.Context,
	client *generate.Client,
	deliveryIDs []uuid.UUID,
	now time.Time,
) error {
	if len(deliveryIDs) == 0 {
		return nil
	}
	update := client.OutboxEvent.Update().Where(
		outboxevent.IDIn(deliveryIDs...),
		outboxevent.StateIn(outboxevent.StatePending, outboxevent.StateLeased),
	).SetState(outboxevent.StateCancelled).SetCancelledAt(now.UTC()).
		ClearLeaseOwner().ClearLeaseToken().ClearLeasedUntil().
		Modify(func(update *sql.UpdateBuilder) {
			update.Set(outboxevent.FieldPayloadErasedAt, now.UTC())
		})
	update.Mutation().ClearPayload()
	updated, err := update.Save(ctx)
	if err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if updated != len(deliveryIDs) {
		return fmt.Errorf("%s: delivery cancellation race", passwordResetRepoName)
	}
	return nil
}

func (repository *PasswordResetRepository) LockIssued(
	ctx context.Context,
	candidates []entity.KeyedTokenHash,
	now time.Time,
) (*entity.PasswordResetIntent, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		!validKeyedTokenHashes(candidates) || now.IsZero() {
		return nil, fmt.Errorf("%s: invalid consume lookup", passwordResetRepoName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return nil, err
	}
	return lockPasswordResetIntent(
		ctx,
		repository.client.DB(ctx),
		authchallenge.And(
			authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
			passwordResetCandidatesPredicate(candidates),
			authchallenge.ProofFormatEQ(authchallenge.ProofFormatLink),
		),
		now,
	)
}

func (repository *PasswordResetRepository) LockIssuedByID(
	ctx context.Context,
	id uuid.UUID,
	proofFormat entity.PasswordResetProofFormat,
	now time.Time,
) (*entity.PasswordResetIntent, error) {
	if repository == nil || repository.client == nil || ctx == nil || id == uuid.Nil ||
		!validPasswordResetProofFormat(proofFormat) || now.IsZero() {
		return nil, fmt.Errorf("%s: invalid challenge lookup", passwordResetRepoName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return nil, err
	}
	return lockPasswordResetIntent(
		ctx,
		repository.client.DB(ctx),
		authchallenge.And(
			authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
			authchallenge.ID(id),
			authchallenge.ProofFormatEQ(authchallenge.ProofFormat(proofFormat)),
		),
		now,
	)
}

func (repository *PasswordResetRepository) RecordFailedAttempt(
	ctx context.Context,
	id uuid.UUID,
	proofFormat entity.PasswordResetProofFormat,
	at time.Time,
) (bool, error) {
	if repository == nil || repository.client == nil || ctx == nil || id == uuid.Nil ||
		!validPasswordResetProofFormat(proofFormat) || at.IsZero() {
		return false, fmt.Errorf("%s: invalid failed-proof update", passwordResetRepoName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return false, err
	}
	result, err := repository.client.DB(ctx).AuthChallenge.ExecContext(ctx, `
		UPDATE auth_challenges
		SET attempt_count = attempt_count + 1,
			status = CASE WHEN attempt_count + 1 >= 5 THEN 'exhausted' ELSE status END,
			exhausted_at = CASE WHEN attempt_count + 1 >= 5 THEN $3 ELSE exhausted_at END,
			last_attempt_at = $3,
			updated_at = clock_timestamp()
		WHERE id = $1 AND purpose = 'password_reset' AND proof_format = $2
			AND status = 'pending' AND expires_at > $3 AND attempt_count < 5`,
		id, string(proofFormat), at.UTC())
	if err != nil {
		return false, commonent.MapEntError(err, passwordResetRepoName)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("%s: read failed-proof update result: %w", passwordResetRepoName, err)
	}
	return count == 1, nil
}

func lockPasswordResetIntent(
	ctx context.Context,
	client *generate.Client,
	lookup predicate.AuthChallenge,
	now time.Time,
) (*entity.PasswordResetIntent, error) {
	snapshot, err := client.AuthChallenge.Query().Where(
		lookup,
		authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
		authchallenge.StatusEQ(authchallenge.StatusPending),
		authchallenge.ExpiresAtGT(now.UTC()),
	).
		Select(
			authchallenge.FieldID,
			authchallenge.FieldUserID,
			authchallenge.FieldContactID,
		).
		Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrPasswordResetRejected
		}
		return nil, commonent.MapEntError(err, passwordResetRepoName)
	}
	userID := authChallengeUUID(snapshot.UserID)
	contactID := authChallengeUUID(snapshot.ContactID)
	if userID == uuid.Nil || contactID == uuid.Nil {
		return nil, ports.ErrPasswordResetRejected
	}
	owner, err := client.User.Query().Where(user.ID(userID)).ForUpdate().Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrPasswordResetRejected
		}
		return nil, commonent.MapEntError(err, passwordResetRepoName)
	}
	contact, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.ID(contactID),
	).ForUpdate().Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrPasswordResetRejected
		}
		return nil, commonent.MapEntError(err, passwordResetRepoName)
	}
	record, err := client.AuthChallenge.Query().Where(
		authchallenge.ID(snapshot.ID),
		lookup,
		authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
		authchallenge.StatusEQ(authchallenge.StatusPending),
		authchallenge.ExpiresAtGT(now.UTC()),
	).ForUpdate().Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrPasswordResetRejected
		}
		return nil, commonent.MapEntError(err, passwordResetRepoName)
	}
	recordUserID := authChallengeUUID(record.UserID)
	recordContactID := authChallengeUUID(record.ContactID)
	securityVersion := authChallengeInt64(record.UserSecurityVersion)
	contactVersion := authChallengeInt64(record.ContactVersion)
	proofFormat := authChallengeEnum(record.ProofFormat)
	if record.Status != authchallenge.StatusPending || !record.ExpiresAt.After(now.UTC()) ||
		recordUserID != owner.ID || securityVersion < 1 || contactVersion < 1 ||
		owner.StatusID != entity.UserStatusActiveID || owner.DeletedAt != nil ||
		owner.SecurityVersion != securityVersion || contact.UserID != recordUserID ||
		contact.ID != recordContactID || contact.Status != userrecoverycontact.StatusVerified ||
		contact.Version != contactVersion {
		return nil, ports.ErrPasswordResetRejected
	}
	hasPassword, err := activePasswordCredentialExists(ctx, client, recordUserID)
	if err != nil {
		return nil, commonent.MapEntError(err, passwordResetRepoName)
	}
	if !hasPassword {
		return nil, ports.ErrPasswordResetRejected
	}
	return &entity.PasswordResetIntent{
		ID: record.ID, UserID: recordUserID, ContactID: recordContactID,
		ContactVersion:      uint64(contactVersion),
		UserSecurityVersion: uint64(securityVersion),
		ProofFormat:         entity.PasswordResetProofFormat(proofFormat),
		Token: entity.KeyedTokenHash{
			KeyID: authChallengeEnum(record.HashKeyID),
			Hash:  authChallengeBytes(record.TokenHash),
		},
		ExpiresAt: record.ExpiresAt.UTC(),
	}, nil
}

func (repository *PasswordResetRepository) ValidateIssued(
	ctx context.Context,
	candidates []entity.KeyedTokenHash,
	now time.Time,
) error {
	if repository == nil || repository.client == nil || ctx == nil ||
		!validKeyedTokenHashes(candidates) || now.IsZero() {
		return fmt.Errorf("%s: invalid validation lookup", passwordResetRepoName)
	}
	exists, err := repository.client.DB(ctx).AuthChallenge.Query().Where(
		passwordResetCandidatesPredicate(candidates),
		authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
		authchallenge.ProofFormatEQ(authchallenge.ProofFormatLink),
		authchallenge.StatusEQ(authchallenge.StatusPending),
		authchallenge.ExpiresAtGT(now.UTC()),
	).Exist(ctx)
	if err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if !exists {
		return ports.ErrPasswordResetRejected
	}
	return nil
}

func (repository *PasswordResetRepository) ValidateIssuedByID(
	ctx context.Context,
	id uuid.UUID,
	proofFormat entity.PasswordResetProofFormat,
	now time.Time,
) error {
	if repository == nil || repository.client == nil || ctx == nil || id == uuid.Nil ||
		!validPasswordResetProofFormat(proofFormat) || now.IsZero() {
		return fmt.Errorf("%s: invalid challenge validation", passwordResetRepoName)
	}
	exists, err := repository.client.DB(ctx).AuthChallenge.Query().Where(
		authchallenge.ID(id),
		authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
		authchallenge.ProofFormatEQ(authchallenge.ProofFormat(proofFormat)),
		authchallenge.StatusEQ(authchallenge.StatusPending),
		authchallenge.ExpiresAtGT(now.UTC()),
	).Exist(ctx)
	if err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if !exists {
		return ports.ErrPasswordResetRejected
	}
	return nil
}

func (repository *PasswordResetRepository) Consume(
	ctx context.Context,
	intent *entity.PasswordResetIntent,
	now time.Time,
) error {
	if repository == nil || repository.client == nil || ctx == nil || intent == nil ||
		intent.ID == uuid.Nil || intent.UserID == uuid.Nil || intent.ContactID == uuid.Nil ||
		intent.ContactVersion == 0 || intent.UserSecurityVersion == 0 ||
		intent.UserSecurityVersion >= math.MaxInt64 || !validPasswordResetProofFormat(intent.ProofFormat) ||
		now.IsZero() || !intent.ExpiresAt.After(now.UTC()) {
		return ports.ErrPasswordResetRejected
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return err
	}
	client := repository.client.DB(ctx)
	siblings, err := client.AuthChallenge.Query().Where(
		authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
		authchallenge.UserID(intent.UserID),
		authchallenge.IDNEQ(intent.ID),
		authchallenge.StatusEQ(authchallenge.StatusPending),
	).Select(authchallenge.FieldID).
		Order(authchallenge.ByID()).Limit(maximumPasswordResetSiblingTokens + 1).
		Modify(func(selector *sql.Selector) { selector.ForUpdate() }).All(ctx)
	if err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if len(siblings) > maximumPasswordResetSiblingTokens {
		return fmt.Errorf("%s: invalid issued sibling cardinality", passwordResetRepoName)
	}
	siblingIDs := make([]uuid.UUID, 0, len(siblings))
	for _, sibling := range siblings {
		siblingIDs = append(siblingIDs, sibling.ID)
	}
	if err := supersedePasswordResetTokens(ctx, client, siblingIDs, now); err != nil {
		return err
	}
	currentDeliveries, err := lockPasswordResetDeliveries(ctx, client, []uuid.UUID{intent.ID})
	if err != nil {
		return err
	}
	if err := cancelPasswordResetDeliveries(ctx, client, currentDeliveries, now); err != nil {
		return err
	}
	updated, err := client.AuthChallenge.Update().Where(
		authchallenge.PurposeEQ(authchallenge.PurposePasswordReset),
		authchallenge.ID(intent.ID),
		authchallenge.UserID(intent.UserID),
		authchallenge.ContactID(intent.ContactID),
		authchallenge.ContactVersion(int64(intent.ContactVersion)),
		authchallenge.UserSecurityVersion(int64(intent.UserSecurityVersion)),
		authchallenge.ProofFormatEQ(authchallenge.ProofFormat(intent.ProofFormat)),
		authchallenge.StatusEQ(authchallenge.StatusPending),
		authchallenge.ExpiresAtGT(now.UTC()),
	).SetStatus(authchallenge.StatusConsumed).
		SetConsumedAt(now.UTC()).
		AddAttemptCount(1).
		SetLastAttemptAt(now.UTC()).
		Save(ctx)
	if err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if updated != 1 {
		return ports.ErrPasswordResetRejected
	}
	updated, err = client.User.Update().Where(
		user.ID(intent.UserID),
		user.StatusIDEQ(entity.UserStatusActiveID),
		user.SecurityVersion(int64(intent.UserSecurityVersion)),
	).AddSecurityVersion(1).Save(ctx)
	if err != nil {
		return commonent.MapEntError(err, passwordResetRepoName)
	}
	if updated != 1 {
		return ports.ErrPasswordResetRejected
	}
	return nil
}

func activePasswordCredentialExists(
	ctx context.Context,
	client *generate.Client,
	userID uuid.UUID,
) (bool, error) {
	return client.Credential.Query().Where(
		credential.UserID(userID),
		credential.Type("password"),
		credential.ActiveEQ(true),
		credential.DeletedAtIsNil(),
	).Exist(ctx)
}

func recoveryContactEntity(record *generate.UserRecoveryContact) *entity.RecoveryContact {
	if record == nil || record.Version < 1 {
		return nil
	}
	result := &entity.RecoveryContact{
		ID: record.ID, UserID: record.UserID, Kind: string(record.Kind),
		Purpose: entity.RecoveryContactPurpose(record.Purpose),
		Status:  entity.RecoveryContactStatus(record.Status), Version: uint64(record.Version),
		AddressCiphertext: append([]byte(nil), record.AddressCiphertext...), KeyID: record.KeyID,
		VerifiedAt: record.VerifiedAt, RevokedAt: record.RevokedAt,
		ReplacedContactID:         record.ReplacedContactID,
		SourceFederatedIdentityID: record.SourceFederatedIdentityID,
		CreatedAt:                 record.CreatedAt.UTC(), UpdatedAt: record.UpdatedAt.UTC(),
	}
	return result
}

func validKeyedTokenHash(candidate entity.KeyedTokenHash) bool {
	return candidate.KeyID != "" && len(candidate.KeyID) <= 128 && len(candidate.Hash) == 32
}

func validKeyedTokenHashes(candidates []entity.KeyedTokenHash) bool {
	if len(candidates) == 0 || len(candidates) > 8 {
		return false
	}
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		if !validKeyedTokenHash(candidate) {
			return false
		}
		if _, exists := seen[candidate.KeyID]; exists {
			return false
		}
		seen[candidate.KeyID] = struct{}{}
	}
	return true
}

func validPasswordResetProofFormat(value entity.PasswordResetProofFormat) bool {
	return value == entity.PasswordResetProofFormatLink ||
		value == entity.PasswordResetProofFormatEmailCode
}

func passwordResetCandidatesPredicate(
	candidates []entity.KeyedTokenHash,
) predicate.AuthChallenge {
	predicates := make([]predicate.AuthChallenge, 0, len(candidates))
	for _, candidate := range candidates {
		predicates = append(predicates, authchallenge.And(
			authchallenge.HashKeyID(candidate.KeyID),
			authchallenge.TokenHashEQ(append([]byte(nil), candidate.Hash...)),
		))
	}
	return authchallenge.Or(predicates...)
}

var _ ports.PasswordResetRepository = (*PasswordResetRepository)(nil)
var _ ports.PasswordResetOTPRepository = (*PasswordResetRepository)(nil)
