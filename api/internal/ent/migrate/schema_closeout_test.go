package migration

import (
	"regexp"
	"strings"
	"testing"

	"github.com/huynhanx03/judgify/internal/ent/schemaextras"
	migrationfiles "github.com/huynhanx03/judgify/migration"
)

const schemaCloseoutMigration = "20261206000000_schema_closeout.sql"

func TestFreshSchemaCloseoutReplacesLegacySubmissionStorage(t *testing.T) {
	t.Parallel()

	sql := canonicalPublicSchemaSQL(readSchemaCloseoutMigration(t))
	for _, legacyTable := range []string{
		"judge_attempts",
		"judge_specs",
		"submission_judgements",
		"user_problem_solve_transitions",
		"solve_reward_processed_transitions",
		"user_reward_profile_revisions",
		"user_reward_profile_traits",
	} {
		if strings.Contains(sql, `CREATE TABLE "public"."`+legacyTable+`"`) ||
			strings.Contains(sql, `CREATE TABLE "`+legacyTable+`"`) {
			t.Errorf("fresh schema closeout creates obsolete table %q", legacyTable)
		}
	}

	for _, required := range []string{
		`CREATE TABLE "public"."submission_runs"`,
		`CREATE TABLE "public"."submission_test_results"`,
		`CREATE VIEW "submission_run_execution"`,
		`run.run_number,`,
		`run.execution_checksum,`,
		`DROP TABLE "judge_specs"`,
		`DROP TABLE "submission_judgements"`,
	} {
		if !strings.Contains(sql, required) {
			t.Errorf("fresh schema closeout is missing run-centric contract %q", required)
		}
	}
	for _, alias := range []string{
		"run.run_number AS generation",
		"run.execution_checksum AS spec_checksum",
		"run.id AS job_id",
	} {
		if strings.Contains(sql, alias) {
			t.Errorf("submission execution projection retains legacy alias %q", alias)
		}
	}
}

func TestFreshSchemaCloseoutKeepsGlobalProgressionAndDailyRankingIndexes(t *testing.T) {
	t.Parallel()

	sql := canonicalPublicSchemaSQL(readSchemaCloseoutMigration(t))
	for _, required := range []string{
		`ALTER TABLE "public"."progression_ledger_entries"`,
		`DROP COLUMN "source_transition_id"`,
		`DROP COLUMN "last_transition_id"`,
		`CREATE TABLE "public"."ranking_entries"`,
		`user_stats_total_exp_ranking_idx`,
		`user_stats_rating_ranking_idx`,
		`user_element_exps_ranking_idx`,
	} {
		if !strings.Contains(sql, required) {
			t.Errorf("fresh schema closeout is missing approved global/ranking contract %q", required)
		}
	}
	for _, obsolete := range []string{
		`ADD COLUMN "source_transition_id"`,
		`ADD COLUMN "last_transition_id"`,
	} {
		if strings.Contains(sql, obsolete) {
			t.Fatalf("fresh schema closeout restores transition identity with %q", obsolete)
		}
	}
}

func TestFreshSchemaCloseoutRebuildsNotificationStorageWithoutFanoutTables(t *testing.T) {
	t.Parallel()

	sql := canonicalPublicSchemaSQL(readSchemaCloseoutMigration(t))
	for _, legacyTable := range []string{
		"notification_campaign_confirmations",
		"notification_campaign_explicit_users",
		"notification_campaign_recipients",
		"notification_campaign_revisions",
	} {
		if !strings.Contains(sql, `DROP TABLE IF EXISTS "`+legacyTable+`" CASCADE`) {
			t.Errorf("fresh schema closeout does not remove legacy table %q", legacyTable)
		}
		if strings.Contains(sql, `CREATE TABLE "public"."`+legacyTable+`"`) {
			t.Errorf("fresh schema closeout recreates legacy table %q", legacyTable)
		}
	}
	for _, required := range []string{
		`CREATE TABLE "public"."notifications"`,
		`CREATE TABLE "public"."notification_campaigns"`,
		`CREATE TABLE "public"."notification_campaign_versions"`,
		`CREATE TABLE "public"."notification_campaign_interactions"`,
		`CREATE TABLE "public"."notification_campaign_stats"`,
		`notification_inbox_states_user_id_fkey`,
		`notification_campaign_versions_render_source_identity_fkey`,
		`notification_campaign_versions_render_artifact_identity_fkey`,
		`CREATE UNIQUE INDEX "notificationcampaigninteraction_campaign_id_user_id_type" ON "public"."notification_campaign_interactions"`,
		`CREATE TRIGGER "notification_campaign_interactions_append_only"`,
		`CREATE TRIGGER "notification_campaign_versions_append_only"`,
	} {
		if !strings.Contains(sql, required) {
			t.Errorf("fresh schema closeout is missing notification contract %q", required)
		}
	}
}

func TestFreshSchemaCloseoutMatchesAppendOnlyAndExecutionViewDefinitions(t *testing.T) {
	t.Parallel()

	sql := readSchemaCloseoutMigration(t)
	appendOnly, err := schemaextras.JudgifyAppendOnlyDDL("")
	if err != nil {
		t.Fatalf("build append-only DDL: %v", err)
	}
	if count := strings.Count(sql, appendOnly); count != 1 {
		t.Fatalf("append-only DDL occurs %d times, want one", count)
	}
	acl, err := schemaextras.JudgifyAppendOnlyACLDDL("")
	if err != nil {
		t.Fatalf("build append-only ACL DDL: %v", err)
	}
	if count := strings.Count(sql, acl); count != 1 {
		t.Fatalf("append-only ACL DDL occurs %d times, want one", count)
	}
	for _, column := range []string{
		"run.run_number,",
		"run.execution_checksum,",
	} {
		if !strings.Contains(sql, column) {
			t.Errorf("worker execution view is missing current column expression %q", column)
		}
	}
	for _, alias := range []string{
		"run.run_number AS generation",
		"run.execution_checksum AS spec_checksum",
		"run.id AS job_id",
	} {
		if strings.Contains(sql, alias) {
			t.Errorf("worker execution view retains legacy alias %q", alias)
		}
	}
}

func readSchemaCloseoutMigration(t *testing.T) string {
	t.Helper()

	data, err := migrationfiles.Embedded.ReadFile(schemaCloseoutMigration)
	if err != nil {
		t.Fatalf("read fresh schema closeout migration: %v", err)
	}
	return string(data)
}

// canonicalPublicSchemaSQL normalizes Atlas' equivalent renderings for the
// configured public search_path so foundation migration tests remain stable.
func canonicalPublicSchemaSQL(sql string) string {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`CREATE TABLE "([^"]+)" \(`),
		regexp.MustCompile(`ALTER TABLE "([^"]+)" `),
		regexp.MustCompile(`REFERENCES "([^"]+)" \(`),
		regexp.MustCompile(`(CREATE(?: UNIQUE)? INDEX "[^"]+" ON) "([^"]+)" \(`),
	}
	sql = patterns[0].ReplaceAllString(sql, `CREATE TABLE "public"."$1" (`)
	sql = patterns[1].ReplaceAllString(sql, `ALTER TABLE "public"."$1" `)
	sql = patterns[2].ReplaceAllString(sql, `REFERENCES "public"."$1" (`)
	return patterns[3].ReplaceAllString(sql, `$1 "public"."$2" (`)
}
