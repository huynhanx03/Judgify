package bootstrapadmin

import (
	"context"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	identityconstant "github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/authorizationaction"
	"github.com/huynhanx03/judgify/internal/ent/generate/authorizationresource"
	"github.com/huynhanx03/judgify/internal/ent/generate/organization"
	"github.com/huynhanx03/judgify/internal/ent/generate/role"
	_ "github.com/huynhanx03/judgify/internal/ent/generate/runtime"
	identitydomain "github.com/huynhanx03/judgify/internal/identity/domain"
	tenantdomain "github.com/huynhanx03/judgify/internal/tenant/domain"
)

func TestValidateFreshStateAcceptsOnlyEmptyDatabaseOrCanonicalStudentSeed(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		state databaseState
		want  bool
	}{
		{name: "empty", want: true},
		{
			name: "canonical student seed",
			state: databaseState{roles: []roleState{{
				key: "student", typeID: int8(identitydomain.RoleTypeSystem), active: true, version: 1,
			}}},
			want: true,
		},
		{
			name:  "authorization initialized",
			state: databaseState{authorizationStates: 1},
		},
		{
			name:  "existing user",
			state: databaseState{users: 1},
		},
		{
			name:  "existing credential",
			state: databaseState{credentials: 1},
		},
		{
			name:  "existing casbin rule",
			state: databaseState{casbinRules: 1},
		},
		{
			name:  "existing audit",
			state: databaseState{audits: 1},
		},
		{
			name:  "superadmin role already exists",
			state: databaseState{roles: []roleState{{key: "superadmin", typeID: int8(identitydomain.RoleTypeSystem), active: true, version: 1}}},
		},
		{
			name:  "student seed is mutable",
			state: databaseState{roles: []roleState{{key: "student", typeID: int8(identitydomain.RoleTypeTenant), active: true, version: 1}}},
		},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			err := validateFreshState(testCase.state)
			if (err == nil) != testCase.want {
				t.Fatalf("validateFreshState() error = %v, want valid=%t", err, testCase.want)
			}
		})
	}
}

func TestBootstrapRejectsInitializedDatabaseBeforeAnyWrite(t *testing.T) {
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	client := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	t.Cleanup(func() { _ = client.Close() })

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_catalog.set_config\('app.tenant_ids', \$1, true\)`).
		WithArgs("{\"" + tenantIDForTest().String() + "\"}").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT .* FROM "authorization_states"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectRollback()

	_, err = Bootstrap(context.Background(), client, Input{
		Username: "operator",
		Password: []byte("correct horse battery staple"),
	})
	require.ErrorIs(t, err, ErrAlreadyInitialized)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBootstrapCreatesCanonicalAuthorizationStateAtomically(t *testing.T) {
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	client := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	t.Cleanup(func() { _ = client.Close() })

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_catalog.set_config\('app.tenant_ids', \$1, true\)`).
		WithArgs("{\"" + tenantIDForTest().String() + "\"}").
		WillReturnResult(sqlmock.NewResult(0, 1))
	for _, table := range []string{
		"authorization_states",
		"users",
		"credentials",
		"casbin_rules",
		"audit_logs",
		"attribute_definitions",
		"user_attribute_values",
	} {
		mock.ExpectQuery(`SELECT COUNT\(.* FROM "` + table + `"`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	}
	mock.ExpectQuery(`SELECT .* FROM "roles"`).WillReturnRows(sqlmock.NewRows(role.Columns))
	for range 2 {
		mock.ExpectExec(`INSERT INTO "roles"`).WillReturnResult(sqlmock.NewResult(1, 1))
	}
	for range identityconstant.RequiredSystemAttributeCatalog() {
		mock.ExpectExec(`INSERT INTO "attribute_definitions"`).WillReturnResult(sqlmock.NewResult(1, 1))
	}
	mock.ExpectExec(`INSERT INTO "users"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO "credentials"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT .* FROM "organizations"`).
		WithArgs(tenantdomain.CommunityID).
		WillReturnRows(sqlmock.NewRows(organization.Columns))
	mock.ExpectExec(`INSERT INTO "organizations"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO "organization_memberships"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	resourceID := uuid.MustParse("00000000-0000-7000-8000-000000000101")
	actionID := uuid.MustParse("00000000-0000-7000-8000-000000000102")
	catalogTime := time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`INSERT INTO "casbin_rules"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectQuery(`SELECT .* FROM "authorization_resources"`).
		WillReturnRows(sqlmock.NewRows(authorizationresource.Columns).AddRow(
			resourceID, catalogTime, catalogTime, "problem", "Problem", "Problem access", 1, int64(1), true,
		))
	mock.ExpectQuery(`SELECT .* FROM "authorization_actions"`).
		WillReturnRows(sqlmock.NewRows(authorizationaction.Columns).AddRow(
			actionID, catalogTime, catalogTime, resourceID, "read", "Read", "Read problem", 1, int64(1), true,
		))
	for range 4 {
		mock.ExpectQuery(`INSERT INTO "casbin_rules"`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
	}
	mock.ExpectExec(`INSERT INTO "authorization_states"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO "audit_logs"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	administratorID, err := Bootstrap(context.Background(), client, Input{
		Username: "operator",
		Password: []byte("correct horse battery staple"),
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, administratorID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func tenantIDForTest() uuid.UUID {
	return tenantdomain.CommunityID
}
