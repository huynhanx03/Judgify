package db

import (
	"context"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/difficulty"
	generatedtag "github.com/huynhanx03/judgify/internal/ent/generate/tag"
	"github.com/huynhanx03/judgify/internal/ports"
	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
)

func TestDifficultyUpdateRejectsStaleCatalogVersionBeforeMutation(t *testing.T) {
	client, mock := newTaxonomyWriteClient(t)
	repository := &DifficultyRepository{client: client}
	id := uuid.New()
	now := time.Now().UTC()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "difficulties".*FOR UPDATE`).
		WillReturnRows(sqlmock.NewRows(difficulty.Columns).
			AddRow(id, now, now, int64(2), nil, nil, "difficulty.name.hard", 9, int64(1234), ""))
	mock.ExpectRollback()

	err := repository.Update(context.Background(), &problementity.Difficulty{
		ID: id, Name: "difficulty.name.hard", Level: 9, ExpReward: 1234, Version: 1,
	})
	require.ErrorIs(t, err, ports.ErrDifficultyVersionConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestTagUpdateRejectsStaleCatalogVersionBeforeMutation(t *testing.T) {
	client, mock := newTaxonomyWriteClient(t)
	repository := &TagRepository{client: client}
	id := uuid.New()
	now := time.Now().UTC()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "tags".*FOR UPDATE`).
		WillReturnRows(sqlmock.NewRows(generatedtag.Columns).
			AddRow(id, now, now, int64(2), nil, nil, "graphs"))
	mock.ExpectRollback()

	err := repository.Update(context.Background(), &problementity.Tag{
		ID: id, Name: "graphs", Version: 1,
	})
	require.ErrorIs(t, err, ports.ErrTagVersionConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDifficultyCreateWritesThroughCallerTransaction(t *testing.T) {
	driver := &transactionProbeDriver{tx: &transactionProbeTx{}}
	generated := generate.NewClient(generate.Driver(driver))
	t.Cleanup(func() { require.NoError(t, generated.Close()) })
	client := dbent.WrapClient(generated, nil)
	repository := &DifficultyRepository{client: client}

	err := dbent.NewTxManager(client).DoInTx(context.Background(), func(ctx context.Context) error {
		return repository.Create(ctx, &problementity.Difficulty{
			Name: "difficulty.hard.name", Level: 9, ExpReward: 1234,
		})
	})
	require.ErrorIs(t, err, errProblemTransactionWrite)
	require.Zero(t, driver.rootWriteCount())
	require.Equal(t, 1, driver.tx.writeCount())
	require.Zero(t, driver.tx.commitCount())
	require.Equal(t, 1, driver.tx.rollbackCount())
}

func newTaxonomyWriteClient(t *testing.T) (*dbent.EntClient, sqlmock.Sqlmock) {
	t.Helper()
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	client := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	t.Cleanup(func() {
		mock.ExpectClose()
		require.NoError(t, client.Close())
		require.NoError(t, mock.ExpectationsWereMet())
	})
	return dbent.WrapClient(client, nil), mock
}
