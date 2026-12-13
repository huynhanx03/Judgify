package db

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"entgo.io/ent/dialect/sql"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/authchallenge"
	"github.com/huynhanx03/judgify/internal/ent/generate/authsession"
	"github.com/huynhanx03/judgify/internal/ent/generate/predicate"
	"github.com/huynhanx03/judgify/internal/ent/generate/user"
	"github.com/huynhanx03/judgify/internal/ent/generate/userrecoverycontact"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	recoveryContactRepositoryName       = "recovery contact"
	recoveryContactEmailKind            = "email"
	maximumStoredContactCiphertextBytes = 1024
)

type recoveryCommandReceiptPayload struct {
	Kind      ports.RecoveryContactCommandKind `json:"kind"`
	SessionID uuid.UUID                        `json:"session_id"`
}

type RecoveryContactRepository struct {
	client *dbent.EntClient
}

func NewRecoveryContactRepository(client *dbent.EntClient) *RecoveryContactRepository {
	return &RecoveryContactRepository{client: client}
}

func (repository *RecoveryContactRepository) CreatePending(
	ctx context.Context,
	issue ports.RecoveryContactIssue,
) error {
	if repository == nil || repository.client == nil || ctx == nil ||
		!validRecoveryContactIssue(issue) {
		return fmt.Errorf("%s: invalid registration issue", recoveryContactRepositoryName)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return err
	}
	client := repository.client.DB(ctx)
	owner, err := client.User.Query().Where(
		user.ID(issue.Contact.UserID),
		user.StatusIDEQ(entity.UserStatusActiveID),
		user.DeletedAtIsNil(),
	).ForUpdate().Only(ctx)
	if err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if owner.ID != issue.Contact.UserID {
		return ports.ErrRecoveryContactRejected
	}
	existing, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.UserID(issue.Contact.UserID),
		userrecoverycontact.KindEQ(userrecoverycontact.KindEmail),
		userrecoverycontact.StatusIn(
			userrecoverycontact.StatusPending,
			userrecoverycontact.StatusVerified,
		),
	).Order(userrecoverycontact.ByID()).Modify(func(selector *sql.Selector) {
		selector.ForUpdate()
	}).All(ctx)
	if err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if len(existing) != 0 {
		return ports.ErrRecoveryContactRejected
	}
	createdAt := issue.IssuedAt.UTC()
	if _, err := client.UserRecoveryContact.Create().
		SetID(issue.Contact.ID).
		SetUserID(issue.Contact.UserID).
		SetKind(userrecoverycontact.KindEmail).
		SetPurpose(userrecoverycontact.Purpose(issue.Contact.Purpose)).
		SetLookupHash(append([]byte(nil), issue.LookupHash...)).
		SetFingerprintHash(append([]byte(nil), issue.FingerprintHash...)).
		SetAddressCiphertext(append([]byte(nil), issue.Contact.AddressCiphertext...)).
		SetKeyID(issue.Contact.KeyID).
		SetStatus(userrecoverycontact.StatusPending).
		SetVersion(int64(issue.Contact.Version)).
		SetCreatedAt(createdAt).
		SetUpdatedAt(createdAt).
		Save(ctx); err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if _, err := client.AuthChallenge.Create().
		SetID(issue.TokenID).
		SetPurpose(authchallenge.PurposeRecoveryContactVerification).
		SetContactID(issue.Contact.ID).
		SetContactVersion(int64(issue.Contact.Version)).
		SetHashKeyID(issue.Token.KeyID).
		SetTokenHash(append([]byte(nil), issue.Token.Hash...)).
		SetContactAction(authchallenge.ContactAction(issue.Contact.Purpose)).
		SetProofFormat(authchallenge.ProofFormat(issue.ProofFormat)).
		SetStatus(authchallenge.StatusPending).
		SetExpiresAt(issue.ExpiresAt.UTC()).
		SetCreatedAt(createdAt).
		SetUpdatedAt(createdAt).
		Save(ctx); err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	return nil
}

func (repository *RecoveryContactRepository) CreateOAuthVerifiedIfAbsent(
	ctx context.Context,
	prepared ports.PreparedOAuthRecoveryContact,
) (bool, error) {
	contact := prepared.Contact
	if repository == nil || repository.client == nil || ctx == nil ||
		contact.ID == uuid.Nil || contact.UserID == uuid.Nil ||
		contact.SourceFederatedIdentityID == nil || *contact.SourceFederatedIdentityID == uuid.Nil ||
		contact.Kind != recoveryContactEmailKind || contact.Purpose != entity.RecoveryContactPurposeOAuthLink ||
		contact.Status != entity.RecoveryContactStatusVerified || contact.Version != 1 ||
		contact.VerifiedAt == nil || len(contact.AddressCiphertext) < 2 ||
		len(contact.AddressCiphertext) > maximumStoredContactCiphertextBytes || contact.KeyID == "" ||
		len(prepared.LookupHash) != 32 || len(prepared.FingerprintHash) != 32 {
		return false, fmt.Errorf("%s: invalid oauth recovery contact", recoveryContactRepositoryName)
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return false, err
	}
	client := repository.client.DB(ctx)
	owner, err := client.User.Query().Where(
		user.ID(contact.UserID), user.StatusIDEQ(entity.UserStatusActiveID), user.DeletedAtIsNil(),
	).ForUpdate().Only(ctx)
	if err != nil {
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if owner.ID != contact.UserID {
		return false, ports.ErrRecoveryContactRejected
	}
	// A pending/manual verified contact is user intent. Leave it untouched;
	// OAuth may only become recovery authority when no contact is in progress.
	existing, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.UserID(contact.UserID),
		userrecoverycontact.KindEQ(userrecoverycontact.KindEmail),
		userrecoverycontact.StatusIn(userrecoverycontact.StatusPending, userrecoverycontact.StatusVerified),
	).ForUpdate().Exist(ctx)
	if err != nil {
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if existing {
		return false, nil
	}
	_, err = client.UserRecoveryContact.Create().
		SetID(contact.ID).
		SetUserID(contact.UserID).
		SetKind(userrecoverycontact.KindEmail).
		SetPurpose(userrecoverycontact.PurposeOauthLink).
		SetSourceFederatedIdentityID(*contact.SourceFederatedIdentityID).
		SetLookupHash(append([]byte(nil), prepared.LookupHash...)).
		SetFingerprintHash(append([]byte(nil), prepared.FingerprintHash...)).
		SetAddressCiphertext(append([]byte(nil), contact.AddressCiphertext...)).
		SetKeyID(contact.KeyID).
		SetStatus(userrecoverycontact.StatusVerified).
		SetVersion(1).
		SetVerifiedAt(contact.VerifiedAt.UTC()).
		SetCreatedAt(contact.CreatedAt.UTC()).
		SetUpdatedAt(contact.UpdatedAt.UTC()).
		Save(ctx)
	if err != nil {
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	return true, nil
}

func (repository *RecoveryContactRepository) RevokeOAuthVerified(
	ctx context.Context,
	userID, identityID uuid.UUID,
	at time.Time,
) error {
	if repository == nil || repository.client == nil || ctx == nil ||
		userID == uuid.Nil || identityID == uuid.Nil || at.IsZero() {
		return fmt.Errorf("%s: invalid oauth recovery revocation", recoveryContactRepositoryName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return err
	}
	_, err := repository.client.DB(ctx).UserRecoveryContact.Update().Where(
		userrecoverycontact.UserID(userID),
		userrecoverycontact.PurposeEQ(userrecoverycontact.PurposeOauthLink),
		userrecoverycontact.SourceFederatedIdentityID(identityID),
		userrecoverycontact.StatusEQ(userrecoverycontact.StatusVerified),
	).SetStatus(userrecoverycontact.StatusRevoked).ClearSourceFederatedIdentityID().SetRevokedAt(at.UTC()).SetUpdatedAt(at.UTC()).Save(ctx)
	if err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	return nil
}

func (repository *RecoveryContactRepository) GetState(
	ctx context.Context,
	userID, sessionID uuid.UUID,
	now time.Time,
) (*ports.RecoveryContactState, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		userID == uuid.Nil || sessionID == uuid.Nil || now.IsZero() {
		return nil, fmt.Errorf("%s: invalid management lookup", recoveryContactRepositoryName)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now = now.UTC()
	client := repository.client.DB(ctx)
	session, err := client.AuthSession.Query().Where(
		authsession.ID(sessionID),
		authsession.UserID(userID),
		authsession.StatusEQ(authsession.StatusActive),
		authsession.IdleExpiresAtGT(now),
		authsession.AbsoluteExpiresAtGT(now),
	).WithUser(func(query *generate.UserQuery) {
		query.Select(
			user.FieldID,
			user.FieldStatusID,
			user.FieldSecurityVersion,
			user.FieldDeletedAt,
		)
	}).Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrRecoveryContactRejected
		}
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	owner, err := session.Edges.UserOrErr()
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if owner.ID != userID || owner.StatusID != entity.UserStatusActiveID || owner.DeletedAt != nil ||
		owner.SecurityVersion < 1 || session.UserSecurityVersion != owner.SecurityVersion {
		return nil, ports.ErrRecoveryContactRejected
	}

	contacts, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.UserID(userID),
		userrecoverycontact.KindEQ(userrecoverycontact.KindEmail),
		userrecoverycontact.StatusIn(
			userrecoverycontact.StatusPending,
			userrecoverycontact.StatusVerified,
		),
	).Order(userrecoverycontact.ByID()).All(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if len(contacts) > 2 {
		return nil, fmt.Errorf("%s: invalid active contact cardinality", recoveryContactRepositoryName)
	}
	state := &ports.RecoveryContactState{
		UserID: userID, SessionID: sessionID,
		LastReauthenticatedAt: session.LastReauthenticatedAt.UTC(),
	}
	for _, record := range contacts {
		contact := recoveryContactEntity(record)
		if contact == nil {
			return nil, fmt.Errorf("%s: invalid contact projection", recoveryContactRepositoryName)
		}
		switch contact.Status {
		case entity.RecoveryContactStatusVerified:
			if state.Current != nil {
				return nil, fmt.Errorf("%s: duplicate verified contact", recoveryContactRepositoryName)
			}
			state.Current = contact
		case entity.RecoveryContactStatusPending:
			if state.Pending != nil {
				return nil, fmt.Errorf("%s: duplicate pending contact", recoveryContactRepositoryName)
			}
			state.Pending = contact
		default:
			return nil, fmt.Errorf("%s: invalid active contact status", recoveryContactRepositoryName)
		}
	}
	hasPassword, err := activePasswordCredentialExists(ctx, client, userID)
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	state.CanRemove = state.Current != nil && state.Pending == nil && !hasPassword
	if state.Pending == nil {
		return state, nil
	}
	token, err := client.AuthChallenge.Query().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ContactID(state.Pending.ID),
		authchallenge.ContactVersion(int64(state.Pending.Version)),
		authchallenge.StatusEQ(authchallenge.StatusPending),
	).Order(
		authchallenge.ByCreatedAt(sql.OrderDesc()),
		authchallenge.ByID(sql.OrderDesc()),
	).First(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	state.PendingVerificationExpiresAt = token.ExpiresAt.UTC()
	state.PendingLastIssuedAt = token.CreatedAt.UTC()
	rows, err := client.OutboxEvent.QueryContext(ctx, `
		SELECT state FROM outbox_events
		WHERE aggregate_type = 'auth_challenge' AND aggregate_id = $1
			AND event_type = 'identity.security_email.recovery_contact_verification.v1'
		ORDER BY occurred_at DESC, id DESC LIMIT 1`, token.ID)
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
		}
		return nil, fmt.Errorf("%s: missing verification outbox event", recoveryContactRepositoryName)
	}
	var deliveryState string
	if err := rows.Scan(&deliveryState); err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	switch deliveryState {
	case "pending", "leased":
		state.PendingDeliveryState = entity.RecoveryContactDeliveryQueued
	case "published":
		state.PendingDeliveryState = entity.RecoveryContactDeliverySent
	case "dead", "cancelled":
		state.PendingDeliveryState = entity.RecoveryContactDeliveryFailed
	default:
		return nil, fmt.Errorf("%s: invalid delivery state", recoveryContactRepositoryName)
	}
	return state, nil
}

func (repository *RecoveryContactRepository) VerifyIssued(
	ctx context.Context,
	candidates []entity.KeyedTokenHash,
	now time.Time,
) (*entity.RecoveryContactVerificationResult, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		!validKeyedTokenHashes(candidates) || now.IsZero() {
		return nil, fmt.Errorf("%s: invalid verification lookup", recoveryContactRepositoryName)
	}
	return repository.verifyIssued(
		ctx,
		recoveryVerificationCandidatesPredicate(candidates),
		authchallenge.ProofFormatLink,
		now,
	)
}

func (repository *RecoveryContactRepository) VerificationCodeProof(
	ctx context.Context,
	challengeID uuid.UUID,
	now time.Time,
) (entity.KeyedTokenHash, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		challengeID == uuid.Nil || now.IsZero() {
		return entity.KeyedTokenHash{}, fmt.Errorf("%s: invalid verification code lookup", recoveryContactRepositoryName)
	}
	if err := ctx.Err(); err != nil {
		return entity.KeyedTokenHash{}, err
	}
	record, err := repository.client.DB(ctx).AuthChallenge.Query().Where(
		authchallenge.ID(challengeID),
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ProofFormatEQ(authchallenge.ProofFormatEmailCode),
		authchallenge.StatusEQ(authchallenge.StatusPending),
		authchallenge.ExpiresAtGT(now.UTC()),
	).Select(
		authchallenge.FieldHashKeyID,
		authchallenge.FieldTokenHash,
	).Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return entity.KeyedTokenHash{}, ports.ErrRecoveryContactRejected
		}
		return entity.KeyedTokenHash{}, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	proof := entity.KeyedTokenHash{
		KeyID: authChallengeEnum(record.HashKeyID),
		Hash:  authChallengeBytes(record.TokenHash),
	}
	if !validKeyedTokenHash(proof) {
		return entity.KeyedTokenHash{}, ports.ErrRecoveryContactRejected
	}
	return proof, nil
}

func (repository *RecoveryContactRepository) VerifyIssuedCode(
	ctx context.Context,
	challengeID uuid.UUID,
	proof entity.KeyedTokenHash,
	now time.Time,
) (*entity.RecoveryContactVerificationResult, error) {
	if repository == nil || repository.client == nil || ctx == nil || challengeID == uuid.Nil ||
		!validKeyedTokenHash(proof) || now.IsZero() {
		return nil, fmt.Errorf("%s: invalid verification code consume", recoveryContactRepositoryName)
	}
	return repository.verifyIssued(
		ctx,
		authchallenge.And(
			authchallenge.ID(challengeID),
			authchallenge.HashKeyID(proof.KeyID),
			authchallenge.TokenHashEQ(append([]byte(nil), proof.Hash...)),
		),
		authchallenge.ProofFormatEmailCode,
		now,
	)
}

func (repository *RecoveryContactRepository) RecordVerificationCodeFailure(
	ctx context.Context,
	challengeID uuid.UUID,
	at time.Time,
) (bool, error) {
	if repository == nil || repository.client == nil || ctx == nil || challengeID == uuid.Nil || at.IsZero() {
		return false, fmt.Errorf("%s: invalid failed-code update", recoveryContactRepositoryName)
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return false, err
	}
	result, err := repository.client.DB(ctx).AuthChallenge.ExecContext(ctx, `
		UPDATE auth_challenges
		SET attempt_count = attempt_count + 1,
			status = CASE WHEN attempt_count + 1 >= 5 THEN 'exhausted' ELSE status END,
			exhausted_at = CASE WHEN attempt_count + 1 >= 5 THEN $2 ELSE exhausted_at END,
			last_attempt_at = $2,
			updated_at = clock_timestamp()
		WHERE id = $1 AND purpose = 'recovery_contact_verification'
			AND proof_format = 'email_code' AND status = 'pending'
			AND expires_at > $2 AND attempt_count < 5`,
		challengeID, at.UTC())
	if err != nil {
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("%s: read failed-code update result: %w", recoveryContactRepositoryName, err)
	}
	return count == 1, nil
}

func (repository *RecoveryContactRepository) verifyIssued(
	ctx context.Context,
	lookup predicate.AuthChallenge,
	proofFormat authchallenge.ProofFormat,
	now time.Time,
) (*entity.RecoveryContactVerificationResult, error) {
	if repository == nil || repository.client == nil || ctx == nil || now.IsZero() {
		return nil, fmt.Errorf("%s: invalid verification lookup", recoveryContactRepositoryName)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return nil, err
	}
	client := repository.client.DB(ctx)
	snapshot, err := client.AuthChallenge.Query().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ProofFormatEQ(proofFormat),
		lookup,
	).
		Select(
			authchallenge.FieldID,
			authchallenge.FieldContactID,
		).
		Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrRecoveryContactRejected
		}
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	challengeContactID := authChallengeUUID(snapshot.ContactID)
	if challengeContactID == uuid.Nil {
		return nil, ports.ErrRecoveryContactRejected
	}
	contactSnapshot, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.ID(challengeContactID),
	).Select(
		userrecoverycontact.FieldID,
		userrecoverycontact.FieldUserID,
	).Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrRecoveryContactRejected
		}
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	owner, err := client.User.Query().Where(user.ID(contactSnapshot.UserID)).ForUpdate().Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrRecoveryContactRejected
		}
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	contacts, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.UserID(owner.ID),
		userrecoverycontact.KindEQ(userrecoverycontact.KindEmail),
	).Order(userrecoverycontact.ByID()).Modify(func(selector *sql.Selector) {
		selector.ForUpdate()
	}).All(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	record, err := client.AuthChallenge.Query().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ProofFormatEQ(proofFormat),
		authchallenge.ID(snapshot.ID),
		lookup,
	).ForUpdate().Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return nil, ports.ErrRecoveryContactRejected
		}
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	now = now.UTC()
	if owner.StatusID != entity.UserStatusActiveID || owner.DeletedAt != nil ||
		record.Status != authchallenge.StatusPending ||
		!record.ExpiresAt.After(now) || authChallengeInt64(record.ContactVersion) < 1 {
		return nil, ports.ErrRecoveryContactRejected
	}

	var candidate *generate.UserRecoveryContact
	var current *generate.UserRecoveryContact
	for _, contact := range contacts {
		if contact.ID == authChallengeUUID(record.ContactID) {
			candidate = contact
		}
		if contact.Status == userrecoverycontact.StatusVerified {
			if current != nil {
				return nil, ports.ErrRecoveryContactRejected
			}
			current = contact
		}
	}
	if candidate == nil || candidate.UserID != owner.ID ||
		candidate.Status != userrecoverycontact.StatusPending ||
		candidate.Version != authChallengeInt64(record.ContactVersion) ||
		string(candidate.Purpose) != authChallengeEnum(record.ContactAction) {
		return nil, ports.ErrRecoveryContactRejected
	}
	latest, err := client.AuthChallenge.Query().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ContactID(authChallengeUUID(record.ContactID)),
		authchallenge.ContactVersion(authChallengeInt64(record.ContactVersion)),
		authchallenge.StatusEQ(authchallenge.StatusPending),
	).Order(
		authchallenge.ByCreatedAt(sql.OrderDesc()),
		authchallenge.ByID(sql.OrderDesc()),
	).First(ctx)
	if err != nil || latest.ID != record.ID {
		return nil, ports.ErrRecoveryContactRejected
	}
	purpose := entity.RecoveryContactPurpose(candidate.Purpose)
	switch purpose {
	case entity.RecoveryContactPurposeRegistration:
		if current != nil {
			return nil, ports.ErrRecoveryContactRejected
		}
	case entity.RecoveryContactPurposeReplacement:
		if current == nil || current.ID == candidate.ID {
			return nil, ports.ErrRecoveryContactRejected
		}
	default:
		return nil, ports.ErrRecoveryContactRejected
	}

	if current != nil {
		updated, updateErr := client.UserRecoveryContact.Update().Where(
			userrecoverycontact.ID(current.ID),
			userrecoverycontact.StatusEQ(userrecoverycontact.StatusVerified),
		).SetStatus(userrecoverycontact.StatusRevoked).
			SetRevokedAt(now).
			SetReplacedContactID(candidate.ID).
			Save(ctx)
		if updateErr != nil {
			return nil, commonent.MapEntError(updateErr, recoveryContactRepositoryName)
		}
		if updated != 1 {
			return nil, ports.ErrRecoveryContactRejected
		}
	}
	updated, err := client.UserRecoveryContact.Update().Where(
		userrecoverycontact.ID(candidate.ID),
		userrecoverycontact.StatusEQ(userrecoverycontact.StatusPending),
		userrecoverycontact.Version(authChallengeInt64(record.ContactVersion)),
	).SetStatus(userrecoverycontact.StatusVerified).
		SetVerifiedAt(now).
		Save(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if updated != 1 {
		return nil, ports.ErrRecoveryContactRejected
	}
	updated, err = client.AuthChallenge.Update().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ID(record.ID),
		authchallenge.StatusEQ(authchallenge.StatusPending),
		authchallenge.ExpiresAtGT(now),
	).SetStatus(authchallenge.StatusConsumed).
		SetConsumedAt(now).
		AddAttemptCount(1).
		SetLastAttemptAt(now).
		Save(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if updated != 1 {
		return nil, ports.ErrRecoveryContactRejected
	}
	if _, err := client.AuthChallenge.Update().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ContactID(authChallengeUUID(record.ContactID)),
		authchallenge.IDNEQ(record.ID),
		authchallenge.StatusEQ(authchallenge.StatusPending),
	).SetStatus(authchallenge.StatusSuperseded).
		SetSupersededAt(now).
		Save(ctx); err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	verificationIDs, err := client.AuthChallenge.Query().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ContactID(authChallengeUUID(record.ContactID)),
	).IDs(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if err := cancelSecurityEmailEvents(ctx, client, verificationIDs,
		"identity.security_email.recovery_contact_verification.v1", now); err != nil {
		return nil, err
	}
	return &entity.RecoveryContactVerificationResult{
		UserID: owner.ID, ContactID: candidate.ID, Purpose: purpose,
		Version: uint64(candidate.Version),
	}, nil
}

func (repository *RecoveryContactRepository) StartReplacement(
	ctx context.Context,
	command ports.RecoveryContactReplacementCommand,
) (bool, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		command.Command.Kind != ports.RecoveryContactCommandReplace ||
		!validRecoveryMutationCommand(command.Command) ||
		command.ExpectedCurrentVersion == 0 || command.ExpectedCurrentVersion >= math.MaxInt64 ||
		command.ReplacementWindowStart.IsZero() ||
		!command.ReplacementWindowStart.Before(command.Command.Now) ||
		command.MaximumReplacements < 1 || command.MaximumReplacements > 100 ||
		!validReplacementRecoveryIssue(command.Issue, command.Command.UserID, command.ExpectedCurrentVersion+1) {
		return false, fmt.Errorf("%s: invalid replacement command", recoveryContactRepositoryName)
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return false, err
	}
	client := repository.client.DB(ctx)
	replayed, err := lockRecoveryMutationAuthority(ctx, client, command.Command)
	if err != nil || replayed {
		return false, err
	}
	contacts, err := activeRecoveryContactsForUpdate(ctx, client, command.Command.UserID)
	if err != nil {
		return false, err
	}
	current, pending, err := selectActiveRecoveryContacts(contacts)
	if err != nil || current == nil || current.Version != int64(command.ExpectedCurrentVersion) {
		return false, ports.ErrRecoveryContactVersionConflict
	}
	if hmac.Equal(current.FingerprintHash, command.Issue.FingerprintHash) ||
		pending != nil && hmac.Equal(pending.FingerprintHash, command.Issue.FingerprintHash) {
		return false, ports.ErrRecoveryContactVersionConflict
	}
	count, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.UserID(command.Command.UserID),
		userrecoverycontact.PurposeEQ(userrecoverycontact.PurposeReplacement),
		userrecoverycontact.CreatedAtGTE(command.ReplacementWindowStart.UTC()),
	).Count(ctx)
	if err != nil {
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if count >= command.MaximumReplacements {
		return false, ports.ErrRecoveryContactRateLimited
	}
	if pending != nil {
		if err := retirePendingRecoveryContact(ctx, client, pending, command.Command.Now); err != nil {
			return false, err
		}
	}
	if err := createRecoveryContactIssue(ctx, client, command.Issue); err != nil {
		return false, err
	}
	if err := createRecoveryCommandReceipt(ctx, client, command.Command); err != nil {
		return false, err
	}
	return true, nil
}

func (repository *RecoveryContactRepository) ResendPending(
	ctx context.Context,
	command ports.RecoveryContactResendCommand,
) (bool, error) {
	if repository == nil || repository.client == nil || ctx == nil ||
		command.Command.Kind != ports.RecoveryContactCommandResend ||
		!validRecoveryMutationCommand(command.Command) || command.ContactID == uuid.Nil ||
		command.ExpectedPendingVersion == 0 || command.ExpectedPendingVersion > math.MaxInt64 ||
		command.TokenID == uuid.Nil || !validKeyedTokenHash(command.Token) ||
		!validRecoveryContactProofFormat(command.ProofFormat) ||
		command.IssuedAt.IsZero() || !command.ExpiresAt.After(command.IssuedAt) ||
		command.HourlyWindowStart.IsZero() || command.DailyWindowStart.IsZero() ||
		!command.DailyWindowStart.Before(command.HourlyWindowStart) ||
		!command.HourlyWindowStart.Before(command.Command.Now) ||
		command.MaximumPerHour < 1 || command.MaximumPerHour > 100 ||
		command.MaximumPerDay < command.MaximumPerHour || command.MaximumPerDay > 1000 ||
		command.Cooldown < ports.MinimumSecurityEmailResendCooldown || command.Cooldown > time.Hour {
		return false, fmt.Errorf("%s: invalid resend command", recoveryContactRepositoryName)
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return false, err
	}
	client := repository.client.DB(ctx)
	replayed, err := lockRecoveryMutationAuthority(ctx, client, command.Command)
	if err != nil || replayed {
		return false, err
	}
	contacts, err := activeRecoveryContactsForUpdate(ctx, client, command.Command.UserID)
	if err != nil {
		return false, err
	}
	_, pending, err := selectActiveRecoveryContacts(contacts)
	if err != nil || pending == nil || pending.ID != command.ContactID ||
		pending.Version != int64(command.ExpectedPendingVersion) {
		return false, ports.ErrRecoveryContactVersionConflict
	}
	tokens, err := client.AuthChallenge.Query().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ContactID(command.ContactID),
		authchallenge.ContactVersion(int64(command.ExpectedPendingVersion)),
		authchallenge.ContactActionEQ(authchallenge.ContactAction(pending.Purpose)),
		authchallenge.Or(
			authchallenge.CreatedAtGTE(command.DailyWindowStart.UTC()),
			authchallenge.StatusEQ(authchallenge.StatusPending),
		),
	).Order(
		authchallenge.ByCreatedAt(sql.OrderDesc()),
		authchallenge.ByID(sql.OrderDesc()),
	).Limit(command.MaximumPerDay + 9).Modify(func(selector *sql.Selector) {
		selector.ForUpdate()
	}).All(ctx)
	if err != nil {
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if len(tokens) == 0 {
		return false, ports.ErrRecoveryContactVersionConflict
	}
	latest := tokens[0]
	if command.Command.Now.Before(latest.CreatedAt.UTC().Add(command.Cooldown)) {
		return false, ports.ErrRecoveryContactRateLimited
	}
	hourly, daily := 0, 0
	issuedIDs := make([]uuid.UUID, 0, len(tokens))
	for _, token := range tokens {
		createdAt := token.CreatedAt.UTC()
		if !createdAt.Before(command.DailyWindowStart.UTC()) {
			daily++
		}
		if !createdAt.Before(command.HourlyWindowStart.UTC()) {
			hourly++
		}
		if token.Status == authchallenge.StatusPending {
			issuedIDs = append(issuedIDs, token.ID)
		}
	}
	if hourly >= command.MaximumPerHour || daily >= command.MaximumPerDay {
		return false, ports.ErrRecoveryContactRateLimited
	}
	if err := supersedeRecoveryVerificationTokens(ctx, client, issuedIDs, command.Command.Now); err != nil {
		return false, err
	}
	if _, err := client.AuthChallenge.Create().
		SetID(command.TokenID).
		SetPurpose(authchallenge.PurposeRecoveryContactVerification).
		SetContactID(command.ContactID).
		SetContactVersion(int64(command.ExpectedPendingVersion)).
		SetHashKeyID(command.Token.KeyID).
		SetTokenHash(append([]byte(nil), command.Token.Hash...)).
		SetContactAction(authchallenge.ContactAction(pending.Purpose)).
		SetProofFormat(authchallenge.ProofFormat(command.ProofFormat)).
		SetStatus(authchallenge.StatusPending).
		SetExpiresAt(command.ExpiresAt.UTC()).
		SetCreatedAt(command.IssuedAt.UTC()).
		SetUpdatedAt(command.IssuedAt.UTC()).
		Save(ctx); err != nil {
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if err := createRecoveryCommandReceipt(ctx, client, command.Command); err != nil {
		return false, err
	}
	return true, nil
}

func (repository *RecoveryContactRepository) CancelPending(
	ctx context.Context,
	command ports.RecoveryContactVersionCommand,
) (bool, error) {
	return repository.transitionRecoveryContact(ctx, command, true)
}

func (repository *RecoveryContactRepository) RemoveCurrent(
	ctx context.Context,
	command ports.RecoveryContactVersionCommand,
) (bool, error) {
	return repository.transitionRecoveryContact(ctx, command, false)
}

func (repository *RecoveryContactRepository) transitionRecoveryContact(
	ctx context.Context,
	command ports.RecoveryContactVersionCommand,
	pendingTransition bool,
) (bool, error) {
	expectedKind := ports.RecoveryContactCommandRemove
	if pendingTransition {
		expectedKind = ports.RecoveryContactCommandCancelPending
	}
	if repository == nil || repository.client == nil || ctx == nil ||
		command.Command.Kind != expectedKind || !validRecoveryMutationCommand(command.Command) ||
		command.ExpectedVersion == 0 || command.ExpectedVersion > math.MaxInt64 {
		return false, fmt.Errorf("%s: invalid versioned command", recoveryContactRepositoryName)
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := requireSecurityEmailTransaction(ctx); err != nil {
		return false, err
	}
	client := repository.client.DB(ctx)
	replayed, err := lockRecoveryMutationAuthority(ctx, client, command.Command)
	if err != nil || replayed {
		return false, err
	}
	contacts, err := activeRecoveryContactsForUpdate(ctx, client, command.Command.UserID)
	if err != nil {
		return false, err
	}
	current, pending, err := selectActiveRecoveryContacts(contacts)
	if err != nil {
		return false, err
	}
	if pendingTransition {
		if pending == nil || pending.Version != int64(command.ExpectedVersion) {
			return false, ports.ErrRecoveryContactVersionConflict
		}
		if err := retirePendingRecoveryContact(ctx, client, pending, command.Command.Now); err != nil {
			return false, err
		}
	} else {
		if current == nil || current.Version != int64(command.ExpectedVersion) || pending != nil {
			return false, ports.ErrRecoveryContactVersionConflict
		}
		hasPassword, passwordErr := activePasswordCredentialExists(ctx, client, command.Command.UserID)
		if passwordErr != nil {
			return false, commonent.MapEntError(passwordErr, recoveryContactRepositoryName)
		}
		if hasPassword {
			return false, ports.ErrRecoveryContactRemovalRejected
		}
		updated, updateErr := client.UserRecoveryContact.Update().Where(
			userrecoverycontact.ID(current.ID),
			userrecoverycontact.StatusEQ(userrecoverycontact.StatusVerified),
			userrecoverycontact.Version(current.Version),
		).SetStatus(userrecoverycontact.StatusRevoked).
			SetRevokedAt(command.Command.Now.UTC()).
			SetAddressCiphertext([]byte{0}).
			Save(ctx)
		if updateErr != nil {
			return false, commonent.MapEntError(updateErr, recoveryContactRepositoryName)
		}
		if updated != 1 {
			return false, ports.ErrRecoveryContactVersionConflict
		}
	}
	if err := createRecoveryCommandReceipt(ctx, client, command.Command); err != nil {
		return false, err
	}
	return true, nil
}

func lockRecoveryMutationAuthority(
	ctx context.Context,
	client *generate.Client,
	command ports.RecoveryContactMutationCommand,
) (bool, error) {
	owner, err := client.User.Query().Where(
		user.ID(command.UserID),
		user.StatusIDEQ(entity.UserStatusActiveID),
		user.DeletedAtIsNil(),
	).ForUpdate().Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return false, ports.ErrRecoveryContactRejected
		}
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	session, err := client.AuthSession.Query().Where(
		authsession.ID(command.SessionID),
		authsession.UserID(command.UserID),
		authsession.StatusEQ(authsession.StatusActive),
		authsession.IdleExpiresAtGT(command.Now.UTC()),
		authsession.AbsoluteExpiresAtGT(command.Now.UTC()),
	).ForUpdate().Only(ctx)
	if err != nil {
		if generate.IsNotFound(err) {
			return false, ports.ErrRecoveryContactRejected
		}
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if owner.SecurityVersion < 1 || session.UserSecurityVersion != owner.SecurityVersion {
		return false, ports.ErrRecoveryContactRejected
	}
	receipt, found, err := findCommandReceipt(
		ctx,
		client,
		commandReceiptRecoveryContact,
		"user",
		command.UserID.String(),
		command.IdempotencyKey,
		true,
	)
	if err != nil {
		return false, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if found {
		if receipt.ResultPayload == nil || receipt.RequestFingerprint == nil {
			return false, ports.ErrRecoveryContactIdempotencyConflict
		}
		var payload recoveryCommandReceiptPayload
		if err := json.Unmarshal([]byte(receipt.ResultPayload), &payload); err != nil ||
			payload.SessionID != command.SessionID || payload.Kind != command.Kind ||
			!hmac.Equal(*receipt.RequestFingerprint, command.RequestFingerprint) {
			return false, ports.ErrRecoveryContactIdempotencyConflict
		}
		return true, nil
	}
	if session.LastReauthenticatedAt.UTC().Before(command.RecentAfter.UTC()) {
		return false, ports.ErrRecoveryContactRecentAuthenticationRequired
	}
	return false, nil
}

func activeRecoveryContactsForUpdate(
	ctx context.Context,
	client *generate.Client,
	userID uuid.UUID,
) ([]*generate.UserRecoveryContact, error) {
	contacts, err := client.UserRecoveryContact.Query().Where(
		userrecoverycontact.UserID(userID),
		userrecoverycontact.KindEQ(userrecoverycontact.KindEmail),
		userrecoverycontact.StatusIn(userrecoverycontact.StatusPending, userrecoverycontact.StatusVerified),
	).Order(userrecoverycontact.ByID()).Limit(3).Modify(func(selector *sql.Selector) {
		selector.ForUpdate()
	}).All(ctx)
	if err != nil {
		return nil, commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if len(contacts) > 2 {
		return nil, fmt.Errorf("%s: invalid active contact cardinality", recoveryContactRepositoryName)
	}
	return contacts, nil
}

func selectActiveRecoveryContacts(
	contacts []*generate.UserRecoveryContact,
) (*generate.UserRecoveryContact, *generate.UserRecoveryContact, error) {
	var current, pending *generate.UserRecoveryContact
	for _, contact := range contacts {
		if contact == nil {
			return nil, nil, fmt.Errorf("%s: nil active contact", recoveryContactRepositoryName)
		}
		switch contact.Status {
		case userrecoverycontact.StatusVerified:
			if current != nil {
				return nil, nil, fmt.Errorf("%s: duplicate verified contact", recoveryContactRepositoryName)
			}
			current = contact
		case userrecoverycontact.StatusPending:
			if pending != nil {
				return nil, nil, fmt.Errorf("%s: duplicate pending contact", recoveryContactRepositoryName)
			}
			pending = contact
		default:
			return nil, nil, fmt.Errorf("%s: invalid active contact status", recoveryContactRepositoryName)
		}
	}
	return current, pending, nil
}

func retirePendingRecoveryContact(
	ctx context.Context,
	client *generate.Client,
	pending *generate.UserRecoveryContact,
	now time.Time,
) error {
	if pending == nil {
		return fmt.Errorf("%s: nil pending contact", recoveryContactRepositoryName)
	}
	tokens, err := client.AuthChallenge.Query().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.ContactID(pending.ID),
	).Order(authchallenge.ByID()).Limit(257).Modify(func(selector *sql.Selector) {
		selector.ForUpdate()
	}).All(ctx)
	if err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if len(tokens) > 256 {
		return fmt.Errorf("%s: verification history exceeds bound", recoveryContactRepositoryName)
	}
	issuedIDs := make([]uuid.UUID, 0, len(tokens))
	for _, token := range tokens {
		if token.Status == authchallenge.StatusPending {
			issuedIDs = append(issuedIDs, token.ID)
		}
	}
	if err := supersedeRecoveryVerificationTokens(ctx, client, issuedIDs, now); err != nil {
		return err
	}
	updated, err := client.UserRecoveryContact.Update().Where(
		userrecoverycontact.ID(pending.ID),
		userrecoverycontact.StatusEQ(userrecoverycontact.StatusPending),
		userrecoverycontact.Version(pending.Version),
	).SetStatus(userrecoverycontact.StatusRevoked).
		SetRevokedAt(now.UTC()).
		SetAddressCiphertext([]byte{0}).
		Save(ctx)
	if err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if updated != 1 {
		return ports.ErrRecoveryContactVersionConflict
	}
	return nil
}

func supersedeRecoveryVerificationTokens(
	ctx context.Context,
	client *generate.Client,
	tokenIDs []uuid.UUID,
	now time.Time,
) error {
	if len(tokenIDs) == 0 {
		return nil
	}
	updated, err := client.AuthChallenge.Update().Where(
		authchallenge.PurposeEQ(authchallenge.PurposeRecoveryContactVerification),
		authchallenge.IDIn(tokenIDs...),
		authchallenge.StatusEQ(authchallenge.StatusPending),
	).SetStatus(authchallenge.StatusSuperseded).
		SetSupersededAt(now.UTC()).
		Save(ctx)
	if err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if updated != len(tokenIDs) {
		return fmt.Errorf("%s: verification token supersession fence failed", recoveryContactRepositoryName)
	}
	if err := cancelSecurityEmailEvents(ctx, client, tokenIDs,
		"identity.security_email.recovery_contact_verification.v1", now); err != nil {
		return err
	}
	return nil
}

func createRecoveryContactIssue(
	ctx context.Context,
	client *generate.Client,
	issue ports.RecoveryContactIssue,
) error {
	contact := issue.Contact
	if _, err := client.UserRecoveryContact.Create().
		SetID(contact.ID).
		SetUserID(contact.UserID).
		SetKind(userrecoverycontact.KindEmail).
		SetPurpose(userrecoverycontact.Purpose(contact.Purpose)).
		SetLookupHash(append([]byte(nil), issue.LookupHash...)).
		SetFingerprintHash(append([]byte(nil), issue.FingerprintHash...)).
		SetAddressCiphertext(append([]byte(nil), contact.AddressCiphertext...)).
		SetKeyID(contact.KeyID).
		SetStatus(userrecoverycontact.StatusPending).
		SetVersion(int64(contact.Version)).
		SetCreatedAt(issue.IssuedAt.UTC()).
		SetUpdatedAt(issue.IssuedAt.UTC()).
		Save(ctx); err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	if _, err := client.AuthChallenge.Create().
		SetID(issue.TokenID).
		SetPurpose(authchallenge.PurposeRecoveryContactVerification).
		SetContactID(contact.ID).
		SetContactVersion(int64(contact.Version)).
		SetHashKeyID(issue.Token.KeyID).
		SetTokenHash(append([]byte(nil), issue.Token.Hash...)).
		SetContactAction(authchallenge.ContactAction(contact.Purpose)).
		SetProofFormat(authchallenge.ProofFormat(issue.ProofFormat)).
		SetStatus(authchallenge.StatusPending).
		SetExpiresAt(issue.ExpiresAt.UTC()).
		SetCreatedAt(issue.IssuedAt.UTC()).
		SetUpdatedAt(issue.IssuedAt.UTC()).
		Save(ctx); err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	return nil
}

func createRecoveryCommandReceipt(
	ctx context.Context,
	client *generate.Client,
	command ports.RecoveryContactMutationCommand,
) error {
	payload, err := json.Marshal(recoveryCommandReceiptPayload{
		Kind: command.Kind, SessionID: command.SessionID,
	})
	if err != nil {
		return fmt.Errorf("%s: encode command receipt: %w", recoveryContactRepositoryName, err)
	}
	if _, err := createCommandReceipt(ctx, client, commandReceiptInput{
		id:                 command.ReceiptID,
		receiptType:        commandReceiptRecoveryContact,
		scopeType:          "user",
		scopeID:            command.UserID.String(),
		idempotencyKey:     command.IdempotencyKey,
		requestFingerprint: append([]byte(nil), command.RequestFingerprint...),
		resultPayload:      payload,
		expiresAt:          &command.ReceiptExpiresAt,
		createdAt:          command.Now,
		updatedAt:          command.Now,
	}); err != nil {
		return commonent.MapEntError(err, recoveryContactRepositoryName)
	}
	return nil
}

func validRecoveryMutationCommand(command ports.RecoveryContactMutationCommand) bool {
	if command.ReceiptID == uuid.Nil || command.UserID == uuid.Nil || command.SessionID == uuid.Nil ||
		command.IdempotencyKey == uuid.Nil || len(command.RequestFingerprint) != sha256.Size ||
		command.Now.IsZero() || command.RecentAfter.IsZero() || command.ReceiptExpiresAt.IsZero() ||
		command.RecentAfter.After(command.Now) || !command.ReceiptExpiresAt.After(command.Now) {
		return false
	}
	switch command.Kind {
	case ports.RecoveryContactCommandReplace, ports.RecoveryContactCommandResend,
		ports.RecoveryContactCommandCancelPending, ports.RecoveryContactCommandRemove:
		return true
	default:
		return false
	}
}

func validReplacementRecoveryIssue(
	issue ports.RecoveryContactIssue,
	userID uuid.UUID,
	version uint64,
) bool {
	contact := issue.Contact
	return contact.ID != uuid.Nil && contact.UserID == userID && contact.Kind == recoveryContactEmailKind &&
		contact.Purpose == entity.RecoveryContactPurposeReplacement &&
		contact.Status == entity.RecoveryContactStatusPending && contact.Version == version &&
		version <= math.MaxInt64 && len(contact.AddressCiphertext) > 1 &&
		len(contact.AddressCiphertext) <= maximumStoredContactCiphertextBytes &&
		validSecurityEmailText(contact.KeyID, 128) && len(issue.LookupHash) == sha256.Size &&
		len(issue.FingerprintHash) == sha256.Size && issue.TokenID != uuid.Nil &&
		validRecoveryContactProofFormat(issue.ProofFormat) &&
		validKeyedTokenHash(issue.Token) && !issue.IssuedAt.IsZero() &&
		issue.ExpiresAt.After(issue.IssuedAt) && contact.CreatedAt.Equal(issue.IssuedAt) &&
		contact.UpdatedAt.Equal(issue.IssuedAt)
}

func validRecoveryContactIssue(issue ports.RecoveryContactIssue) bool {
	contact := issue.Contact
	return contact.ID != uuid.Nil && contact.UserID != uuid.Nil &&
		contact.Kind == recoveryContactEmailKind &&
		contact.Purpose == entity.RecoveryContactPurposeRegistration &&
		contact.Status == entity.RecoveryContactStatusPending && contact.Version == 1 &&
		len(contact.AddressCiphertext) > 1 && len(contact.AddressCiphertext) <= maximumStoredContactCiphertextBytes &&
		validSecurityEmailText(contact.KeyID, 128) && len(issue.LookupHash) == 32 &&
		len(issue.FingerprintHash) == 32 && issue.TokenID != uuid.Nil &&
		validRecoveryContactProofFormat(issue.ProofFormat) &&
		validKeyedTokenHash(issue.Token) && !issue.IssuedAt.IsZero() &&
		issue.ExpiresAt.After(issue.IssuedAt) &&
		contact.CreatedAt.Equal(issue.IssuedAt) && contact.UpdatedAt.Equal(issue.IssuedAt)
}

func validRecoveryContactProofFormat(value entity.RecoveryContactProofFormat) bool {
	return value == entity.RecoveryContactProofFormatLink ||
		value == entity.RecoveryContactProofFormatEmailCode
}

func recoveryVerificationCandidatesPredicate(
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

var _ ports.RecoveryContactRepository = (*RecoveryContactRepository)(nil)
var _ ports.RecoveryContactOTPRepository = (*RecoveryContactRepository)(nil)
var _ ports.RecoveryContactManagementRepository = (*RecoveryContactRepository)(nil)
var _ ports.RecoveryContactMutationRepository = (*RecoveryContactRepository)(nil)
var _ ports.RecoveryContactStore = (*RecoveryContactRepository)(nil)
