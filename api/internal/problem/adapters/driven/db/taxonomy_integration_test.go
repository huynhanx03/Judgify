//go:build integration

package db

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	cultivationdb "github.com/huynhanx03/judgify/internal/cultivation/adapters/driven/db"
	cultivationentity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	_ "github.com/huynhanx03/judgify/internal/ent/generate/runtime"
	"github.com/huynhanx03/judgify/internal/ports"
	problementity "github.com/huynhanx03/judgify/internal/problem/domain"
	"github.com/huynhanx03/judgify/internal/testutil/dbtest"
)

func openTaxonomyPostgres(t *testing.T) (context.Context, *sql.DB, *dbent.EntClient) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	database, err := sql.Open("postgres", dbtest.RequireDatabaseURL(t))
	require.NoError(t, err)
	database.SetMaxOpenConns(4)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	require.NoError(t, database.PingContext(ctx))

	generated := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	client := dbent.WrapClient(generated, nil)
	t.Cleanup(func() { require.NoError(t, client.Shutdown(context.Background())) })
	return ctx, database, client
}

func TestTaxonomyCatalogPinsCurrentFactsIntoProblemRewardSnapshot(t *testing.T) {
	ctx := context.Background()
	database, err := sql.Open("postgres", dbtest.RequireDatabaseURL(t))
	require.NoError(t, err)
	database.SetMaxOpenConns(4)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	require.NoError(t, database.PingContext(ctx))

	generated := generate.NewClient(generate.Driver(entsql.OpenDB(dialect.Postgres, database)))
	client := dbent.WrapClient(generated, nil)
	t.Cleanup(func() { require.NoError(t, client.Shutdown(context.Background())) })

	elements := cultivationdb.NewElementRepository(client)
	difficulties := NewDifficultyRepository(client)
	tags := NewTagRepository(client)
	element := &cultivationentity.Element{
		Name: taxonomyIntegrationName("element"), Code: "e" + uuid.NewString()[:12],
		Description: "catalog element before editing",
	}
	require.NoError(t, elements.Create(ctx, element))
	difficulty := &problementity.Difficulty{
		Name: taxonomyIntegrationName("difficulty"), Level: taxonomyIntegrationLevel(),
		ExpReward: 321, Description: "catalog difficulty before editing",
	}
	require.NoError(t, difficulties.Create(ctx, difficulty))
	tag := &problementity.Tag{
		Name: taxonomyIntegrationName("tag"),
		Elements: []problementity.TagElement{{
			ID: element.ID, Name: element.Name, Code: element.Code,
		}},
	}
	require.NoError(t, tags.Create(ctx, tag))

	catalog, err := NewTaxonomyCatalog(client.Client())
	require.NoError(t, err)
	var facts problementity.RewardFacts
	require.NoError(t, client.DoInTx(ctx, func(txCtx context.Context) error {
		var resolveErr error
		facts, resolveErr = catalog.ResolveRewardFacts(txCtx, ports.RewardIntent{
			DifficultyID: difficulty.ID,
			TagIDs:       []uuid.UUID{tag.ID},
		})
		return resolveErr
	}))
	require.Equal(t, problementity.DifficultyRewardFact{
		ID: difficulty.ID, Version: difficulty.Version, Name: difficulty.Name,
		Level: difficulty.Level, Description: difficulty.Description, BaseExperience: difficulty.ExpReward,
	}, facts.Difficulty)
	require.Equal(t, []problementity.TaxonomyFact{{ID: tag.ID, Version: tag.Version, Name: tag.Name}}, facts.Tags)
	require.Equal(t, []problementity.TaxonomyFact{{
		ID: element.ID, Version: element.Version, Name: element.Name,
		Code: element.Code, Description: element.Description,
	}}, facts.Elements)

	snapshot, err := problementity.BuildRewardSnapshot(facts)
	require.NoError(t, err)
	require.NoError(t, catalog.VerifyRewardSnapshot(ctx, snapshot))

	difficulty.Name = taxonomyIntegrationName("difficulty-updated")
	difficulty.ExpReward++
	require.NoError(t, difficulties.Update(ctx, difficulty))
	element.Name = taxonomyIntegrationName("element-updated")
	require.NoError(t, elements.Update(ctx, element))
	tag.Name = taxonomyIntegrationName("tag-updated")
	tag.Elements = []problementity.TagElement{{ID: element.ID, Name: element.Name, Code: element.Code}}
	require.NoError(t, tags.Update(ctx, tag))
	require.NoError(t, catalog.VerifyRewardSnapshot(ctx, snapshot))
	require.Equal(t, facts.Difficulty.Name, snapshot.DifficultyName)
	require.Equal(t, facts.Difficulty.BaseExperience, snapshot.BaseExperience)
	require.Equal(t, facts.Tags[0].Name, snapshot.Tags.Items[0].Name)
	require.Equal(t, facts.Elements[0].Name, snapshot.Elements.Items[0].Name)
}

func taxonomyIntegrationName(prefix string) string {
	return fmt.Sprintf("%s-%s", prefix, uuid.NewString()[:8])
}

func taxonomyIntegrationLevel() int {
	return int(uuid.New().ID()%800_000) + 100_000
}
