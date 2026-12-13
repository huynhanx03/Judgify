//go:build integration

package db

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/testutil/dbtest"
)

func TestSessionIssuanceReceiptPostgresAllowsRegistrationBeforeOnboardingSelection(t *testing.T) {
	ctx := context.Background()
	database, err := sql.Open("postgres", dbtest.RequireDatabaseURL(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	driver := entsql.OpenDB(dialect.Postgres, database)
	client := generate.NewClient(generate.Driver(driver))
	wrapped := ent.WrapClientWithDriver(client, driver, zap.NewNop())
	t.Cleanup(func() { _ = wrapped.Shutdown(context.Background()) })
	repository := NewSessionIssuanceReceiptRepository(wrapped)
	now := time.Now().UTC().Truncate(time.Microsecond)
	fingerprintKeyID := "test-fingerprint"

	receipt := &entity.SessionIssuanceReceipt{
		ID: uuid.New(), Purpose: entity.SessionIssuancePasswordRegistration,
		RequestOrTicketID: uuidPointer(uuid.New()), UserID: uuidPointer(uuid.New()),
		PreSessionID: uuidPointer(uuid.New()), FingerprintKeyID: &fingerprintKeyID,
		IdempotencyKey: uuid.New(), SessionID: uuid.New(), RefreshTokenID: uuid.New(),
		RequestFingerprint: []byte("0123456789abcdef0123456789abcdef"),
		RecoveryCiphertext: []byte("protected-session-credentials"), KeyID: "test-key",
		ExpiresAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now,
	}

	err = repository.Create(ctx, receipt)
	require.NoError(t, err)

	recovered, err := repository.Get(ctx, ports.IssuanceReceiptSelector{
		Purpose: receipt.Purpose, RequestID: *receipt.RequestOrTicketID,
		IdempotencyKey: receipt.IdempotencyKey,
	})
	require.NoError(t, err)
	require.Equal(t, receipt.Purpose, recovered.Purpose)
	require.Equal(t, receipt.UserID, recovered.UserID)
	require.Equal(t, receipt.PreSessionID, recovered.PreSessionID)
	require.Equal(t, receipt.SessionID, recovered.SessionID)
	require.Equal(t, receipt.RefreshTokenID, recovered.RefreshTokenID)
	require.Nil(t, recovered.TraitOfferID)
	require.Empty(t, recovered.OfferChecksum)
	require.Equal(t, receipt.RequestFingerprint, recovered.RequestFingerprint)
	require.Equal(t, receipt.RecoveryCiphertext, recovered.RecoveryCiphertext)
}
