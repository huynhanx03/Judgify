package schemaextras

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestJudgifyAppendOnlyDDLIsDeterministicAndProtectsTheClosedCatalog(t *testing.T) {
	t.Parallel()

	first, err := JudgifyAppendOnlyDDL("public")
	require.NoError(t, err)
	second, err := JudgifyAppendOnlyDDL("public")
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Equal(t, 1, strings.Count(first, `CREATE FUNCTION "public"."judgify_reject_append_only_mutation"()`))
	require.Equal(t, 1, strings.Count(first, `USING ERRCODE = '55000'`))

	tables := AppendOnlyTables()
	require.Equal(t, []string{
		"audit_logs",
		"content_render_artifacts",
		"content_render_sources",
		"contest_content_revisions",
		"cultivation_catalog_revisions",
		"judge_worker_capabilities",
		"material_versions",
		"notification_campaign_interactions",
		"notification_campaign_versions",
		"operation_batches",
		"problem_versions",
		"progression_ledger_entries",
		"reward_rule_revisions",
		"submission_test_results",
		"trait_effect_revisions",
	}, tables)
	require.NotContains(t, tables, "test_cases", "the legacy compatibility table is not part of the current model")
	for _, table := range tables {
		require.Equal(t, 1, strings.Count(first, `CREATE TRIGGER "`+table+`_append_only"`))
		require.Equal(t, 1, strings.Count(first,
			`BEFORE UPDATE OR DELETE OR TRUNCATE ON "public"."`+table+`"`,
		))
	}

	tables[0] = "mutated"
	require.Equal(t, "audit_logs", AppendOnlyTables()[0], "catalog result must not alias package state")
}

func TestPostgreSQLAppendOnlyDDLRejectsUnsafeOrAmbiguousIdentifiers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		schema   string
		function string
		tables   []string
	}{
		{name: "schema", schema: `public"; DROP TABLE users; --`, function: "guard", tables: []string{"events"}},
		{name: "function", schema: "public", function: "Guard", tables: []string{"events"}},
		{name: "empty tables", schema: "public", function: "guard"},
		{name: "table", schema: "public", function: "guard", tables: []string{"events;"}},
		{name: "duplicate table", schema: "public", function: "guard", tables: []string{"events", "events"}},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := PostgreSQLAppendOnlyDDL(test.schema, test.function, test.tables...)
			require.Error(t, err)
		})
	}
}

func TestContestChildGuardUsesContestOwnershipWithoutCopiedTenantColumn(t *testing.T) {
	t.Parallel()

	ddl, err := JudgifyContestProblemDDL("public", 50)
	require.NoError(t, err)
	require.Contains(t, ddl, `NEW.contest_id IS DISTINCT FROM OLD.contest_id`)
	require.NotContains(t, ddl, `NEW.tenant_id`)
	require.Contains(t, ddl, `FROM "public"."contests" WHERE id = NEW.contest_id FOR UPDATE`)
}

func TestOutboxPayloadGuardOnlyAllowsTerminalSecurityEmailErasure(t *testing.T) {
	t.Parallel()

	ddl, err := JudgifyOutboxPayloadDDL("public")
	require.NoError(t, err)
	for _, invariant := range []string{
		`NEW.payload_expires_at IS DISTINCT FROM OLD.payload_expires_at`,
		`identity.security_email.password_reset.v1`,
		`identity.security_email.recovery_contact_verification.v1`,
		`OLD.state NOT IN ('pending', 'leased')`,
		`NEW.state NOT IN ('published', 'dead', 'cancelled')`,
		`BEFORE UPDATE OF payload, payload_expires_at, payload_erased_at ON "public"."outbox_events"`,
	} {
		require.Contains(t, ddl, invariant)
	}
	_, err = JudgifyOutboxPayloadDDL(`public"; DROP TABLE users; --`)
	require.Error(t, err)
}
