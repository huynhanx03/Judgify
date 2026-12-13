package db

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"

	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	generatedelement "github.com/huynhanx03/judgify/internal/ent/generate/element"
	"github.com/huynhanx03/judgify/internal/ports"
)

func TestElementCreateCommitsStableCatalogRow(t *testing.T) {
	repository, mock := newElementWriterMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO "elements"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	value := &entity.Element{Name: "element.water.name", Code: "water", Description: "element.water.description"}
	err := repository.Create(context.Background(), value)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, value.ID)
	require.Equal(t, int64(1), value.Version)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestElementUpdateWritesMutableCatalogFieldsWithVersionCAS(t *testing.T) {
	repository, mock := newElementWriterMockRepository(t)
	id := uuid.New()
	now := time.Now().UTC()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "elements".*FOR UPDATE`).WillReturnRows(elementWriterRows(
		id, now, "element.water.name", "water", "element.water.description", 1,
	))
	mock.ExpectExec(`UPDATE "elements" SET`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT .* FROM "elements" WHERE "id"`).WillReturnRows(elementWriterRows(
		id, now, "element.water.name", "ice", "element.water.description", 2,
	))
	mock.ExpectCommit()

	value := &entity.Element{
		ID: id, Name: "element.water.name", Code: "ice", Description: "element.water.description", Version: 1,
	}
	require.NoError(t, repository.Update(context.Background(), value))
	require.Equal(t, int64(2), value.Version)
	require.Equal(t, "ice", value.Code)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestElementStaleUpdateRollsBackWithoutWriting(t *testing.T) {
	repository, mock := newElementWriterMockRepository(t)
	id := uuid.New()
	now := time.Now().UTC()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "elements".*FOR UPDATE`).WillReturnRows(elementWriterRows(
		id, now, "element.water.name", "water", "element.water.description", 2,
	))
	mock.ExpectRollback()

	err := repository.Update(context.Background(), &entity.Element{
		ID: id, Name: "Ice", Code: "ice", Description: "new", Version: 1,
	})
	require.ErrorIs(t, err, ports.ErrElementVersionConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func newElementWriterMockRepository(t *testing.T) (*ElementRepository, sqlmock.Sqlmock) {
	t.Helper()
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	client := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	t.Cleanup(func() { _ = client.Close() })
	return &ElementRepository{client: dbent.WrapClient(client, nil)}, mock
}

func elementWriterRows(
	id uuid.UUID,
	now time.Time,
	name string,
	code string,
	description string,
	version int64,
) *sqlmock.Rows {
	return sqlmock.NewRows(generatedelement.Columns).
		AddRow(id, now, now, version, nil, nil, name, code, description)
}
