package usecase

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/pquerna/otp"
	totplib "github.com/pquerna/otp/totp"
)

func TestTOTPEnrollmentIsSessionBoundAndRecoveryCanDisable(t *testing.T) {
	userID, firstSession, secondSession := uuid.New(), uuid.New(), uuid.New()
	clock := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	repository := &twoFactorRepositoryFake{}
	service := newTwoFactorTestService(t, repository, &twoFactorUserFake{user: &entity.User{
		ID: userID, Username: "alice", SecurityStatus: entity.UserSecurityStatusActive, SecurityVersion: 1,
	}}, &clock)

	first, err := service.SetupTOTP(context.Background(), userID, firstSession)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := service.SetupTOTP(context.Background(), userID, firstSession)
	if err != nil {
		t.Fatal(err)
	}
	if retry.SetupID != first.SetupID || retry.SetupKey != first.SetupKey || retry.QRDataURL != first.QRDataURL {
		t.Fatal("setup retry did not preserve the enrolled secret and QR")
	}
	if encrypted, ok := repository.credential.CredentialData["secret_ciphertext"].(string); !ok || encrypted == first.SetupKey || encrypted == "" {
		t.Fatal("pending TOTP secret was stored without encryption")
	}
	if _, err := service.SetupTOTP(context.Background(), userID, secondSession); !errors.Is(err, ErrTwoFactorConflict) {
		t.Fatalf("another session read pending enrollment: %v", err)
	}
	if _, err := service.ConfirmTOTP(context.Background(), uuid.New(), firstSession, first.SetupID, "000000"); !errors.Is(err, ErrTwoFactorRejected) {
		t.Fatalf("another user confirmed the pending enrollment: %v", err)
	}

	code := totpCode(t, first.SetupKey, clock)
	confirmed, err := service.ConfirmTOTP(context.Background(), userID, firstSession, first.SetupID, code)
	if err != nil {
		t.Fatal(err)
	}
	if !confirmed.Enabled || len(confirmed.RecoveryCodes) != 10 {
		t.Fatalf("confirmation did not activate factor and create ten one-time codes: %+v", confirmed)
	}
	state, err := readTOTPState(repository.credential)
	if err != nil || len(state.RecoveryCodeDigests) != 10 {
		t.Fatalf("recovery code digests were not stored with the credential: count=%d err=%v", len(state.RecoveryCodeDigests), err)
	}
	if _, err := service.ConfirmTOTP(context.Background(), userID, firstSession, first.SetupID, code); !errors.Is(err, ErrTwoFactorRejected) {
		t.Fatalf("confirmed setup was reusable: %v", err)
	}

	status, err := service.TOTPStatus(context.Background(), userID)
	if err != nil || !status.Enabled || status.RecoveryCodesRemaining != 10 {
		t.Fatalf("enabled factor status mismatch: status=%+v err=%v", status, err)
	}
	if err := service.DisableTOTP(context.Background(), userID, firstSession, "recovery_code", confirmed.RecoveryCodes[0]); err != nil {
		t.Fatal(err)
	}
	status, err = service.TOTPStatus(context.Background(), userID)
	if err != nil || status.Enabled || status.RecoveryCodesRemaining != 0 {
		t.Fatalf("disabled factor retained usable state: status=%+v err=%v", status, err)
	}
}

func TestLoginFingerprintDoesNotStorePassword(t *testing.T) {
	password := "correct horse battery staple"
	fingerprint, err := loginFingerprint(&dto.LoginRequest{
		Username: "alice", Password: password, PreSessionID: uuid.New(),
		IdempotencyKey: uuid.New(), UserAgent: "test-agent",
	})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(fingerprint, []byte(password)) {
		t.Fatal("login fingerprint contains the user's password")
	}
}

func TestTOTPSetupExpiresBeforeConfirmation(t *testing.T) {
	userID, sessionID := uuid.New(), uuid.New()
	clock := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	repository := &twoFactorRepositoryFake{}
	service := newTwoFactorTestService(t, repository, &twoFactorUserFake{user: &entity.User{
		ID: userID, Username: "alice", SecurityStatus: entity.UserSecurityStatusActive, SecurityVersion: 1,
	}}, &clock)

	setup, err := service.SetupTOTP(context.Background(), userID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(twoFactorSetupTTL + time.Second)
	if _, err := service.ConfirmTOTP(context.Background(), userID, sessionID, setup.SetupID, totpCode(t, setup.SetupKey, clock)); !errors.Is(err, ErrTwoFactorRejected) {
		t.Fatalf("expired enrollment was accepted: %v", err)
	}
	status, err := service.TOTPStatus(context.Background(), userID)
	if err != nil || status.Enabled {
		t.Fatalf("expired enrollment enabled MFA: status=%+v err=%v", status, err)
	}
}

func TestBeginLoginEstablishesSessionWhenTOTPIsNotEnabled(t *testing.T) {
	user := &entity.User{
		ID: uuid.New(), Username: "alice", SecurityStatus: entity.UserSecurityStatusActive, SecurityVersion: 1,
	}
	service := newTwoFactorTestService(t, &twoFactorRepositoryFake{}, &twoFactorUserFake{user: user}, new(time.Time))
	issued := entity.SessionCredentials{SessionID: uuid.New(), AccessToken: "access", RefreshToken: "refresh"}
	tokens := &twoFactorTokenFake{credentials: issued}
	service.tokens = tokens
	command := ports.SessionEstablishment{
		Purpose: entity.SessionIssuancePasswordLogin, PreSessionID: uuid.New(),
		IdempotencyKey: uuid.New(), User: user, RequestFingerprint: []byte(`{"username":"alice"}`),
	}

	challenge, credentials, err := service.BeginLogin(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	if challenge != nil || credentials.SessionID != issued.SessionID || tokens.establishCalls != 1 {
		t.Fatalf("login without TOTP did not issue a session: challenge=%+v credentials=%+v calls=%d", challenge, credentials, tokens.establishCalls)
	}
}

func TestBeginOAuthLoginCreatesChallengeBeforeSessionIssuance(t *testing.T) {
	userID, setupSessionID := uuid.New(), uuid.New()
	clock := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	user := &entity.User{
		ID: userID, Username: "alice", SecurityStatus: entity.UserSecurityStatusActive, SecurityVersion: 1,
	}
	repository := &twoFactorRepositoryFake{}
	service := newTwoFactorTestService(t, repository, &twoFactorUserFake{user: user}, &clock)
	setup, err := service.SetupTOTP(context.Background(), userID, setupSessionID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmTOTP(
		context.Background(), userID, setupSessionID, setup.SetupID, totpCode(t, setup.SetupKey, clock),
	); err != nil {
		t.Fatal(err)
	}
	tokens := &twoFactorTokenFake{credentials: entity.SessionCredentials{SessionID: uuid.New()}}
	service.tokens = tokens
	ticketID := uuid.New()
	command := ports.SessionEstablishment{
		Purpose: entity.SessionIssuanceOAuthLogin, RequestOrTicketID: ticketID,
		PreSessionID: uuid.New(), IdempotencyKey: uuid.New(), User: user,
		RequestFingerprint: []byte("oauth-login-command"),
	}

	challenge, credentials, err := service.BeginLogin(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	if challenge == nil || credentials.SessionID != uuid.Nil || tokens.establishCalls != 0 {
		t.Fatalf("OAuth first factor issued a session before MFA: challenge=%+v credentials=%+v calls=%d", challenge, credentials, tokens.establishCalls)
	}
	stored := repository.challenges[challenge.ChallengeID]
	if stored == nil || stored.Purpose != entity.SessionIssuanceOAuthLogin ||
		stored.RequestOrTicketID == nil || *stored.RequestOrTicketID != ticketID ||
		stored.PreSessionID != command.PreSessionID {
		t.Fatalf("OAuth challenge is not bound to its ticket and pre-session: %+v", stored)
	}
}

func TestMFAChallengeConsumesOneFreshTOTPStep(t *testing.T) {
	userID, sessionID := uuid.New(), uuid.New()
	clock := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	user := &entity.User{
		ID: userID, Username: "alice", SecurityStatus: entity.UserSecurityStatusActive, SecurityVersion: 1,
	}
	repository := &twoFactorRepositoryFake{}
	service := newTwoFactorTestService(t, repository, &twoFactorUserFake{user: user}, &clock)
	setup, err := service.SetupTOTP(context.Background(), userID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmTOTP(
		context.Background(), userID, sessionID, setup.SetupID, totpCode(t, setup.SetupKey, clock),
	); err != nil {
		t.Fatal(err)
	}

	issued := entity.SessionCredentials{SessionID: uuid.New(), AccessToken: "access", RefreshToken: "refresh"}
	tokens := &twoFactorTokenFake{credentials: issued}
	service.tokens = tokens
	clock = clock.Add(30 * time.Second)
	command := ports.SessionEstablishment{
		Purpose:      entity.SessionIssuancePasswordLogin,
		PreSessionID: uuid.New(), IdempotencyKey: uuid.New(), User: user,
		RequestFingerprint: []byte("password-login-command"), UserAgent: "test-agent",
	}
	challenge, credentials, err := service.BeginLogin(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	if challenge == nil || credentials.SessionID != uuid.Nil || tokens.establishCalls != 0 {
		t.Fatalf("first factor issued a session before MFA: challenge=%+v credentials=%+v calls=%d", challenge, credentials, tokens.establishCalls)
	}
	retry, _, err := service.BeginLogin(context.Background(), command)
	if err != nil || retry == nil || retry.ChallengeID != challenge.ChallengeID {
		t.Fatalf("retry did not reuse the same challenge: challenge=%+v retry=%+v err=%v", challenge, retry, err)
	}

	code := totpCode(t, setup.SetupKey, clock)
	if _, err := service.CompleteLogin(context.Background(), &dto.CompleteMFAChallengeRequest{
		ChallengeID: challenge.ChallengeID, PreSessionID: uuid.New(), Method: twoFactorMethodTOTP, Code: code,
	}); !errors.Is(err, ErrTwoFactorRejected) {
		t.Fatalf("challenge accepted another browser pre-session: %v", err)
	}
	completed, err := service.CompleteLogin(context.Background(), &dto.CompleteMFAChallengeRequest{
		ChallengeID: challenge.ChallengeID, PreSessionID: command.PreSessionID,
		Method: twoFactorMethodTOTP, Code: code,
	})
	if err != nil || completed.SessionID != issued.SessionID || tokens.establishCalls != 1 {
		t.Fatalf("valid MFA proof did not establish one session: credentials=%+v calls=%d err=%v", completed, tokens.establishCalls, err)
	}
	recovered, err := service.CompleteLogin(context.Background(), &dto.CompleteMFAChallengeRequest{
		ChallengeID: challenge.ChallengeID, PreSessionID: command.PreSessionID,
		Method: twoFactorMethodTOTP, Code: code,
	})
	if err != nil || recovered.SessionID != issued.SessionID || tokens.establishCalls != 1 || tokens.recoverCalls != 1 {
		t.Fatalf("completed MFA retry did not recover the original session: credentials=%+v establish=%d recover=%d err=%v", recovered, tokens.establishCalls, tokens.recoverCalls, err)
	}

	clock = clock.Add(30 * time.Second)
	nextCommand := command
	nextCommand.PreSessionID, nextCommand.IdempotencyKey = uuid.New(), uuid.New()
	secondChallenge, _, err := service.BeginLogin(context.Background(), nextCommand)
	if err != nil || secondChallenge == nil {
		t.Fatalf("could not create next challenge: challenge=%+v err=%v", secondChallenge, err)
	}
	if _, err := service.CompleteLogin(context.Background(), &dto.CompleteMFAChallengeRequest{
		ChallengeID: secondChallenge.ChallengeID, PreSessionID: nextCommand.PreSessionID,
		Method: twoFactorMethodTOTP, Code: code,
	}); !errors.Is(err, ErrTwoFactorRejected) {
		t.Fatalf("TOTP time step was replayed across challenges: %v", err)
	}
}

func TestMFARecoveryCodeCanBeUsedOnlyOnce(t *testing.T) {
	userID, sessionID := uuid.New(), uuid.New()
	clock := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	user := &entity.User{
		ID: userID, Username: "alice", SecurityStatus: entity.UserSecurityStatusActive, SecurityVersion: 1,
	}
	repository := &twoFactorRepositoryFake{}
	service := newTwoFactorTestService(t, repository, &twoFactorUserFake{user: user}, &clock)
	setup, err := service.SetupTOTP(context.Background(), userID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	confirmed, err := service.ConfirmTOTP(
		context.Background(), userID, sessionID, setup.SetupID, totpCode(t, setup.SetupKey, clock),
	)
	if err != nil {
		t.Fatal(err)
	}
	service.tokens = &twoFactorTokenFake{credentials: entity.SessionCredentials{SessionID: uuid.New()}}

	command := ports.SessionEstablishment{
		Purpose:      entity.SessionIssuancePasswordLogin,
		PreSessionID: uuid.New(), IdempotencyKey: uuid.New(), User: user,
		RequestFingerprint: []byte("password-login-command"),
	}
	challenge, _, err := service.BeginLogin(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CompleteLogin(context.Background(), &dto.CompleteMFAChallengeRequest{
		ChallengeID: challenge.ChallengeID, PreSessionID: command.PreSessionID,
		Method: twoFactorMethodRecovery, Code: confirmed.RecoveryCodes[0],
	}); err != nil {
		t.Fatalf("fresh recovery code did not complete login: %v", err)
	}
	status, err := service.TOTPStatus(context.Background(), userID)
	if err != nil || status.RecoveryCodesRemaining != 9 {
		t.Fatalf("recovery code use was not reflected: status=%+v err=%v", status, err)
	}

	command.PreSessionID, command.IdempotencyKey = uuid.New(), uuid.New()
	second, _, err := service.BeginLogin(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.CompleteLogin(context.Background(), &dto.CompleteMFAChallengeRequest{
		ChallengeID: second.ChallengeID, PreSessionID: command.PreSessionID,
		Method: twoFactorMethodRecovery, Code: confirmed.RecoveryCodes[0],
	}); !errors.Is(err, ErrTwoFactorRejected) {
		t.Fatalf("recovery code was accepted twice: %v", err)
	}
}

func newTwoFactorTestService(
	t *testing.T,
	repository *twoFactorRepositoryFake,
	users *twoFactorUserFake,
	clock *time.Time,
) *TwoFactorService {
	t.Helper()
	protector, err := NewTOTPSecretProtector(TOTPSecretProtectorConfig{
		ActiveKeyID: "test-v1", Keys: map[string][]byte{"test-v1": bytes.Repeat([]byte{9}, 32)},
	})
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewTwoFactorService(repository, users, nil, twoFactorTxFake{}, twoFactorJournalFake{}, protector, TwoFactorConfig{
		Clock:  func() time.Time { return clock.UTC() },
		Random: rand.Reader,
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func totpCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	code, err := totplib.GenerateCodeCustom(secret, at, totplib.ValidateOpts{
		Period: 30, Skew: 0, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return code
}

type twoFactorTxFake struct{}

func (twoFactorTxFake) DoInTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type twoFactorJournalFake struct{}

func (twoFactorJournalFake) Append(context.Context, entity.SecurityMutation) error { return nil }

type twoFactorTokenFake struct {
	ports.TokenLifecycle
	credentials    entity.SessionCredentials
	establishCalls int
	recoverCalls   int
}

func (tokens *twoFactorTokenFake) Establish(context.Context, ports.SessionEstablishment) (entity.SessionCredentials, error) {
	tokens.establishCalls++
	return tokens.credentials, nil
}

func (tokens *twoFactorTokenFake) RecoverEstablishment(
	context.Context,
	ports.SessionEstablishment,
) (entity.SessionCredentials, bool, error) {
	tokens.recoverCalls++
	return tokens.credentials, true, nil
}

type twoFactorUserFake struct{ user *entity.User }

func (repository *twoFactorUserFake) Get(_ context.Context, id uuid.UUID) (*entity.User, error) {
	if repository.user == nil || repository.user.ID != id {
		return nil, errors.New("user not found")
	}
	copy := *repository.user
	return &copy, nil
}

type twoFactorRepositoryFake struct {
	credential *entity.Credential
	challenges map[uuid.UUID]*entity.MFAChallenge
}

func (repository *twoFactorRepositoryFake) GetCredentialForUser(_ context.Context, userID uuid.UUID) (*entity.Credential, error) {
	if repository.credential == nil || repository.credential.UserID != userID {
		return nil, nil
	}
	return cloneCredential(repository.credential), nil
}

func (repository *twoFactorRepositoryFake) CreateCredential(_ context.Context, value *entity.Credential) (bool, error) {
	if repository.credential != nil {
		return false, ErrTwoFactorConflict
	}
	repository.credential = cloneCredential(value)
	return true, nil
}

func (repository *twoFactorRepositoryFake) UpdateCredentialCAS(_ context.Context, value *entity.Credential, expected int64) error {
	if repository.credential == nil || repository.credential.Version != expected {
		return ErrTwoFactorConflict
	}
	repository.credential = cloneCredential(value)
	return nil
}

func (repository *twoFactorRepositoryFake) FindChallenge(_ context.Context, selector ports.MFAChallengeSelector) (*entity.MFAChallenge, error) {
	for _, challenge := range repository.challenges {
		if challenge.UserID == selector.UserID && challenge.Purpose == selector.Purpose &&
			challenge.RequestOrTicketID == nil && challenge.PreSessionID == selector.PreSessionID &&
			challenge.IdempotencyKey == selector.IdempotencyKey {
			copy := *challenge
			return &copy, nil
		}
	}
	return nil, nil
}

func (repository *twoFactorRepositoryFake) GetChallenge(_ context.Context, id uuid.UUID, _ bool) (*entity.MFAChallenge, error) {
	if repository.challenges == nil || repository.challenges[id] == nil {
		return nil, nil
	}
	copy := *repository.challenges[id]
	return &copy, nil
}

func (repository *twoFactorRepositoryFake) CreateChallenge(_ context.Context, value *entity.MFAChallenge) (bool, error) {
	if repository.challenges == nil {
		repository.challenges = make(map[uuid.UUID]*entity.MFAChallenge)
	}
	copy := *value
	repository.challenges[value.ID] = &copy
	return true, nil
}

func (repository *twoFactorRepositoryFake) ConsumeChallenge(_ context.Context, id uuid.UUID, at time.Time) (bool, error) {
	challenge := repository.challenges[id]
	if challenge == nil || challenge.ConsumedAt != nil || !challenge.ExpiresAt.After(at) {
		return false, nil
	}
	challenge.ConsumedAt = &at
	return true, nil
}

func (*twoFactorRepositoryFake) RecordFailedAttempt(context.Context, uuid.UUID, time.Time) (bool, error) {
	return true, nil
}

func (repository *twoFactorRepositoryFake) InvalidateChallenges(_ context.Context, userID, credentialID uuid.UUID, at time.Time) error {
	for _, challenge := range repository.challenges {
		if challenge.UserID == userID && challenge.CredentialID == credentialID && challenge.ConsumedAt == nil {
			challenge.ConsumedAt = &at
		}
	}
	return nil
}

func (*twoFactorRepositoryFake) RequireRecentReauthentication(context.Context, uuid.UUID, uuid.UUID, time.Time) error {
	return nil
}

func cloneCredential(value *entity.Credential) *entity.Credential {
	if value == nil {
		return nil
	}
	copy := *value
	copy.CredentialData = make(map[string]interface{}, len(value.CredentialData))
	for key, item := range value.CredentialData {
		copy.CredentialData[key] = item
	}
	return &copy
}
