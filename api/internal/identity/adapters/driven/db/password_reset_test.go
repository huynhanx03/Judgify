package db

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
)

func TestPasswordResetMutationsRequireCallerTransaction(t *testing.T) {
	client, mock := newRecoveryContactMockClient(t)
	repository := NewPasswordResetRepository(dbent.WrapClient(client, zap.NewNop())).(*PasswordResetRepository)
	issuedAt := time.Date(2026, 7, 22, 10, 0, 0, 0, time.UTC)

	token := entity.KeyedTokenHash{KeyID: "reset-hmac-v1", Hash: make([]byte, 32)}
	err := repository.Issue(context.Background(), ports.PasswordResetIssue{
		ID:                    uuid.New(),
		UserID:                uuid.New(),
		ContactID:             uuid.New(),
		ContactVersion:        1,
		UserSecurityVersion:   1,
		Token:                 token,
		IssuedAt:              issuedAt,
		ExpiresAt:             issuedAt.Add(30 * time.Minute),
		ResendCooldown:        ports.MinimumSecurityEmailResendCooldown,
		ShortWindowStart:      issuedAt.Add(-15 * time.Minute),
		DailyWindowStart:      issuedAt.Add(-24 * time.Hour),
		MaximumPerShortWindow: 3,
		MaximumPerDay:         10,
	})

	require.ErrorIs(t, err, platformtx.ErrTransactionRequired)

	_, err = repository.LockIssued(context.Background(), []entity.KeyedTokenHash{token}, issuedAt)
	require.ErrorIs(t, err, platformtx.ErrTransactionRequired)

	err = repository.Consume(context.Background(), &entity.PasswordResetIntent{
		ID: uuid.New(), UserID: uuid.New(), ContactID: uuid.New(),
		ContactVersion: 1, UserSecurityVersion: 1,
		ProofFormat: entity.PasswordResetProofFormatLink,
		ExpiresAt:   issuedAt.Add(30 * time.Minute),
	}, issuedAt)
	require.ErrorIs(t, err, platformtx.ErrTransactionRequired)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPasswordResetSupersedeCancelsAndErasesPendingDelivery(t *testing.T) {
	client, mock := newRecoveryContactMockClient(t)
	unitOfWork := platformtx.NewEntUnitOfWork(client)
	tokenID := uuid.New()
	deliveryID := uuid.New()
	now := time.Date(2026, 7, 22, 10, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .*"outbox_events"\."id".* FROM "outbox_events".*"aggregate_id" IN .*FOR UPDATE`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(deliveryID))
	mock.ExpectExec(`UPDATE "auth_challenges" SET .*"status".*"superseded_at".* WHERE .*"id".*"status".*`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "outbox_events" SET .*"payload".*"state".*"cancelled_at".*"payload_erased_at".* WHERE .*"id".*"state".*`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := unitOfWork.Within(context.Background(), func(txCtx context.Context) error {
		return supersedePasswordResetTokens(txCtx, client, []uuid.UUID{tokenID}, now)
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

var _ ports.PasswordResetRepository = (*PasswordResetRepository)(nil)
