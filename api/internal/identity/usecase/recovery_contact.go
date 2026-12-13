package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/go-common/pkg/common/tx"
	commonpassword "github.com/huynhanx03/go-common/pkg/security/password"
	"github.com/huynhanx03/judgify/internal/platform/logging"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/huynhanx03/judgify/internal/constant"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	defaultRecoveryVerificationTTL         = 24 * time.Hour
	maximumRecoveryVerificationTTL         = 7 * 24 * time.Hour
	defaultRecoveryVerificationTokenSize   = 256
	defaultRecoveryReauthenticationTTL     = 10 * time.Minute
	maximumRecoveryReauthenticationTTL     = time.Hour
	defaultRecoveryResendCooldown          = ports.MinimumSecurityEmailResendCooldown
	maximumRecoveryResendCooldown          = time.Hour
	defaultRecoveryCommandReceiptTTL       = 7 * 24 * time.Hour
	maximumRecoveryCommandReceiptTTL       = 30 * 24 * time.Hour
	defaultRecoveryReplacementDailyLimit   = 3
	defaultRecoveryVerificationHourlyLimit = 5
	defaultRecoveryVerificationDailyLimit  = 10
)

var ErrInvalidRecoveryContactLifecycle = errors.New("identity: invalid recovery contact lifecycle")

type RecoveryContactConfig struct {
	VerificationTTL         time.Duration
	ReauthenticationTTL     time.Duration
	ResendCooldown          time.Duration
	CommandReceiptTTL       time.Duration
	ReplacementDailyLimit   int
	VerificationHourlyLimit int
	VerificationDailyLimit  int
	MaximumTokenBytes       int
	Clock                   func() time.Time
}

// RecoveryContactService coordinates cryptography and protected persistence.
// Recipient/token plaintext exists only long enough to seal the delivery
// payload and never enters a repository command or log field.
type RecoveryContactService struct {
	repository     ports.RecoveryContactStore
	scheduler      ports.SecurityEmailScheduler
	payloadCodec   *SecurityEmailPayloadCodec
	protector      *RecoveryContactProtector
	tx             tx.Manager
	journal        ports.SecurityMutationJournal
	credentials    ports.CredentialRepository
	sessions       ports.RecoveryContactSessionRepository
	config         RecoveryContactConfig
	passwordHasher *commonpassword.Hasher
}

func NewRecoveryContactService(
	repository ports.RecoveryContactStore,
	scheduler ports.SecurityEmailScheduler,
	payloadCodec *SecurityEmailPayloadCodec,
	protector *RecoveryContactProtector,
	txManager tx.Manager,
	journal ports.SecurityMutationJournal,
	config RecoveryContactConfig,
) (*RecoveryContactService, error) {
	if config.VerificationTTL == 0 {
		config.VerificationTTL = defaultRecoveryVerificationTTL
	}
	if config.MaximumTokenBytes == 0 {
		config.MaximumTokenBytes = defaultRecoveryVerificationTokenSize
	}
	if config.ReauthenticationTTL == 0 {
		config.ReauthenticationTTL = defaultRecoveryReauthenticationTTL
	}
	if config.ResendCooldown == 0 {
		config.ResendCooldown = defaultRecoveryResendCooldown
	}
	if config.CommandReceiptTTL == 0 {
		config.CommandReceiptTTL = defaultRecoveryCommandReceiptTTL
	}
	if config.ReplacementDailyLimit == 0 {
		config.ReplacementDailyLimit = defaultRecoveryReplacementDailyLimit
	}
	if config.VerificationHourlyLimit == 0 {
		config.VerificationHourlyLimit = defaultRecoveryVerificationHourlyLimit
	}
	if config.VerificationDailyLimit == 0 {
		config.VerificationDailyLimit = defaultRecoveryVerificationDailyLimit
	}
	if config.Clock == nil {
		config.Clock = time.Now
	}
	if isNilTokenDependency(repository) || isNilTokenDependency(scheduler) ||
		payloadCodec == nil || protector == nil || isNilTokenDependency(txManager) ||
		isNilTokenDependency(journal) ||
		config.VerificationTTL <= 0 || config.VerificationTTL > maximumRecoveryVerificationTTL ||
		config.ReauthenticationTTL <= 0 || config.ReauthenticationTTL > maximumRecoveryReauthenticationTTL ||
		config.ResendCooldown < ports.MinimumSecurityEmailResendCooldown ||
		config.ResendCooldown > maximumRecoveryResendCooldown ||
		config.CommandReceiptTTL <= 0 || config.CommandReceiptTTL > maximumRecoveryCommandReceiptTTL ||
		config.ReplacementDailyLimit < 1 || config.ReplacementDailyLimit > 100 ||
		config.VerificationHourlyLimit < 1 || config.VerificationHourlyLimit > 100 ||
		config.VerificationDailyLimit < config.VerificationHourlyLimit || config.VerificationDailyLimit > 1000 ||
		config.MaximumTokenBytes < 64 || config.MaximumTokenBytes > 4096 || config.Clock == nil {
		return nil, ErrInvalidRecoveryContactLifecycle
	}
	defaultHasher, _ := commonpassword.New(commonpassword.DefaultPassword())
	service := &RecoveryContactService{
		repository: repository, scheduler: scheduler, payloadCodec: payloadCodec,
		protector: protector, tx: txManager, journal: journal, config: config,
		passwordHasher: defaultHasher,
	}
	return service, nil
}

func (service *RecoveryContactService) verifyPassword(ctx context.Context, hash, pw string) error {
	if service.passwordHasher == nil {
		return ErrInvalidRecoveryContactLifecycle
	}
	result, err := service.passwordHasher.Verify(ctx, hash, []byte(pw))
	if err != nil {
		return err
	}
	if !result.Valid {
		return bcrypt.ErrMismatchedHashAndPassword
	}
	return nil
}

// PrepareRegistration performs every pure/cryptographic operation before the
// account transaction starts. The returned plan contains protected material
// only and can be persisted without hashing, randomness or provider I/O.
func (service *RecoveryContactService) PrepareRegistration(
	userID uuid.UUID,
	recoveryEmail string,
) (*ports.PreparedRecoveryContactRegistration, error) {
	return service.prepareContactVerification(
		userID,
		recoveryEmail,
		entity.RecoveryContactPurposeRegistration,
		1,
		entity.RecoveryContactProofFormatLink,
	)
}

func (service *RecoveryContactService) PrepareOAuthVerifiedContact(
	userID, identityID uuid.UUID,
	email string,
	emailVerified bool,
) (*ports.PreparedOAuthRecoveryContact, error) {
	if !emailVerified || strings.TrimSpace(email) == "" {
		return nil, nil
	}
	if service == nil || userID == uuid.Nil || identityID == uuid.Nil {
		return nil, recoveryContactInternal("prepare oauth recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	normalized, err := NormalizeRecoveryEmail(email, defaultMaximumRecoveryEmailBytes)
	if err != nil {
		return nil, recoveryContactInternal("normalize oauth recovery contact", err)
	}
	contactID, err := uuid.NewV7()
	if err != nil {
		return nil, recoveryContactInternal("generate oauth recovery contact identifier", err)
	}
	now := service.config.Clock().UTC()
	metadata := RecoveryContactMetadata{UserID: userID, ContactID: contactID, Kind: recoveryContactKindEmail, Version: 1}
	ciphertext, keyID, err := service.protector.Protect(metadata, normalized)
	if err != nil {
		return nil, recoveryContactInternal("protect oauth recovery contact", err)
	}
	lookupHash, fingerprintHash, hashKeyID, err := service.protector.ActiveHashes(normalized)
	if err != nil || hashKeyID != keyID {
		if err == nil {
			err = ErrInvalidRecoveryContactLifecycle
		}
		return nil, recoveryContactInternal("index oauth recovery contact", err)
	}
	verifiedAt := now
	identityIDCopy := identityID
	return &ports.PreparedOAuthRecoveryContact{
		Contact: entity.RecoveryContact{
			ID: contactID, UserID: userID, Kind: recoveryContactKindEmail,
			Purpose: entity.RecoveryContactPurposeOAuthLink,
			Status:  entity.RecoveryContactStatusVerified, Version: 1,
			AddressCiphertext: ciphertext, KeyID: keyID, VerifiedAt: &verifiedAt,
			SourceFederatedIdentityID: &identityIDCopy, CreatedAt: now, UpdatedAt: now,
		},
		LookupHash: lookupHash, FingerprintHash: fingerprintHash,
	}, nil
}

func (service *RecoveryContactService) PersistOAuthVerifiedContact(
	ctx context.Context,
	prepared *ports.PreparedOAuthRecoveryContact,
) error {
	if service == nil || ctx == nil || ctx.Err() != nil || prepared == nil {
		return recoveryContactInternal("persist oauth recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	store, ok := service.repository.(ports.OAuthRecoveryContactStore)
	if !ok {
		return recoveryContactInternal("persist oauth recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	_, err := store.CreateOAuthVerifiedIfAbsent(ctx, *prepared)
	if err != nil {
		return recoveryContactInternal("persist oauth recovery contact", err)
	}
	return nil
}

func (service *RecoveryContactService) RevokeOAuthRecoveryContact(
	ctx context.Context,
	userID, identityID uuid.UUID,
	at time.Time,
) error {
	if service == nil || ctx == nil || ctx.Err() != nil || userID == uuid.Nil || identityID == uuid.Nil || at.IsZero() {
		return recoveryContactInternal("revoke oauth recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	store, ok := service.repository.(ports.OAuthRecoveryContactStore)
	if !ok {
		return recoveryContactInternal("revoke oauth recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	return store.RevokeOAuthVerified(ctx, userID, identityID, at)
}

func (service *RecoveryContactService) prepareContactVerification(
	userID uuid.UUID,
	recoveryEmail string,
	purpose entity.RecoveryContactPurpose,
	version uint64,
	proofFormat entity.RecoveryContactProofFormat,
) (*ports.PreparedRecoveryContactRegistration, error) {
	if service == nil || userID == uuid.Nil || version == 0 ||
		(purpose != entity.RecoveryContactPurposeRegistration &&
			purpose != entity.RecoveryContactPurposeReplacement) ||
		(proofFormat != entity.RecoveryContactProofFormatLink &&
			proofFormat != entity.RecoveryContactProofFormatEmailCode) {
		return nil, recoveryContactInternal("prepare registration recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	normalized, err := NormalizeRecoveryEmail(recoveryEmail, defaultMaximumRecoveryEmailBytes)
	if err != nil {
		return nil, apperr.New(apperr.CodeBadRequest, constant.MsgInvalidRecoveryEmail, err)
	}
	contactID, err := uuid.NewV7()
	if err != nil {
		return nil, recoveryContactInternal("generate recovery contact identifier", err)
	}
	tokenID, err := uuid.NewV7()
	if err != nil {
		return nil, recoveryContactInternal("generate verification identifier", err)
	}
	deliveryID, err := uuid.NewV7()
	if err != nil {
		return nil, recoveryContactInternal("generate verification delivery identifier", err)
	}
	metadata := RecoveryContactMetadata{
		UserID: userID, ContactID: contactID, Kind: recoveryContactKindEmail, Version: version,
	}
	addressCiphertext, contactKeyID, err := service.protector.Protect(metadata, normalized)
	if err != nil {
		return nil, recoveryContactInternal("protect recovery contact", err)
	}
	lookupHash, fingerprintHash, hashKeyID, err := service.protector.ActiveHashes(normalized)
	if err != nil {
		return nil, recoveryContactInternal("index recovery contact", err)
	}
	if hashKeyID != contactKeyID {
		return nil, recoveryContactInternal("protect recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	var proof string
	var tokenHash entity.KeyedTokenHash
	if proofFormat == entity.RecoveryContactProofFormatEmailCode {
		proof, tokenHash, err = service.protector.NewVerificationCode(tokenID)
	} else {
		proof, tokenHash, err = service.protector.NewVerificationToken()
	}
	if err != nil {
		return nil, recoveryContactInternal("generate verification proof", err)
	}
	now := service.config.Clock().UTC()
	expiresAt := now.Add(service.config.VerificationTTL)
	providerIdempotencyKey := securityEmailProviderIdempotencyKey(deliveryID)
	deliveryKind := ports.SecurityEmailKindRecoveryContactVerification
	payloadMetadata := SecurityEmailPayloadMetadata{
		DeliveryID: deliveryID, ChallengeID: tokenID,
		Kind:                   deliveryKind,
		ProviderIdempotencyKey: providerIdempotencyKey,
		ExpiresAt:              expiresAt,
	}
	deliveryMessage := ports.RecoveryContactVerificationDeliveryMessage{
		Recipient: normalized, ExpiresAt: expiresAt,
		ProviderIdempotencyKey: providerIdempotencyKey,
	}
	if proofFormat == entity.RecoveryContactProofFormatEmailCode {
		deliveryMessage.ChallengeID = tokenID
		deliveryMessage.Code = proof
	} else {
		deliveryMessage.Token = proof
	}
	payload, err := service.payloadCodec.EncodeRecoveryContactVerification(
		payloadMetadata,
		deliveryMessage,
	)
	if err != nil {
		return nil, recoveryContactInternal("encode verification delivery", err)
	}
	issue := ports.RecoveryContactIssue{
		Contact: entity.RecoveryContact{
			ID: contactID, UserID: userID, Kind: recoveryContactKindEmail,
			Purpose: purpose,
			Status:  entity.RecoveryContactStatusPending, Version: version,
			AddressCiphertext: addressCiphertext, KeyID: contactKeyID,
			CreatedAt: now, UpdatedAt: now,
		},
		LookupHash: lookupHash, FingerprintHash: fingerprintHash,
		TokenID: tokenID, Token: tokenHash, ProofFormat: proofFormat, IssuedAt: now, ExpiresAt: expiresAt,
	}
	prepared := &ports.PreparedRecoveryContactRegistration{
		Issue: issue,
		Delivery: ports.SecurityEmailDeliveryIntent{
			ID: deliveryID, Kind: deliveryKind,
			ChallengeID: tokenID, ProviderIdempotencyKey: providerIdempotencyKey,
			Payload:          payload,
			PayloadExpiresAt: expiresAt, AvailableAt: now,
		},
	}
	return prepared, nil
}

// PersistRegistration joins the caller's account transaction. Repositories
// independently require that physical transaction, preventing partial state if
// a caller bypasses the intended orchestration.
func (service *RecoveryContactService) PersistRegistration(
	ctx context.Context,
	prepared *ports.PreparedRecoveryContactRegistration,
) error {
	return service.persistPreparedContact(
		ctx,
		prepared,
		entity.RecoveryContactPurposeRegistration,
	)
}

func (service *RecoveryContactService) persistPreparedContact(
	ctx context.Context,
	prepared *ports.PreparedRecoveryContactRegistration,
	purpose entity.RecoveryContactPurpose,
) error {
	if service == nil || ctx == nil || ctx.Err() != nil ||
		!validPreparedRecoveryContact(prepared, purpose) {
		return recoveryContactInternal("persist prepared recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	issue := cloneRecoveryContactIssueForPersistence(prepared.Issue)
	delivery := cloneSecurityEmailIntentForPersistence(prepared.Delivery)
	if err := service.repository.CreatePending(ctx, issue); err != nil {
		return recoveryContactInternal("persist prepared recovery contact", err)
	}
	if err := service.scheduler.Enqueue(ctx, delivery); err != nil {
		return recoveryContactInternal("persist verification delivery", err)
	}
	logger.FromContext(ctx).Debug(
		"recovery contact staged",
		zap.String("user_id", issue.Contact.UserID.String()),
		zap.String("contact_id", issue.Contact.ID.String()),
		zap.String("verification_id", issue.TokenID.String()),
		zap.String("purpose", string(purpose)),
	)
	return nil
}

func validPreparedRecoveryContact(
	prepared *ports.PreparedRecoveryContactRegistration,
	purpose entity.RecoveryContactPurpose,
) bool {
	if prepared == nil {
		return false
	}
	issue := prepared.Issue
	delivery := prepared.Delivery
	expectedKind := ports.SecurityEmailKindRecoveryContactVerification
	return purpose == entity.RecoveryContactPurposeRegistration &&
		issue.Contact.ID != uuid.Nil && issue.Contact.UserID != uuid.Nil &&
		issue.Contact.Kind == recoveryContactKindEmail &&
		issue.Contact.Purpose == purpose &&
		issue.Contact.Status == entity.RecoveryContactStatusPending && issue.Contact.Version == 1 &&
		len(issue.Contact.AddressCiphertext) > 1 && issue.Contact.KeyID != "" &&
		len(issue.LookupHash) == 32 && len(issue.FingerprintHash) == 32 &&
		issue.TokenID != uuid.Nil && issue.Token.KeyID != "" && len(issue.Token.Hash) == 32 &&
		validRecoveryContactProofFormat(issue.ProofFormat) &&
		!issue.IssuedAt.IsZero() && issue.ExpiresAt.After(issue.IssuedAt) &&
		delivery.ID != uuid.Nil && delivery.Kind == expectedKind &&
		delivery.ChallengeID == issue.TokenID &&
		delivery.ProviderIdempotencyKey == securityEmailProviderIdempotencyKey(delivery.ID) &&
		len(delivery.Payload) > 1 &&
		delivery.PayloadExpiresAt.Equal(issue.ExpiresAt) && delivery.AvailableAt.Equal(issue.IssuedAt)
}

func cloneRecoveryContactIssueForPersistence(source ports.RecoveryContactIssue) ports.RecoveryContactIssue {
	result := source
	result.Contact.AddressCiphertext = append([]byte(nil), source.Contact.AddressCiphertext...)
	result.LookupHash = append([]byte(nil), source.LookupHash...)
	result.FingerprintHash = append([]byte(nil), source.FingerprintHash...)
	result.Token.Hash = append([]byte(nil), source.Token.Hash...)
	return result
}

func cloneSecurityEmailIntentForPersistence(
	source ports.SecurityEmailDeliveryIntent,
) ports.SecurityEmailDeliveryIntent {
	result := source
	result.Payload = append([]byte(nil), source.Payload...)
	return result
}

func (service *RecoveryContactService) Verify(
	ctx context.Context,
	rawToken string,
) (*entity.RecoveryContactVerificationResult, error) {
	if service == nil || ctx == nil || ctx.Err() != nil {
		return nil, recoveryContactInternal("verify recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	candidates, err := service.protector.VerificationTokenCandidates(
		rawToken,
		service.config.MaximumTokenBytes,
	)
	if err != nil {
		return nil, rejectedRecoveryContact(err)
	}
	now := service.config.Clock().UTC()
	return service.applyVerification(ctx, now, func(transactionContext context.Context) (
		*entity.RecoveryContactVerificationResult, bool, error,
	) {
		result, verifyErr := service.repository.VerifyIssued(transactionContext, candidates, now)
		return result, false, verifyErr
	})
}

func (service *RecoveryContactService) VerifyCode(
	ctx context.Context,
	challengeID uuid.UUID,
	code string,
) (*entity.RecoveryContactVerificationResult, error) {
	if service == nil || ctx == nil || ctx.Err() != nil || challengeID == uuid.Nil {
		return nil, recoveryContactInternal("verify recovery contact code", ErrInvalidRecoveryContactLifecycle)
	}
	repository, ok := service.repository.(ports.RecoveryContactOTPRepository)
	if !ok {
		return nil, recoveryContactInternal("initialize recovery contact code repository", ErrInvalidRecoveryContactLifecycle)
	}
	now := service.config.Clock().UTC()
	return service.applyVerification(ctx, now, func(transactionContext context.Context) (
		*entity.RecoveryContactVerificationResult, bool, error,
	) {
		proof, err := repository.VerificationCodeProof(transactionContext, challengeID, now)
		if err != nil {
			return nil, false, err
		}
		if !service.protector.VerifyVerificationCode(challengeID, code, proof) {
			if _, err := repository.RecordVerificationCodeFailure(transactionContext, challengeID, now); err != nil {
				return nil, false, err
			}
			return nil, true, nil
		}
		result, err := repository.VerifyIssuedCode(transactionContext, challengeID, proof, now)
		return result, false, err
	})
}

func (service *RecoveryContactService) applyVerification(
	ctx context.Context,
	now time.Time,
	verify func(context.Context) (*entity.RecoveryContactVerificationResult, bool, error),
) (*entity.RecoveryContactVerificationResult, error) {
	if verify == nil {
		return nil, recoveryContactInternal("verify recovery contact", ErrInvalidRecoveryContactLifecycle)
	}
	mutationID, err := uuid.NewV7()
	if err != nil {
		return nil, recoveryContactInternal("generate verification journal identifier", err)
	}
	var result *entity.RecoveryContactVerificationResult
	var rejected bool
	err = service.tx.DoInTx(ctx, func(transactionContext context.Context) error {
		var verifyErr error
		result, rejected, verifyErr = verify(transactionContext)
		if verifyErr != nil || rejected {
			return verifyErr
		}
		if result == nil || result.UserID == uuid.Nil || result.ContactID == uuid.Nil ||
			result.Version == 0 ||
			(result.Purpose != entity.RecoveryContactPurposeRegistration &&
				result.Purpose != entity.RecoveryContactPurposeReplacement) {
			return ErrInvalidRecoveryContactLifecycle
		}
		contactID := result.ContactID
		return service.journal.Append(transactionContext, entity.SecurityMutation{
			ID: mutationID, Kind: entity.SecurityMutationRecoveryContactVerified,
			UserID: result.UserID, ContactID: &contactID, Version: result.Version,
			OccurredAt: now,
		})
	})
	if err != nil {
		if errors.Is(err, ports.ErrRecoveryContactRejected) {
			return nil, rejectedRecoveryContact(err)
		}
		if transactionWasCommitted(err) {
			return nil, err
		}
		return nil, recoveryContactInternal("consume recovery contact verification", err)
	}
	if rejected {
		return nil, rejectedRecoveryContact(ports.ErrRecoveryContactRejected)
	}
	logger.FromContext(ctx).Info(
		"recovery contact verified",
		zap.String("user_id", result.UserID.String()),
		zap.String("contact_id", result.ContactID.String()),
		zap.String("purpose", string(result.Purpose)),
		zap.Uint64("version", result.Version),
	)
	copy := *result
	return &copy, nil
}

func rejectedRecoveryContact(cause error) error {
	return apperr.New(
		apperr.CodeBadRequest,
		constant.MsgInvalidRecoveryVerification,
		errors.Join(ports.ErrRecoveryContactRejected, cause),
	)
}

func recoveryContactInternal(operation string, cause error) error {
	return apperr.New(
		apperr.CodeInternalServer,
		"authentication service unavailable",
		fmt.Errorf("%s: %w", operation, cause),
	)
}

var _ ports.RecoveryContactLifecycle = (*RecoveryContactService)(nil)
var _ ports.RecoveryContactApplication = (*RecoveryContactService)(nil)
