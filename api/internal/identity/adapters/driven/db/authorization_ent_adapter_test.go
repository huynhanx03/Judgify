package db

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	casbinmodel "github.com/casbin/casbin/v3/model"
	authcasbin "github.com/huynhanx03/go-common/pkg/security/authorization/casbin"
	commonentadapter "github.com/huynhanx03/go-common/pkg/security/authorization/casbin/ent"
	"github.com/huynhanx03/go-common/pkg/settings"
	"github.com/stretchr/testify/require"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"

	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
)

func TestSharedEntAdapterCanStartWithoutRuntimeDDL(t *testing.T) {
	t.Parallel()
	database, sqlMock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	driver := entsql.OpenDB(dialect.Postgres, database)
	loaded, err := commonentadapter.NewAdapter(driver, settings.Casbin{})
	require.NoError(t, err)
	require.NotNil(t, loaded)
	require.NoError(t, sqlMock.ExpectationsWereMet(), "constructor must execute no schema SQL")
}

func TestSharedEntAdapterRejectsPolicySnapshotsOverConfiguredLimit(t *testing.T) {
	t.Parallel()
	database, sqlMock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	driver := entsql.OpenDB(dialect.Postgres, database)
	loaded, err := commonentadapter.NewAdapter(driver, settings.Casbin{PolicyLimit: 1})
	require.NoError(t, err)

	parsed, err := casbinmodel.NewModelFromString(authcasbin.DefaultModel())
	require.NoError(t, err)
	sqlMock.ExpectQuery(`SELECT .* FROM "casbin_rules"`).
		WillReturnRows(sqlmock.NewRows([]string{"ptype", "v0", "v1", "v2", "v3", "v4", "v5"}).
			AddRow("p", "role:teacher", authcasbin.SystemScope().Key(), "problem", "read", "", "").
			AddRow("p", "role:teacher", authcasbin.SystemScope().Key(), "problem", "update", "", ""))

	require.ErrorIs(t, loaded.LoadPolicyContext(context.Background(), parsed), commonentadapter.ErrPolicyLimit)
	require.NoError(t, sqlMock.ExpectationsWereMet())
}

func TestAuthorizationRepositoryLoadsStartupSnapshotThroughSharedAdapter(t *testing.T) {
	t.Parallel()
	database, sqlMock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	driver := entsql.OpenDB(dialect.Postgres, database)
	generated := generate.NewClient(generate.Driver(driver))
	client := dbent.WrapClientWithDriver(generated, driver, nil)
	repository := NewAuthorizationPolicyRepository(client)

	sqlMock.ExpectQuery(`SELECT .* FROM "casbin_rules"`).
		WillReturnRows(sqlmock.NewRows([]string{"ptype", "v0", "v1", "v2", "v3", "v4", "v5"}).
			AddRow("p", "role:teacher", authcasbin.SystemScope().Key(), "problem", "read", "", "").
			AddRow("g", "user:018f6abb-8dd5-7581-8449-2b9ad77873e5", "role:teacher", authcasbin.SystemScope().Key(), "", "", ""))

	rules, err := repository.LoadRules(context.Background(), authcasbin.DefaultModel())
	require.NoError(t, err)
	require.Equal(t, []authcasbin.PolicyRule{
		{Type: "g", V0: "user:018f6abb-8dd5-7581-8449-2b9ad77873e5", V1: "role:teacher", V2: authcasbin.SystemScope().Key()},
		{Type: "p", V0: "role:teacher", V1: authcasbin.SystemScope().Key(), V2: "problem", V3: "read"},
	}, rules)
	require.NoError(t, sqlMock.ExpectationsWereMet())
}
