//go:build integration

package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/huynhanx03/judgify/internal/testutil/dbtest"
)

func TestPublicProfilePostgresHidesPrivateAccountsAndAttributes(t *testing.T) {
	ctx := context.Background()
	database, err := sql.Open("postgres", dbtest.RequireDatabaseURL(t))
	require.NoError(t, err)
	database.SetMaxOpenConns(4)
	t.Cleanup(func() { _ = database.Close() })

	driver := entsql.OpenDB(dialect.Postgres, database)
	client := generate.NewClient(generate.Driver(driver))
	wrapped := ent.WrapClientWithDriver(client, driver, zap.NewNop())
	t.Cleanup(func() { _ = wrapped.Shutdown(context.Background()) })
	repository, err := NewPublicProfileRepository(wrapped)
	require.NoError(t, err)

	publicUser := publicProfileFixtureUser{ID: uuid.New(), Username: "public-" + uuid.NewString()[:8], Public: true}
	emptyUser := publicProfileFixtureUser{ID: uuid.New(), Username: "empty-" + uuid.NewString()[:8], Public: true}
	privateUser := publicProfileFixtureUser{ID: uuid.New(), Username: "private-" + uuid.NewString()[:8]}
	suspendedUser := publicProfileFixtureUser{
		ID: uuid.New(), Username: "suspended-" + uuid.NewString()[:8],
		StatusID: constant.UserStatusSuspendedID, Public: true,
	}
	deletedUser := publicProfileFixtureUser{
		ID: uuid.New(), Username: "deleted-" + uuid.NewString()[:8],
		Public: true, Deleted: true,
	}
	users := []publicProfileFixtureUser{publicUser, emptyUser, privateUser, suspendedUser, deletedUser}
	for _, user := range users {
		statusID := user.StatusID
		if statusID == 0 {
			statusID = constant.UserStatusActiveID
		}
		var deletedAt any
		if user.Deleted {
			deletedAt = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
		}
		_, err := database.ExecContext(ctx, `
			INSERT INTO users (id, username, status_id, profile_public, deleted_at)
			VALUES ($1, $2, $3, $4, $5)`,
			user.ID, user.Username, statusID, user.Public, deletedAt,
		)
		require.NoError(t, err)
	}

	publicAttributeID, privateAttributeID := uuid.New(), uuid.New()
	for _, definition := range []struct {
		id         uuid.UUID
		visibility string
		label      string
	}{
		{id: publicAttributeID, visibility: string(entity.AttributeVisibilityPublic), label: "Display name"},
		{id: privateAttributeID, visibility: string(entity.AttributeVisibilityPrivate), label: "Private note"},
	} {
		_, err := database.ExecContext(ctx, `
			INSERT INTO attribute_definitions (id, data_type, label, description, visibility, validation)
			VALUES ($1, 'string', $2, '', $3, '{}'::jsonb)`,
			definition.id, definition.label, definition.visibility,
		)
		require.NoError(t, err)
	}
	for _, value := range []struct {
		id          uuid.UUID
		attributeID uuid.UUID
		value       json.RawMessage
	}{
		{id: uuid.New(), attributeID: publicAttributeID, value: json.RawMessage(`"Visible"`)},
		{id: uuid.New(), attributeID: privateAttributeID, value: json.RawMessage(`"Hidden"`)},
	} {
		_, err := database.ExecContext(ctx, `
			INSERT INTO user_attribute_values (id, user_id, attribute_id, value)
			VALUES ($1, $2, $3, $4::jsonb)`,
			value.id, publicUser.ID, value.attributeID, string(value.value),
		)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		for _, user := range users {
			_, _ = database.ExecContext(context.Background(), `DELETE FROM user_attribute_values WHERE user_id = $1`, user.ID)
			_, _ = database.ExecContext(context.Background(), `DELETE FROM users WHERE id = $1`, user.ID)
		}
		_, _ = database.ExecContext(context.Background(), `DELETE FROM attribute_definitions WHERE id = $1`, publicAttributeID)
		_, _ = database.ExecContext(context.Background(), `DELETE FROM attribute_definitions WHERE id = $1`, privateAttributeID)
	})

	profile, err := repository.GetPublicByUsername(ctx, publicUser.Username)
	require.NoError(t, err)
	require.Equal(t, publicUser.ID, profile.UserID)
	require.Len(t, profile.Attributes, 1)
	require.Equal(t, publicAttributeID, profile.Attributes[0].DefinitionID)
	require.JSONEq(t, `"Visible"`, string(profile.Attributes[0].Value))

	emptyProfile, err := repository.GetPublicByUsername(ctx, emptyUser.Username)
	require.NoError(t, err)
	require.Empty(t, emptyProfile.Attributes)

	for _, hiddenUser := range []publicProfileFixtureUser{privateUser, suspendedUser, deletedUser} {
		_, err := repository.GetPublicByUsername(ctx, hiddenUser.Username)
		require.ErrorIs(t, err, ports.ErrPublicProfileNotFound, hiddenUser.Username)
	}
}

type publicProfileFixtureUser struct {
	ID       uuid.UUID
	Username string
	StatusID int
	Public   bool
	Deleted  bool
}
