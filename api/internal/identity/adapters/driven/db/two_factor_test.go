package db

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate/user"
)

func TestTwoFactorCredentialLookupLocksAccountBeforeCredential(t *testing.T) {
	client, mock := newReceiptCleanupMockClient(t)
	wrapper := dbent.WrapClient(client, zap.NewNop())
	repository := NewTwoFactorRepository(wrapper)
	userID := uuid.New()

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM users WHERE id = \$1 FOR UPDATE`).
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{user.FieldID}).AddRow(userID))
	mock.ExpectQuery(`SELECT id, user_id, "type", credential_data, version, active, created_at, updated_at FROM credentials .* FOR UPDATE`).
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "type", "credential_data", "version", "active", "created_at", "updated_at",
		}))
	mock.ExpectCommit()

	var credentialExists bool
	err := wrapper.DoInTx(context.Background(), func(txCtx context.Context) error {
		credential, err := repository.GetCredentialForUser(txCtx, userID)
		credentialExists = credential != nil
		return err
	})
	require.NoError(t, err)
	require.False(t, credentialExists)
	require.NoError(t, mock.ExpectationsWereMet())
}
