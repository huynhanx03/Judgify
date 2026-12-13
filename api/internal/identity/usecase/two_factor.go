package usecase

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	"github.com/huynhanx03/go-common/pkg/common/tx"
	commonTotp "github.com/huynhanx03/go-common/pkg/security/totp"

	"github.com/huynhanx03/judgify/internal/constant"
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	twoFactorCredentialType = "totp"
	twoFactorMethodTOTP     = "totp"
	twoFactorMethodRecovery = "recovery_code"
	twoFactorSetupTTL       = 10 * time.Minute
	twoFactorChallengeTTL   = 5 * time.Minute
	twoFactorRecentTTL      = 10 * time.Minute
	twoFactorRecoveryCount  = 10
	twoFactorRecoveryBytes  = 16
	twoFactorMaxFingerprint = 16 << 10
)

var (
	ErrInvalidTwoFactor  = errors.New("identity: invalid two-factor configuration")
	ErrTwoFactorConflict = errors.New("identity: two-factor state conflict")
	ErrTwoFactorRejected = errors.New("identity: two-factor proof rejected")
)

type TwoFactorConfig struct {
	SetupTTL      time.Duration
	ChallengeTTL  time.Duration
	RecentAuthTTL time.Duration
	Clock         func() time.Time
	Random        io.Reader
}

type twoFactorUserReader interface {
	Get(context.Context, uuid.UUID) (*entity.User, error)
}

type TwoFactorService struct {
	repository ports.TwoFactorRepository
	users      twoFactorUserReader
	tokens     ports.TokenLifecycle
	tx         tx.Manager
	journal    ports.SecurityMutationJournal
	protector  *TOTPSecretProtector
	config     TwoFactorConfig
}

type totpCredentialState struct {
	SchemaVersion       int       `json:"schema_version"`
	Generation          uint64    `json:"generation"`
	Enabled             bool      `json:"enabled"`
	RecoveryCodeDigests []string  `json:"recovery_code_digests,omitempty"`
	SecretCiphertext    []byte    `json:"secret_ciphertext,omitempty"`
	SecretKeyID         string    `json:"secret_key_id,omitempty"`
	LastAcceptedStep    int64     `json:"last_accepted_step,omitempty"`
	SetupID             uuid.UUID `json:"setup_id,omitempty"`
	SetupSessionID      uuid.UUID `json:"setup_session_id,omitempty"`
	SetupGeneration     uint64    `json:"setup_generation,omitempty"`
	SetupExpiresAt      time.Time `json:"setup_expires_at,omitempty"`
}

func NewTwoFactorService(
	repository ports.TwoFactorRepository,
	users twoFactorUserReader,
	tokens ports.TokenLifecycle,
	txManager tx.Manager,
	journal ports.SecurityMutationJournal,
	protector *TOTPSecretProtector,
	config TwoFactorConfig,
) (*TwoFactorService, error) {
	if config.Clock == nil {
		config.Clock = time.Now
	}
	if config.Random == nil {
		config.Random = defaultCryptoRandom()
	}
	if config.SetupTTL == 0 {
		config.SetupTTL = twoFactorSetupTTL
	}
	if config.ChallengeTTL == 0 {
		config.ChallengeTTL = twoFactorChallengeTTL
	}
	if config.RecentAuthTTL == 0 {
		config.RecentAuthTTL = twoFactorRecentTTL
	}
	if isNilTokenDependency(repository) || isNilTokenDependency(users) ||
		isNilTokenDependency(txManager) || isNilTokenDependency(journal) || protector == nil ||
		config.Clock == nil || config.Random == nil || config.SetupTTL <= 0 ||
		config.SetupTTL > time.Hour || config.ChallengeTTL <= 0 ||
		config.ChallengeTTL > 30*time.Minute || config.RecentAuthTTL <= 0 ||
		config.RecentAuthTTL > time.Hour {
		return nil, ErrInvalidTwoFactor
	}
	return &TwoFactorService{
		repository: repository, users: users, tokens: tokens,
		tx: txManager, journal: journal, protector: protector, config: config,
	}, nil
}

func (service *TwoFactorService) SetupTOTP(
	ctx context.Context,
	userID, sessionID uuid.UUID,
) (*dto.TOTPSetupResponse, error) {
	if service == nil || ctx == nil || ctx.Err() != nil || userID == uuid.Nil || sessionID == uuid.Nil {
		return nil, invalidTwoFactorOperation()
	}
	user, err := service.users.Get(ctx, userID)
	if err != nil || !activeTwoFactorUser(user, userID) {
		return nil, twoFactorRejected(err)
	}
	now := service.config.Clock().UTC()
	var result *dto.TOTPSetupResponse
	err = service.tx.DoInTx(ctx, func(txctx context.Context) error {
		credential, err := service.repository.GetCredentialForUser(txctx, userID)
		if err != nil {
			return err
		}
		if err := service.repository.RequireRecentReauthentication(
			txctx, userID, sessionID, now.Add(-service.config.RecentAuthTTL),
		); err != nil {
			return err
		}
		newCredential := credential == nil
		if credential == nil {
			credentialID, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			credential = &entity.Credential{
				ID: credentialID, UserID: userID, Type: twoFactorCredentialType,
				Version: 1, Active: true,
			}
		} else if credential.UserID != userID || credential.Type != twoFactorCredentialType || credential.Version < 1 {
			return ErrInvalidTwoFactor
		}
		state, err := readTOTPState(credential)
		if err != nil {
			return err
		}
		if state.Enabled && credential.Active {
			return twoFactorConflict("authenticator is already enabled")
		}
		if state.SetupID != uuid.Nil && state.SetupExpiresAt.After(now) {
			if state.SetupSessionID != sessionID {
				return twoFactorConflict("authenticator setup belongs to another session")
			}
			secret, openErr := service.protector.Open(userID, credential.ID, state.SecretKeyID, state.SecretCiphertext)
			if openErr != nil {
				return twoFactorInternal("open pending TOTP secret", openErr)
			}
			result, err = setupResponse(user.Username, state.SetupID, state.SetupExpiresAt, secret)
			return err
		}

		enrollment, err := commonTotp.NewEnrollment("Judgify", user.Username)
		if err != nil {
			return twoFactorInternal("generate TOTP enrollment", err)
		}
		ciphertext, keyID, err := service.protector.Seal(userID, credential.ID, enrollment.Secret)
		if err != nil {
			return twoFactorInternal("protect TOTP secret", err)
		}
		setupID, err := uuid.NewV7()
		if err != nil {
			return twoFactorInternal("prepare TOTP setup", err)
		}
		state.SchemaVersion = 1
		state.Enabled = false
		state.SecretCiphertext, state.SecretKeyID = ciphertext, keyID
		state.SetupID, state.SetupSessionID = setupID, sessionID
		state.SetupGeneration = state.Generation + 1
		state.SetupExpiresAt = now.Add(service.config.SetupTTL)
		credential.CredentialData, err = writeTOTPState(state)
		if err != nil {
			return err
		}
		if newCredential {
			credential.Active = true
			created, createErr := service.repository.CreateCredential(txctx, credential)
			if createErr != nil {
				return createErr
			}
			if !created {
				current, readErr := service.repository.GetCredentialForUser(txctx, userID)
				if readErr != nil {
					return readErr
				}
				if current == nil || !current.Active {
					return twoFactorConflict("authenticator setup changed concurrently")
				}
				currentState, stateErr := readTOTPState(current)
				if stateErr != nil {
					return stateErr
				}
				if currentState.Enabled || currentState.SetupSessionID != sessionID ||
					currentState.SetupID == uuid.Nil || !currentState.SetupExpiresAt.After(now) {
					return twoFactorConflict("authenticator setup belongs to another session")
				}
				currentSecret, openErr := service.protector.Open(
					userID, current.ID, currentState.SecretKeyID, currentState.SecretCiphertext,
				)
				if openErr != nil {
					return twoFactorInternal("open pending TOTP secret", openErr)
				}
				result, err = setupResponse(user.Username, currentState.SetupID, currentState.SetupExpiresAt, currentSecret)
				return err
			}
		} else {
			expectedVersion := credential.Version
			credential.Version++
			credential.Active = true
			if err = service.repository.UpdateCredentialCAS(txctx, credential, expectedVersion); err != nil {
				return err
			}
		}
		result, err = setupResponse(user.Username, setupID, state.SetupExpiresAt, enrollment.Secret)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrTwoFactorConflict) || errors.Is(err, ports.ErrCredentialConflict) {
			return nil, twoFactorConflict("authenticator setup changed concurrently")
		}
		return nil, err
	}
	return result, nil
}

func (service *TwoFactorService) ConfirmTOTP(
	ctx context.Context,
	userID, sessionID, setupID uuid.UUID,
	code string,
) (*dto.TOTPConfirmResponse, error) {
	if service == nil || ctx == nil || ctx.Err() != nil || userID == uuid.Nil ||
		sessionID == uuid.Nil || setupID == uuid.Nil || code == "" {
		return nil, invalidTwoFactorOperation()
	}
	now := service.config.Clock().UTC()
	var result *dto.TOTPConfirmResponse
	err := service.tx.DoInTx(ctx, func(txctx context.Context) error {
		credential, err := service.repository.GetCredentialForUser(txctx, userID)
		if err != nil {
			return err
		}
		if err := service.repository.RequireRecentReauthentication(
			txctx, userID, sessionID, now.Add(-service.config.RecentAuthTTL),
		); err != nil {
			return err
		}
		if credential == nil || !credential.Active || credential.UserID != userID || credential.Type != twoFactorCredentialType {
			return twoFactorRejected(nil)
		}
		state, err := readTOTPState(credential)
		if err != nil {
			return err
		}
		if state.Enabled || state.SetupID != setupID || state.SetupSessionID != sessionID || !state.SetupExpiresAt.After(now) {
			return twoFactorRejected(nil)
		}
		secret, err := service.protector.Open(userID, credential.ID, state.SecretKeyID, state.SecretCiphertext)
		if err != nil {
			return twoFactorInternal("open pending TOTP secret", err)
		}
		matchedStep, valid := commonTotp.Verify(secret, code, now)
		if !valid {
			return twoFactorRejected(nil)
		}
		step := matchedStep.Unix() / 30
		if step <= state.LastAcceptedStep {
			return twoFactorRejected(nil)
		}
		recoveryCodes, recoveryDigests, err := service.newRecoveryCodes()
		if err != nil {
			return twoFactorInternal("generate recovery codes", err)
		}
		state.Generation = state.SetupGeneration
		state.Enabled = true
		state.RecoveryCodeDigests = recoveryDigests
		state.LastAcceptedStep = step
		state.SetupID, state.SetupSessionID, state.SetupGeneration = uuid.Nil, uuid.Nil, 0
		state.SetupExpiresAt = time.Time{}
		credential.CredentialData, err = writeTOTPState(state)
		if err != nil {
			return err
		}
		expectedVersion := credential.Version
		credential.Version++
		if err := service.repository.UpdateCredentialCAS(txctx, credential, expectedVersion); err != nil {
			return err
		}
		mutationID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if err := service.journal.Append(txctx, entity.SecurityMutation{
			ID: mutationID, Kind: entity.SecurityMutationTOTPEnabled,
			UserID: userID, SessionID: &sessionID, Version: state.Generation,
			OccurredAt: now,
		}); err != nil {
			return err
		}
		result = &dto.TOTPConfirmResponse{Enabled: true, RecoveryCodes: recoveryCodes}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrTwoFactorRejected) {
			return nil, err
		}
		if errors.Is(err, ports.ErrCredentialConflict) || errors.Is(err, ErrTwoFactorConflict) {
			return nil, twoFactorConflict("authenticator setup changed concurrently")
		}
		return nil, err
	}
	return result, nil
}

func (service *TwoFactorService) DisableTOTP(
	ctx context.Context,
	userID, sessionID uuid.UUID,
	method, code string,
) error {
	if service == nil || ctx == nil || ctx.Err() != nil || userID == uuid.Nil || sessionID == uuid.Nil || code == "" {
		return invalidTwoFactorOperation()
	}
	if method != twoFactorMethodTOTP && method != twoFactorMethodRecovery {
		return twoFactorRejected(nil)
	}
	now := service.config.Clock().UTC()
	return service.tx.DoInTx(ctx, func(txctx context.Context) error {
		credential, err := service.repository.GetCredentialForUser(txctx, userID)
		if err != nil {
			return err
		}
		if err := service.repository.RequireRecentReauthentication(
			txctx, userID, sessionID, now.Add(-service.config.RecentAuthTTL),
		); err != nil {
			return err
		}
		if credential == nil || !credential.Active || credential.UserID != userID || credential.Type != twoFactorCredentialType {
			return twoFactorRejected(nil)
		}
		state, err := readTOTPState(credential)
		if err != nil {
			return err
		}
		if !state.Enabled || state.Generation == 0 {
			return twoFactorRejected(nil)
		}
		switch method {
		case twoFactorMethodTOTP:
			secret, openErr := service.protector.Open(userID, credential.ID, state.SecretKeyID, state.SecretCiphertext)
			if openErr != nil {
				return twoFactorInternal("open TOTP secret", openErr)
			}
			matchedStep, valid := commonTotp.Verify(secret, code, now)
			if !valid || matchedStep.Unix()/30 <= state.LastAcceptedStep {
				return twoFactorRejected(nil)
			}
		case twoFactorMethodRecovery:
			digest, valid := recoveryCodeDigest(code)
			if !valid {
				return twoFactorRejected(nil)
			}
			if !consumeRecoveryDigest(&state, digest) {
				return twoFactorRejected(nil)
			}
		}
		if err := service.repository.InvalidateChallenges(txctx, userID, credential.ID, now); err != nil {
			return err
		}
		state.Enabled = false
		state.RecoveryCodeDigests = nil
		state.SecretCiphertext, state.SecretKeyID = nil, ""
		state.LastAcceptedStep = 0
		state.SetupID, state.SetupSessionID, state.SetupGeneration = uuid.Nil, uuid.Nil, 0
		state.SetupExpiresAt = time.Time{}
		credential.CredentialData, err = writeTOTPState(state)
		if err != nil {
			return err
		}
		expectedVersion := credential.Version
		credential.Version++
		credential.Active = false
		if err := service.repository.UpdateCredentialCAS(txctx, credential, expectedVersion); err != nil {
			return err
		}
		mutationID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		return service.journal.Append(txctx, entity.SecurityMutation{
			ID: mutationID, Kind: entity.SecurityMutationTOTPDisabled,
			UserID: userID, SessionID: &sessionID, Version: state.Generation,
			OccurredAt: now,
		})
	})
}

func (service *TwoFactorService) TOTPStatus(
	ctx context.Context,
	userID uuid.UUID,
) (*dto.TOTPStatusResponse, error) {
	if service == nil || ctx == nil || ctx.Err() != nil || userID == uuid.Nil {
		return nil, invalidTwoFactorOperation()
	}
	credential, err := service.repository.GetCredentialForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if credential == nil || !credential.Active || credential.Type != twoFactorCredentialType {
		return &dto.TOTPStatusResponse{}, nil
	}
	state, err := readTOTPState(credential)
	if err != nil {
		return nil, err
	}
	if !state.Enabled {
		return &dto.TOTPStatusResponse{}, nil
	}
	return &dto.TOTPStatusResponse{Enabled: true, RecoveryCodesRemaining: len(state.RecoveryCodeDigests)}, nil
}

func (service *TwoFactorService) BeginLogin(
	ctx context.Context,
	command ports.SessionEstablishment,
) (*dto.MFAChallengeResponse, entity.SessionCredentials, error) {
	if service == nil || ctx == nil || ctx.Err() != nil || service.tokens == nil || !validTwoFactorEstablishment(command) {
		return nil, entity.SessionCredentials{}, invalidTwoFactorOperation()
	}
	now := service.config.Clock().UTC()
	var result *dto.MFAChallengeResponse
	var credentials entity.SessionCredentials
	err := service.tx.DoInTx(ctx, func(txctx context.Context) error {
		credential, err := service.repository.GetCredentialForUser(txctx, command.User.ID)
		if err != nil {
			return err
		}
		lockedUser, err := service.users.Get(txctx, command.User.ID)
		if err != nil || !activeTwoFactorUser(lockedUser, command.User.ID) ||
			lockedUser.SecurityVersion != command.User.SecurityVersion {
			return twoFactorRejected(err)
		}
		command.User = lockedUser
		if credential == nil || !credential.Active {
			credentials, err = service.tokens.Establish(txctx, command)
			return err
		}
		state, err := readTOTPState(credential)
		if err != nil {
			return err
		}
		if !state.Enabled {
			credentials, err = service.tokens.Establish(txctx, command)
			return err
		}
		if state.Generation == 0 || len(state.SecretCiphertext) == 0 || state.SecretKeyID == "" {
			return ErrInvalidTwoFactor
		}
		selector := mfaChallengeSelector(command)
		challenge, err := service.repository.FindChallenge(txctx, selector)
		if err != nil {
			return err
		}
		if challenge != nil {
			if !bytesEqual(challenge.RequestFingerprint, command.RequestFingerprint) ||
				challenge.UserID != command.User.ID || challenge.CredentialGeneration != state.Generation ||
				challenge.CredentialID != credential.ID ||
				challenge.UserSecurityVersion != command.User.SecurityVersion {
				return twoFactorConflict("login command conflicts with an existing MFA challenge")
			}
			if !challenge.ExpiresAt.After(now) {
				return twoFactorRejected(nil)
			}
			if challenge.ConsumedAt != nil {
				credentials, err = recoverTwoFactorEstablishment(txctx, service.tokens, command)
				return err
			}
			result = &dto.MFAChallengeResponse{ChallengeID: challenge.ID, ExpiresAt: challenge.ExpiresAt}
			return nil
		}
		challengeID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		challenge = &entity.MFAChallenge{
			ID: challengeID, UserID: command.User.ID, CredentialID: credential.ID,
			CredentialGeneration: state.Generation, UserSecurityVersion: command.User.SecurityVersion,
			Purpose: command.Purpose, PreSessionID: command.PreSessionID,
			IdempotencyKey:     command.IdempotencyKey,
			RequestFingerprint: append([]byte(nil), command.RequestFingerprint...),
			UserAgent:          command.UserAgent, IPHash: append([]byte(nil), command.IPHash...),
			ExpiresAt: now.Add(service.config.ChallengeTTL),
		}
		if command.RequestOrTicketID != uuid.Nil {
			id := command.RequestOrTicketID
			challenge.RequestOrTicketID = &id
		}
		created, createErr := service.repository.CreateChallenge(txctx, challenge)
		if createErr != nil {
			return createErr
		}
		if !created {
			// A concurrent first-factor retry may have inserted the same command.
			existing, readErr := service.repository.FindChallenge(txctx, selector)
			if readErr != nil {
				return readErr
			}
			if existing != nil && bytesEqual(existing.RequestFingerprint, command.RequestFingerprint) &&
				existing.UserID == command.User.ID && existing.CredentialID == credential.ID &&
				existing.CredentialGeneration == state.Generation &&
				existing.UserSecurityVersion == command.User.SecurityVersion {
				if !existing.ExpiresAt.After(now) {
					return twoFactorRejected(nil)
				}
				if existing.ConsumedAt != nil {
					credentials, err = recoverTwoFactorEstablishment(txctx, service.tokens, command)
					return err
				}
				result = &dto.MFAChallengeResponse{ChallengeID: existing.ID, ExpiresAt: existing.ExpiresAt}
				return nil
			}
			return twoFactorConflict("login challenge changed concurrently")
		}
		result = &dto.MFAChallengeResponse{ChallengeID: challenge.ID, ExpiresAt: challenge.ExpiresAt}
		return nil
	})
	if err != nil {
		return nil, entity.SessionCredentials{}, err
	}
	return result, credentials, nil
}

func (service *TwoFactorService) FindLoginChallenge(
	ctx context.Context,
	selector ports.MFAChallengeSelector,
	fingerprint []byte,
) (*dto.MFAChallengeResponse, bool, error) {
	if service == nil || ctx == nil || ctx.Err() != nil || selector.IdempotencyKey == uuid.Nil ||
		selector.PreSessionID == uuid.Nil || selector.UserID == uuid.Nil && selector.RequestOrTicketID == uuid.Nil ||
		len(fingerprint) == 0 || len(fingerprint) > twoFactorMaxFingerprint {
		return nil, false, invalidTwoFactorOperation()
	}
	challenge, err := service.repository.FindChallenge(ctx, selector)
	if err != nil || challenge == nil {
		return nil, false, err
	}
	if !bytesEqual(challenge.RequestFingerprint, fingerprint) || challenge.ConsumedAt != nil ||
		!challenge.ExpiresAt.After(service.config.Clock().UTC()) {
		return nil, false, twoFactorRejected(nil)
	}
	return &dto.MFAChallengeResponse{ChallengeID: challenge.ID, ExpiresAt: challenge.ExpiresAt}, true, nil
}

func (service *TwoFactorService) CompleteLogin(
	ctx context.Context,
	request *dto.CompleteMFAChallengeRequest,
) (entity.SessionCredentials, error) {
	if service == nil || ctx == nil || ctx.Err() != nil || request == nil ||
		request.ChallengeID == uuid.Nil || request.PreSessionID == uuid.Nil ||
		request.Code == "" || service.tokens == nil {
		return entity.SessionCredentials{}, invalidTwoFactorOperation()
	}
	if request.Method != twoFactorMethodTOTP && request.Method != twoFactorMethodRecovery {
		return entity.SessionCredentials{}, twoFactorRejected(nil)
	}
	now := service.config.Clock().UTC()
	var credentials entity.SessionCredentials
	proofRejected := false
	err := service.tx.DoInTx(ctx, func(txctx context.Context) error {
		initial, err := service.repository.GetChallenge(txctx, request.ChallengeID, false)
		if err != nil || initial == nil {
			return twoFactorRejected(err)
		}
		credential, err := service.repository.GetCredentialForUser(txctx, initial.UserID)
		if err != nil {
			return err
		}
		challenge, err := service.repository.GetChallenge(txctx, request.ChallengeID, true)
		if err != nil || challenge == nil || challenge.UserID != initial.UserID || challenge.CredentialID != initial.CredentialID {
			return twoFactorRejected(err)
		}
		if !challenge.ExpiresAt.After(now) || challenge.PreSessionID != request.PreSessionID {
			return twoFactorRejected(nil)
		}
		if credential == nil || !credential.Active || credential.ID != challenge.CredentialID || credential.UserID != challenge.UserID {
			return twoFactorRejected(nil)
		}
		state, err := readTOTPState(credential)
		if err != nil {
			return err
		}
		if !state.Enabled || state.Generation != challenge.CredentialGeneration {
			return twoFactorRejected(nil)
		}
		user, err := service.users.Get(txctx, challenge.UserID)
		if err != nil || !activeTwoFactorUser(user, challenge.UserID) || user.SecurityVersion != challenge.UserSecurityVersion {
			return twoFactorRejected(err)
		}
		command := sessionEstablishmentFromChallenge(challenge, user)
		if challenge.ConsumedAt != nil {
			// Challenge consumption and session issuance commit together. Recover
			// the exact receipt so a retry cannot create a second session.
			credentials, err = recoverTwoFactorEstablishment(txctx, service.tokens, command)
			return err
		}
		rejectProof := func() error {
			if _, attemptErr := service.repository.RecordFailedAttempt(txctx, challenge.ID, now); attemptErr != nil {
				return attemptErr
			}
			proofRejected = true
			return nil
		}
		switch request.Method {
		case twoFactorMethodTOTP:
			secret, openErr := service.protector.Open(user.ID, credential.ID, state.SecretKeyID, state.SecretCiphertext)
			if openErr != nil {
				return twoFactorInternal("open TOTP secret", openErr)
			}
			matchedStep, valid := commonTotp.Verify(secret, request.Code, now)
			step := matchedStep.Unix() / 30
			if !valid || step <= state.LastAcceptedStep {
				return rejectProof()
			}
			state.LastAcceptedStep = step
			credential.CredentialData, err = writeTOTPState(state)
			if err != nil {
				return err
			}
			expectedVersion := credential.Version
			credential.Version++
			if err := service.repository.UpdateCredentialCAS(txctx, credential, expectedVersion); err != nil {
				return err
			}
		case twoFactorMethodRecovery:
			digest, valid := recoveryCodeDigest(request.Code)
			if !valid {
				return rejectProof()
			}
			if !consumeRecoveryDigest(&state, digest) {
				return rejectProof()
			}
			credential.CredentialData, err = writeTOTPState(state)
			if err != nil {
				return err
			}
			expectedVersion := credential.Version
			credential.Version++
			if err := service.repository.UpdateCredentialCAS(txctx, credential, expectedVersion); err != nil {
				return err
			}
		}
		consumed, err := service.repository.ConsumeChallenge(txctx, challenge.ID, now)
		if err != nil {
			return err
		}
		if !consumed {
			return twoFactorRejected(nil)
		}
		credentials, err = service.tokens.Establish(txctx, command)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrTwoFactorRejected) {
			return entity.SessionCredentials{}, err
		}
		if errors.Is(err, ports.ErrCredentialConflict) || errors.Is(err, ErrTwoFactorConflict) {
			return entity.SessionCredentials{}, twoFactorRejected(err)
		}
		return entity.SessionCredentials{}, err
	}
	if proofRejected {
		return entity.SessionCredentials{}, twoFactorRejected(nil)
	}
	return credentials, nil
}

func sessionEstablishmentFromChallenge(
	challenge *entity.MFAChallenge,
	user *entity.User,
) ports.SessionEstablishment {
	var requestOrTicketID uuid.UUID
	if challenge.RequestOrTicketID != nil {
		requestOrTicketID = *challenge.RequestOrTicketID
	}
	return ports.SessionEstablishment{
		Purpose: challenge.Purpose, RequestOrTicketID: requestOrTicketID,
		PreSessionID: challenge.PreSessionID, IdempotencyKey: challenge.IdempotencyKey,
		User: user, RequestFingerprint: append([]byte(nil), challenge.RequestFingerprint...),
		UserAgent: challenge.UserAgent, IPHash: append([]byte(nil), challenge.IPHash...),
	}
}

func recoverTwoFactorEstablishment(
	ctx context.Context,
	tokens ports.TokenLifecycle,
	command ports.SessionEstablishment,
) (entity.SessionCredentials, error) {
	recovery, ok := tokens.(ports.SessionIssuanceRecovery)
	if !ok {
		return entity.SessionCredentials{}, ErrInvalidTokenLifecycle
	}
	credentials, found, err := recovery.RecoverEstablishment(ctx, command)
	if err != nil {
		return entity.SessionCredentials{}, err
	}
	if !found || credentials.SessionID == uuid.Nil {
		return entity.SessionCredentials{}, twoFactorRejected(nil)
	}
	return credentials, nil
}

func (service *TwoFactorService) newRecoveryCodes() ([]string, []string, error) {
	codes := make([]string, 0, twoFactorRecoveryCount)
	digests := make([]string, 0, twoFactorRecoveryCount)
	for range twoFactorRecoveryCount {
		var raw [twoFactorRecoveryBytes]byte
		if _, err := io.ReadFull(service.config.Random, raw[:]); err != nil {
			return nil, nil, err
		}
		plain := strings.ToUpper(hex.EncodeToString(raw[:]))
		code := plain[:8] + "-" + plain[8:16] + "-" + plain[16:24] + "-" + plain[24:]
		digest := sha256.Sum256(raw[:])
		codes = append(codes, code)
		digests = append(digests, hex.EncodeToString(digest[:]))
	}
	return codes, digests, nil
}

func consumeRecoveryDigest(state *totpCredentialState, digest []byte) bool {
	if state == nil || len(digest) != sha256.Size {
		return false
	}
	wanted := hex.EncodeToString(digest)
	matched := -1
	for index, stored := range state.RecoveryCodeDigests {
		if len(stored) == len(wanted) && subtle.ConstantTimeCompare([]byte(stored), []byte(wanted)) == 1 {
			matched = index
		}
	}
	if matched < 0 {
		return false
	}
	state.RecoveryCodeDigests = append(state.RecoveryCodeDigests[:matched], state.RecoveryCodeDigests[matched+1:]...)
	return true
}

func recoveryCodeDigest(code string) ([]byte, bool) {
	compact := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	if len(compact) != twoFactorRecoveryBytes*2 {
		return nil, false
	}
	decoded, err := hex.DecodeString(compact)
	if err != nil || len(decoded) != twoFactorRecoveryBytes {
		return nil, false
	}
	digest := sha256.Sum256(decoded)
	return digest[:], true
}

func readTOTPState(credential *entity.Credential) (totpCredentialState, error) {
	state := totpCredentialState{SchemaVersion: 1}
	if credential == nil || credential.CredentialData == nil {
		return state, nil
	}
	data, err := json.Marshal(credential.CredentialData)
	if err != nil {
		return totpCredentialState{}, fmt.Errorf("decode TOTP credential state: %w", err)
	}
	if err := json.Unmarshal(data, &state); err != nil || state.SchemaVersion != 1 {
		return totpCredentialState{}, ErrInvalidTwoFactor
	}
	return state, nil
}

func writeTOTPState(state totpCredentialState) (map[string]interface{}, error) {
	state.SchemaVersion = 1
	data, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("encode TOTP credential state: %w", err)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("encode TOTP credential state: %w", err)
	}
	return result, nil
}

func setupResponse(username string, setupID uuid.UUID, expiresAt time.Time, secret string) (*dto.TOTPSetupResponse, error) {
	enrollment, err := commonTotp.RenderEnrollment("Judgify", username, secret)
	if err != nil {
		return nil, twoFactorInternal("render TOTP enrollment", err)
	}
	return &dto.TOTPSetupResponse{
		SetupID: setupID, QRDataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(enrollment.QRPNG),
		SetupKey: enrollment.Secret, ExpiresAt: expiresAt.UTC(),
	}, nil
}

func mfaChallengeSelector(command ports.SessionEstablishment) ports.MFAChallengeSelector {
	return ports.MFAChallengeSelector{
		UserID: command.User.ID, Purpose: command.Purpose,
		RequestOrTicketID: command.RequestOrTicketID,
		PreSessionID:      command.PreSessionID, IdempotencyKey: command.IdempotencyKey,
	}
}

func validTwoFactorEstablishment(command ports.SessionEstablishment) bool {
	if command.User == nil || command.User.ID == uuid.Nil || command.User.SecurityVersion == 0 ||
		command.PreSessionID == uuid.Nil || command.IdempotencyKey == uuid.Nil ||
		len(command.RequestFingerprint) == 0 || len(command.RequestFingerprint) > twoFactorMaxFingerprint ||
		len(command.IPHash) != 0 && len(command.IPHash) != 32 || len(command.UserAgent) > 512 {
		return false
	}
	switch command.Purpose {
	case entity.SessionIssuancePasswordLogin:
		return command.RequestOrTicketID == uuid.Nil
	case entity.SessionIssuanceOAuthLogin:
		return command.RequestOrTicketID != uuid.Nil
	default:
		return false
	}
}

func activeTwoFactorUser(user *entity.User, userID uuid.UUID) bool {
	return user != nil && user.ID == userID && user.SecurityStatus == entity.UserSecurityStatusActive && user.SecurityVersion > 0
}

func bytesEqual(left, right []byte) bool {
	return len(left) == len(right) && subtle.ConstantTimeCompare(left, right) == 1
}

func invalidTwoFactorOperation() error {
	return apperr.New(apperr.CodeInternalServer, "two-factor service unavailable", ErrInvalidTwoFactor)
}

func twoFactorRejected(cause error) error {
	return apperr.New(apperr.CodeUnauthorized, constant.MsgInvalidAuth, errors.Join(ErrTwoFactorRejected, cause))
}

func twoFactorConflict(message string) error {
	return apperr.New(apperr.CodeConflict, message, ErrTwoFactorConflict)
}

func twoFactorInternal(operation string, cause error) error {
	return apperr.New(apperr.CodeInternalServer, "two-factor service unavailable", fmt.Errorf("%s: %w", operation, cause))
}
