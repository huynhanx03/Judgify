//go:build integration

package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	commonotp "github.com/huynhanx03/go-common/pkg/security/otp"
	"github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/testutil/dbtest"
)

func TestPostgresTwoFactorRepositoryPersistsSingleUseState(t *testing.T) {
	dsn := dbtest.RequireDatabaseURL(t)
	database, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(8)

	client := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	t.Cleanup(func() { _ = client.Close() })
	wrapper := ent.WrapClient(client, zap.NewNop())
	repository := NewTwoFactorRepository(wrapper)
	unitOfWork := wrapper.UnitOfWork()
	ctx := context.Background()
	userID, credentialID, challengeID := uuid.New(), uuid.New(), uuid.New()
	preSessionID, idempotencyKey := uuid.New(), uuid.New()
	username := "mfa-" + userID.String()
	_, err = database.ExecContext(ctx,
		`INSERT INTO users (id, username) VALUES ($1, $2)`,
		userID, username,
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = database.ExecContext(ctx, `DELETE FROM auth_challenges WHERE user_id = $1`, userID)
		_, _ = database.ExecContext(ctx, `DELETE FROM credentials WHERE user_id = $1`, userID)
		_, _ = database.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})

	credential := &entity.Credential{
		ID: credentialID, UserID: userID, Type: "totp", Version: 1, Active: true,
		CredentialData: map[string]interface{}{"schema_version": float64(1), "enabled": false},
	}
	challenge := &entity.MFAChallenge{
		ID: challengeID, UserID: userID, CredentialID: credentialID,
		CredentialGeneration: 1, UserSecurityVersion: 1,
		Purpose:      entity.SessionIssuancePasswordLogin,
		PreSessionID: preSessionID, IdempotencyKey: idempotencyKey,
		RequestFingerprint: []byte("bounded-login-command"), UserAgent: "integration-test",
		IPHash:    make([]byte, 32),
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	}
	err = unitOfWork.Within(ctx, func(txCtx context.Context) error {
		before, err := repository.GetCredentialForUser(txCtx, userID)
		if err != nil || before != nil {
			return fmt.Errorf("expected no enrollment before insert: credential=%v err=%w", before, err)
		}
		created, err := repository.CreateCredential(txCtx, credential)
		if err != nil || !created {
			return fmt.Errorf("create TOTP credential: created=%t err=%w", created, err)
		}
		if created, err := repository.CreateChallenge(txCtx, challenge); err != nil || !created {
			return fmt.Errorf("create login challenge: created=%t err=%w", created, err)
		}
		return nil
	})
	require.NoError(t, err)

	stored, err := repository.GetCredentialForUser(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, credentialID, stored.ID)
	storedChallenge, err := repository.GetChallenge(ctx, challengeID, false)
	require.NoError(t, err)
	require.Equal(t, challenge.RequestFingerprint, storedChallenge.RequestFingerprint)

	now := time.Now().UTC()
	err = unitOfWork.Within(ctx, func(txCtx context.Context) error {
		consumed, err := repository.ConsumeChallenge(txCtx, challengeID, now)
		if err != nil || !consumed {
			return fmt.Errorf("consume challenge: consumed=%t err=%w", consumed, err)
		}
		return nil
	})
	require.NoError(t, err)
	err = unitOfWork.Within(ctx, func(txCtx context.Context) error {
		challengeConsumed, err := repository.ConsumeChallenge(txCtx, challengeID, now)
		if err != nil || challengeConsumed {
			return errors.Join(err, errors.New("challenge was consumed more than once"))
		}
		return nil
	})
	require.NoError(t, err)
	storedChallenge, err = repository.GetChallenge(ctx, challengeID, false)
	require.NoError(t, err)
	require.NotNil(t, storedChallenge.ConsumedAt)
}

func TestPostgresPasswordResetCodeIsBoundAndConsumedOnce(t *testing.T) {
	dsn := dbtest.RequireDatabaseURL(t)
	database, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(8)

	client := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	t.Cleanup(func() { _ = client.Close() })
	wrapper := ent.WrapClient(client, zap.NewNop())
	repository := NewPasswordResetRepository(wrapper).(interface {
		ports.PasswordResetRepository
		ports.PasswordResetOTPRepository
	})
	unitOfWork := wrapper.UnitOfWork()
	ctx := context.Background()
	userID, contactID, challengeID := uuid.New(), uuid.New(), uuid.New()
	contactLookup := make([]byte, 32)
	contactLookup[0] = 1
	contactFingerprint := make([]byte, 32)
	contactFingerprint[0] = 2
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err = database.ExecContext(ctx,
		`INSERT INTO users (id, username) VALUES ($1, $2)`,
		userID, "reset-code-"+userID.String(),
	)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `
		INSERT INTO user_recovery_contacts
		(id, user_id, kind, purpose, lookup_hash, fingerprint_hash, address_ciphertext, key_id, status, version, verified_at)
		VALUES ($1, $2, 'email', 'registration', $3, $4, $5, 'integration-v1', 'verified', 1, $6)`,
		contactID, userID, contactLookup, contactFingerprint, []byte("encrypted-contact"), now,
	)
	require.NoError(t, err)
	_, err = database.ExecContext(ctx,
		`INSERT INTO credentials (id, user_id, "type", credential_data, active) VALUES ($1, $2, 'password', '{"hash":"fixture"}', TRUE)`,
		uuid.New(), userID,
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = database.ExecContext(ctx, `DELETE FROM auth_challenges WHERE user_id = $1`, userID)
		_, _ = database.ExecContext(ctx, `DELETE FROM user_recovery_contacts WHERE user_id = $1`, userID)
		_, _ = database.ExecContext(ctx, `DELETE FROM credentials WHERE user_id = $1`, userID)
		_, _ = database.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})

	keyID := "password-reset-otp-v1"
	otpClient, err := commonotp.New(make([]byte, 32))
	require.NoError(t, err)
	code, digest, err := otpClient.Issue(challengeID.String(), "password_reset")
	require.NoError(t, err)
	issue := ports.PasswordResetIssue{
		ID: challengeID, UserID: userID, ContactID: contactID,
		ContactVersion: 1, UserSecurityVersion: 1,
		ProofFormat: entity.PasswordResetProofFormatEmailCode,
		Token:       entity.KeyedTokenHash{KeyID: keyID, Hash: digest},
		IssuedAt:    now, ExpiresAt: now.Add(10 * time.Minute),
		ResendCooldown:   ports.MinimumSecurityEmailResendCooldown,
		ShortWindowStart: now.Add(-15 * time.Minute), DailyWindowStart: now.Add(-24 * time.Hour),
		MaximumPerShortWindow: 3, MaximumPerDay: 10,
	}
	err = unitOfWork.Within(ctx, func(txCtx context.Context) error {
		return repository.Issue(txCtx, issue)
	})
	require.NoError(t, err)

	var storedFormat string
	require.NoError(t, database.QueryRowContext(ctx,
		`SELECT proof_format FROM auth_challenges WHERE id = $1`, challengeID,
	).Scan(&storedFormat))
	require.Equal(t, string(entity.PasswordResetProofFormatEmailCode), storedFormat)
	require.NoError(t, repository.ValidateIssuedByID(ctx, challengeID, entity.PasswordResetProofFormatEmailCode, now))

	consume := func() error {
		return unitOfWork.Within(ctx, func(txCtx context.Context) error {
			intent, err := repository.LockIssuedByID(
				txCtx, challengeID, entity.PasswordResetProofFormatEmailCode, now,
			)
			if err != nil {
				return err
			}
			if intent.Token.KeyID != keyID || !otpClient.Verify(challengeID.String(), "password_reset", code, intent.Token.Hash) {
				return errors.New("stored reset code did not verify")
			}
			return repository.Consume(txCtx, intent, now)
		})
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- consume() }()
	}
	successes, rejected := 0, 0
	for range 2 {
		result := <-results
		if result == nil {
			successes++
		} else {
			require.ErrorIs(t, result, ports.ErrPasswordResetRejected)
			rejected++
		}
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, rejected)
	require.ErrorIs(t, repository.ValidateIssuedByID(ctx, challengeID, entity.PasswordResetProofFormatEmailCode, now), ports.ErrPasswordResetRejected)
	var status string
	require.NoError(t, database.QueryRowContext(ctx,
		`SELECT status FROM auth_challenges WHERE id = $1`, challengeID,
	).Scan(&status))
	require.Equal(t, "consumed", status)
}
