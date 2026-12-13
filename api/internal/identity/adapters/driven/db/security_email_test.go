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
	"github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
)

func TestSecurityEmailEnqueuePersistsOutboxIntentInCallerTransaction(t *testing.T) {
	client, repository, mock := newSecurityEmailRepository(t)
	intent := securityEmailIntentForTest()

	err := repository.Enqueue(context.Background(), intent)
	require.ErrorIs(t, err, transaction.ErrTransactionRequired)

	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO outbox_events`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, client.DoInTx(context.Background(), func(ctx context.Context) error {
		return repository.Enqueue(ctx, intent)
	}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSecurityEmailClaimLeasesDueOutboxEvents(t *testing.T) {
	client, repository, mock := newSecurityEmailRepository(t)
	now := time.Date(2026, 7, 22, 9, 0, 0, 0, time.UTC)
	eventID, challengeID := uuid.New(), uuid.New()
	payload := []byte(`{"token":"secret"}`)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id, event_type, aggregate_id, payload, payload_expires_at, attempt_count FROM outbox_events`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "event_type", "aggregate_id", "payload", "payload_expires_at", "attempt_count",
		}).AddRow(eventID, passwordResetEventType, challengeID, payload, now.Add(time.Hour), uint32(2)))
	mock.ExpectExec(`UPDATE outbox_events SET state = 'leased'`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	var leases []ports.SecurityEmailLease
	err := client.DoInTx(context.Background(), func(ctx context.Context) error {
		var claimErr error
		leases, claimErr = repository.Claim(ctx, ports.SecurityEmailClaim{
			Owner: "judgify-api", Now: now, LeaseDuration: time.Minute, Limit: 10,
		})
		return claimErr
	})
	require.NoError(t, err)
	require.Len(t, leases, 1)
	require.Equal(t, eventID, leases[0].ID)
	require.Equal(t, challengeID, leases[0].ChallengeID)
	require.Equal(t, uint32(3), leases[0].Attempt)
	require.NotEqual(t, uuid.Nil, leases[0].LeaseToken)
	require.Equal(t, now.Add(time.Minute), leases[0].LeasedUntil)
	require.Equal(t, payload, leases[0].Payload)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSecurityEmailPrepareCancelsLeaseWhenChallengeWasRemoved(t *testing.T) {
	client, repository, mock := newSecurityEmailRepository(t)
	command := securityEmailPrepareForTest()

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT user_id, contact_id, contact_version, user_security_version FROM auth_challenges`).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "contact_id", "contact_version", "user_security_version"}))
	mock.ExpectExec(`UPDATE outbox_events SET state = 'cancelled'`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	var ready bool
	err := client.DoInTx(context.Background(), func(ctx context.Context) error {
		var prepareErr error
		ready, prepareErr = repository.PrepareForSend(ctx, command)
		return prepareErr
	})
	require.NoError(t, err)
	require.False(t, ready)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSecurityEmailOutcomesEraseSentPayloadAndRetainRetryPayload(t *testing.T) {
	client, repository, mock := newSecurityEmailRepository(t)
	now := time.Date(2026, 7, 22, 9, 0, 0, 0, time.UTC)
	sent := securityEmailOutcomeForTest(now)
	retry := securityEmailOutcomeForTest(now)
	retry.NextAttemptAt = now.Add(time.Minute)
	retry.ErrorClass = "provider_unavailable"

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE outbox_events SET state = \$2, payload = NULL`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE outbox_events SET state = \$2, payload = payload`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := client.DoInTx(context.Background(), func(ctx context.Context) error {
		if err := repository.MarkSent(ctx, sent); err != nil {
			return err
		}
		return repository.MarkRetry(ctx, retry)
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSecurityEmailRejectsStaleOutcomeFence(t *testing.T) {
	client, repository, mock := newSecurityEmailRepository(t)
	outcome := securityEmailOutcomeForTest(time.Now().UTC())

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE outbox_events SET state = \$2, payload = NULL`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	err := client.DoInTx(context.Background(), func(ctx context.Context) error {
		return repository.MarkSent(ctx, outcome)
	})
	require.ErrorIs(t, err, ports.ErrSecurityEmailLeaseLost)
	require.NoError(t, mock.ExpectationsWereMet())
}

func newSecurityEmailRepository(t *testing.T) (*dbent.EntClient, *SecurityEmailRepository, sqlmock.Sqlmock) {
	t.Helper()
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	generated := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	client := dbent.WrapClient(generated, zap.NewNop())
	t.Cleanup(func() { _ = client.Shutdown(context.Background()) })
	return client, NewSecurityEmailRepository(client), mock
}

func securityEmailIntentForTest() ports.SecurityEmailDeliveryIntent {
	now := time.Date(2026, 7, 22, 9, 0, 0, 0, time.UTC)
	id := uuid.New()
	return ports.SecurityEmailDeliveryIntent{
		ID: id, Kind: ports.SecurityEmailKindPasswordReset, ChallengeID: uuid.New(),
		ProviderIdempotencyKey: securityEmailProviderKey(id),
		Payload:                []byte(`{"token":"secret"}`),
		PayloadExpiresAt:       now.Add(time.Hour), AvailableAt: now,
	}
}

func securityEmailPrepareForTest() ports.SecurityEmailPrepareCommand {
	return ports.SecurityEmailPrepareCommand{
		ID: uuid.New(), Kind: ports.SecurityEmailKindPasswordReset,
		ChallengeID: uuid.New(), Owner: "judgify-api", LeaseToken: uuid.New(),
		Attempt: 2, Now: time.Date(2026, 7, 22, 9, 0, 0, 0, time.UTC),
	}
}

func securityEmailOutcomeForTest(at time.Time) ports.SecurityEmailLeaseOutcome {
	return ports.SecurityEmailLeaseOutcome{
		ID: uuid.New(), Owner: "judgify-api", LeaseToken: uuid.New(), Attempt: 2,
		At: at,
	}
}
