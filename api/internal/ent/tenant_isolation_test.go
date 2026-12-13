package ent

import (
	"context"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

func TestContestOwnedQueryUsesParentTenantBoundary(t *testing.T) {
	var capturedQuery string
	database, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(func(_, query string) error {
		capturedQuery = query
		return nil
	})))
	require.NoError(t, err)
	driver := entsql.OpenDB(dialect.Postgres, database)
	client := generate.NewClient(generate.Driver(driver))
	installTenantIsolation(client)
	t.Cleanup(func() { _ = client.Close() })

	capturedQuery = ""
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uuid.New()))
	ids, err := client.ContestRegistration.Query().IDs(contestScopeContext(t))
	require.NoError(t, err)
	require.Len(t, ids, 1)
	require.NoError(t, mock.ExpectationsWereMet())
	require.Contains(t, capturedQuery, `EXISTS (SELECT`)
	require.Contains(t, capturedQuery, `"contests"`)
	require.Contains(t, capturedQuery, `"tenant_id"`)
	require.NotContains(t, capturedQuery, `"contest_registrations"."tenant_id"`)
}

func TestContestOwnedCreateRejectsAParentOutsideTenant(t *testing.T) {
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	driver := entsql.OpenDB(dialect.Postgres, database)
	client := generate.NewClient(generate.Driver(driver))
	installTenantIsolation(client)
	t.Cleanup(func() { _ = client.Close() })

	mock.ExpectQuery(`SELECT .* FROM "contests"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	_, err = client.ContestRegistration.Create().
		SetContestID(uuid.New()).
		SetUserID(uuid.New()).
		Save(contestScopeContext(t))
	require.ErrorIs(t, err, ErrTenantScopeRequired)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestContestOwnedReadRequiresAnExplicitTenantScope(t *testing.T) {
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	driver := entsql.OpenDB(dialect.Postgres, database)
	client := generate.NewClient(generate.Driver(driver))
	installTenantIsolation(client)
	t.Cleanup(func() { _ = client.Close() })

	_, err = client.ContestRegistration.Query().IDs(context.Background())
	require.ErrorIs(t, err, ErrTenantScopeRequired)
	require.NoError(t, mock.ExpectationsWereMet())
}

func contestScopeContext(t *testing.T) context.Context {
	t.Helper()
	scope, err := tenantctx.Tenant(uuid.MustParse("00000000-0000-7000-8000-000000000001"))
	require.NoError(t, err)
	return tenantctx.WithContext(context.Background(), scope)
}
