package db

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
)

func TestReceiptCleanupLeasesAndErasesSessionCiphertextsAtomically(t *testing.T) {
	client, mock := newReceiptCleanupMockClient(t)
	wrapper := dbent.WrapClient(client, zap.NewNop())
	repository := NewReceiptCleanupRepository(wrapper)
	before := time.Date(2026, 7, 19, 15, 0, 0, 0, time.UTC)
	issuanceID := uuid.New()
	refreshID := uuid.New()

	mock.ExpectBegin()
	expectEmptyRecoveryLifecycleLeases(mock)
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(issuanceID))
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(refreshID))
	expectEmptyCommandReceiptLeases(mock)
	mock.ExpectExec(`UPDATE "command_receipts" SET .*"response_ciphertext".*`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "command_receipts" SET .*"response_ciphertext".*`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	var resultSession, resultRefresh int
	err := wrapper.DoInTx(context.Background(), func(txCtx context.Context) error {
		result, err := repository.EraseExpired(txCtx, ports.ReceiptCleanupRequest{
			Now: before, TerminalBefore: before.Add(-30 * 24 * time.Hour), BatchSize: 28,
		})
		resultSession = result.SessionIssuanceErased
		resultRefresh = result.RefreshRotationErased
		return err
	})
	require.NoError(t, err)
	require.Equal(t, 1, resultSession)
	require.Equal(t, 1, resultRefresh)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReceiptCleanupRejectsMissingTransaction(t *testing.T) {
	client, mock := newReceiptCleanupMockClient(t)
	repository := NewReceiptCleanupRepository(dbent.WrapClient(client, zap.NewNop()))
	now := time.Now()
	_, err := repository.EraseExpired(context.Background(), ports.ReceiptCleanupRequest{
		Now: now, TerminalBefore: now.Add(-30 * 24 * time.Hour), BatchSize: 28,
	})
	require.ErrorIs(t, err, platformtx.ErrTransactionRequired)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReceiptCleanupAdvancesRecoveryLifecycleInLockAndFKOrder(t *testing.T) {
	client, mock := newReceiptCleanupMockClient(t)
	wrapper := dbent.WrapClient(client, zap.NewNop())
	repository := NewReceiptCleanupRepository(wrapper)
	now := time.Date(2026, 7, 22, 15, 0, 0, 0, time.UTC)
	terminalBefore := now.Add(-30 * 24 * time.Hour)
	pendingContactID := uuid.New()
	revokedContactID := uuid.New()
	terminalContactID := uuid.New()
	challengeID := uuid.New()
	terminalChallengeID := uuid.New()
	expiredDeliveryID := uuid.New()
	terminalDeliveryID := uuid.New()
	commandReceiptID := uuid.New()
	sessionCommandReceiptID := uuid.New()

	mock.ExpectBegin()
	// Contacts are locked before their token and delivery children. Terminal
	// rows are only selected when no retained child still references them.
	mock.ExpectQuery(`SELECT .* FROM "user_recovery_contacts".*"status".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(pendingContactID))
	mock.ExpectQuery(`SELECT .* FROM "user_recovery_contacts".*"address_ciphertext".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(revokedContactID))
	mock.ExpectQuery(`SELECT .* FROM "user_recovery_contacts".*"updated_at".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(terminalContactID))
	mock.ExpectQuery(`SELECT .* FROM "auth_challenges".*"status".*"expires_at".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(challengeID))
	mock.ExpectQuery(`SELECT challenge\.id FROM auth_challenges AS challenge.*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(terminalChallengeID))
	mock.ExpectQuery(`SELECT id FROM outbox_events.*payload_expires_at.*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(expiredDeliveryID))
	mock.ExpectQuery(`SELECT id FROM outbox_events.*payload_erased_at.*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(terminalDeliveryID))
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(commandReceiptID))
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(sessionCommandReceiptID))

	mock.ExpectExec(`UPDATE "user_recovery_contacts" SET `).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "user_recovery_contacts" SET `).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "auth_challenges" SET .*"status".*`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "outbox_events" SET .*"state".*`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "outbox_events"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "auth_challenges"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "user_recovery_contacts"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "command_receipts"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "command_receipts"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	var result ports.ReceiptCleanupResult
	err := wrapper.DoInTx(context.Background(), func(txCtx context.Context) error {
		var cleanupErr error
		result, cleanupErr = repository.EraseExpired(txCtx, ports.ReceiptCleanupRequest{
			Now: now, TerminalBefore: terminalBefore, BatchSize: 28,
		})
		return cleanupErr
	})
	require.NoError(t, err)
	require.Equal(t, 1, result.RecoveryCommandReceiptsDeleted)
	require.Equal(t, 1, result.SessionCommandReceiptsDeleted)
	require.Equal(t, 1, result.AuthChallengesExpired)
	require.Equal(t, 1, result.SecurityEmailEventsCancelled)
	require.Equal(t, 1, result.PendingRecoveryContactsRevoked)
	require.Equal(t, 1, result.RevokedRecoveryContactsErased)
	require.Equal(t, 1, result.TerminalSecurityEmailEventsDeleted)
	require.Equal(t, 1, result.TerminalAuthChallengesDeleted)
	require.Equal(t, 1, result.TerminalRecoveryContactsDeleted)
	require.False(t, result.MayHaveMore)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReceiptCleanupRollsBackWhenConditionalFenceChanges(t *testing.T) {
	client, mock := newReceiptCleanupMockClient(t)
	wrapper := dbent.WrapClient(client, zap.NewNop())
	repository := NewReceiptCleanupRepository(wrapper)

	mock.ExpectBegin()
	expectEmptyRecoveryLifecycleLeases(mock)
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uuid.New()))
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	expectEmptyCommandReceiptLeases(mock)
	mock.ExpectExec(`UPDATE "command_receipts" SET .*"response_ciphertext".*`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	err := wrapper.DoInTx(context.Background(), func(txCtx context.Context) error {
		now := time.Now()
		_, cleanupErr := repository.EraseExpired(txCtx, ports.ReceiptCleanupRequest{
			Now: now, TerminalBefore: now.Add(-30 * 24 * time.Hour), BatchSize: 28,
		})
		return cleanupErr
	})
	require.ErrorContains(t, err, "cleanup fence changed")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCleanupBatchSharesAreBoundedAndFair(t *testing.T) {
	t.Parallel()

	for batchSize := ports.MinimumReceiptCleanupBatchSize; batchSize <= 52; batchSize++ {
		limits := cleanupBatchShares(batchSize)
		shares := []int{
			limits.pendingContacts, limits.revokedContactSecrets, limits.terminalContacts,
			limits.authChallengeExpiry, limits.terminalAuthChallenges,
			limits.expiredEmailEvents, limits.terminalEmailEvents,
			limits.sessionIssuance, limits.refreshRotation,
			limits.commandReceipts, limits.sessionCommandReceipts,
		}
		total, minimum, maximum := 0, shares[0], shares[0]
		for _, share := range shares {
			total += share
			minimum = min(minimum, share)
			maximum = max(maximum, share)
			require.Positive(t, share)
		}
		require.Equal(t, batchSize, total)
		require.LessOrEqual(t, maximum-minimum, 1)
	}
}

func newReceiptCleanupMockClient(t *testing.T) (*generate.Client, sqlmock.Sqlmock) {
	t.Helper()
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	driver := entsql.OpenDB(dialect.Postgres, database)
	client := generate.NewClient(generate.Driver(driver))
	t.Cleanup(func() { _ = client.Close() })
	return client, mock
}

func expectEmptyRecoveryLifecycleLeases(mock sqlmock.Sqlmock) {
	for range 3 {
		mock.ExpectQuery(`SELECT .* FROM "user_recovery_contacts".*FOR UPDATE SKIP LOCKED`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}))
	}
	mock.ExpectQuery(`SELECT .* FROM "auth_challenges".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT challenge\.id FROM auth_challenges AS challenge.*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT id FROM outbox_events.*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT id FROM outbox_events.*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
}

func expectEmptyCommandReceiptLeases(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT .* FROM "command_receipts".*FOR UPDATE SKIP LOCKED`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
}
