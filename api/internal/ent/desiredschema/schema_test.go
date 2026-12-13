package desiredschema

import (
	"context"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entschema "entgo.io/ent/dialect/sql/schema"
	"github.com/stretchr/testify/require"

	"github.com/huynhanx03/judgify/internal/ent/schemaextras"
)

func TestRuntimeCapabilityStorageBoundsAreDatabaseEnforced(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)

	wantTypes := map[string]map[string]string{
		"checker_profiles": {
			"checker_key":             "character varying(64)",
			"checker_version":         "character varying(64)",
			"implementation_checksum": "character varying(71)",
		},
		"judge_worker_instances": {
			"worker_key": "character varying(128)",
		},
		"judge_worker_capabilities": {
			"run_execution_protocol":    "character varying(128)",
			"runtime_key":               "character varying(64)",
			"runtime_profile_version":   "character varying(128)",
			"compiler_version":          "character varying(128)",
			"runtime_bootstrap_version": "character varying(128)",
			"compile_command_id":        "character varying(128)",
			"run_command_id":            "character varying(128)",
			"image_digest":              "character varying(71)",
			"manifest_version":          "character varying(128)",
			"manifest_checksum":         "character varying(71)",
			"supervisor_protocol":       "character varying(128)",
			"checker_key":               "character varying(64)",
			"checker_version":           "character varying(64)",
			"capability_profile_hash":   "character varying(71)",
			"smoke_checksum":            "character varying(71)",
		},
		"activated_judge_capabilities": {
			"compiler_version":          "character varying(128)",
			"runtime_bootstrap_version": "character varying(128)",
			"compile_command_id":        "character varying(128)",
			"run_command_id":            "character varying(128)",
		},
		"runtime_profiles": {
			"runtime_key":                "character varying(64)",
			"language":                   "character varying(64)",
			"display_name":               "character varying(128)",
			"profile_version":            "character varying(128)",
			"compiler_version":           "character varying(128)",
			"runtime_bootstrap_version":  "character varying(128)",
			"sandbox_image_digest":       "character varying(71)",
			"compile_command_id":         "character varying(128)",
			"run_command_id":             "character varying(128)",
			"default_compile_timeout_ms": "integer",
			"manifest_version":           "character varying(128)",
			"manifest_checksum":          "character varying(71)",
		},
	}
	for tableName, columns := range wantTypes {
		table := requireTable(t, state.tables, tableName)
		for columnName, wantType := range columns {
			column, ok := table.Column(columnName)
			require.Truef(t, ok, "table %q is missing column %q", tableName, columnName)
			require.Equalf(
				t, wantType, column.SchemaType[dialect.Postgres],
				"%s.%s must declare its bounded PostgreSQL storage type",
				tableName, columnName,
			)
		}
	}

	runtimeProfiles := requireTable(t, state.tables, "runtime_profiles")
	require.Equal(
		t,
		"default_compile_timeout_ms BETWEEN 1 AND 60000",
		runtimeProfiles.Annotation.Checks["runtime_profiles_default_compile_timeout_ms"],
		"compile timeout bounds must be enforced by PostgreSQL, not only by Ent validators",
	)
}

func TestNotificationCampaignVersionPinsItsOwnRenderIdentity(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)
	versions := requireTable(t, state.tables, "notification_campaign_versions")

	want := map[string]struct {
		columns    []string
		refTable   string
		refColumns []string
	}{
		"notification_campaign_versions_render_source_identity_fkey": {
			columns:    []string{"render_source_id", "id", "render_source_kind", "normalized_source_checksum"},
			refTable:   "content_render_sources",
			refColumns: []string{"id", "owner_content_id", "source_kind", "source_checksum"},
		},
		"notification_campaign_versions_render_artifact_identity_fkey": {
			columns:    []string{"render_artifact_id", "render_source_id", "render_source_kind", "normalized_source_checksum"},
			refTable:   "content_render_artifacts",
			refColumns: []string{"id", "render_source_id", "render_source_kind", "source_checksum"},
		},
	}
	for _, foreignKey := range versions.ForeignKeys {
		if foreignKey == nil {
			t.Fatal("campaign version contains a nil foreign key")
		}
		expected, ok := want[foreignKey.Symbol]
		if !ok {
			continue
		}
		require.Equal(t, expected.columns, columnNames(foreignKey.Columns))
		require.Equal(t, expected.refTable, foreignKey.RefTable.Name)
		require.Equal(t, expected.refColumns, columnNames(foreignKey.RefColumns))
		delete(want, foreignKey.Symbol)
	}
	require.Empty(t, want, "each campaign version must point to its exact source and rendered artifact")
}

func TestNotificationInboxUsesItsUserIDAsAccountForeignKey(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)
	inbox := requireTable(t, state.tables, "notification_inbox_states")
	users := requireTable(t, state.tables, "users")

	var matches []*entschema.ForeignKey
	for _, foreignKey := range inbox.ForeignKeys {
		if foreignKey != nil && foreignKey.RefTable == users {
			matches = append(matches, foreignKey)
		}
	}
	require.Len(t, matches, 1, "the inbox primary key must also reference its account")
	require.Equal(t, "notification_inbox_states_user_id_fkey", matches[0].Symbol)
	require.Equal(t, []string{"user_id"}, columnNames(matches[0].Columns))
	require.Equal(t, []string{"id"}, columnNames(matches[0].RefColumns))

	ddl, err := state.RelationalDDL(ctx)
	require.NoError(t, err)
	require.Contains(t, ddl, `CONSTRAINT "notification_inbox_states_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION`)
}

func TestWorkerCapabilityUsesOnlyExactBootCompositeForeignKey(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)
	worker := requireTable(t, state.tables, "judge_worker_instances")
	evidence := requireTable(t, state.tables, "judge_worker_capabilities")
	requireExactUniqueIndex(t, worker, []string{"id", "boot_id"})

	var workerForeignKeys []*entschema.ForeignKey
	for _, foreignKey := range evidence.ForeignKeys {
		if foreignKey != nil && foreignKey.RefTable == worker {
			workerForeignKeys = append(workerForeignKeys, foreignKey)
		}
	}
	require.Len(t, workerForeignKeys, 1, "a weaker single-column worker FK must not remain")
	require.Equal(t, "judge_worker_capabilities_worker_boot_fkey", workerForeignKeys[0].Symbol)
	require.Equal(t, []string{"worker_instance_id", "boot_id"}, columnNames(workerForeignKeys[0].Columns))
	require.Equal(t, []string{"id", "boot_id"}, columnNames(workerForeignKeys[0].RefColumns))
	require.Equal(t, entschema.NoAction, workerForeignKeys[0].OnUpdate)
	require.Equal(t, entschema.NoAction, workerForeignKeys[0].OnDelete)

	ddl, err := state.RelationalDDL(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(ddl, `CONSTRAINT "judge_worker_capabilities_worker_boot_fkey" FOREIGN KEY ("worker_instance_id", "boot_id") REFERENCES "judge_worker_instances" ("id", "boot_id") ON UPDATE NO ACTION ON DELETE NO ACTION`))
	require.NotContains(t, ddl, `FOREIGN KEY ("worker_instance_id") REFERENCES "judge_worker_instances" ("id")`)
}

func TestActivationProofUsesOnlyExactEvidenceCompositeForeignKey(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)
	evidence := requireTable(t, state.tables, "judge_worker_capabilities")
	activation := requireTable(t, state.tables, "activated_judge_capabilities")
	localNames := []string{
		"proof_evidence_id", "proof_worker_instance_id", "proof_boot_id",
		"run_execution_protocol", "runtime_key", "runtime_profile_version",
		"compiler_version", "runtime_bootstrap_version", "compile_command_id", "run_command_id",
		"image_digest", "manifest_version", "manifest_checksum", "supervisor_protocol",
		"checker_key", "checker_version", "capability_profile_hash",
		"checker_implementation_checksum", "smoke_checksum", "golden_checksum",
	}
	targetNames := append([]string{"id", "worker_instance_id", "boot_id"}, localNames[3:]...)
	requireExactUniqueIndex(t, evidence, targetNames)

	var evidenceForeignKeys []*entschema.ForeignKey
	for _, foreignKey := range activation.ForeignKeys {
		if foreignKey != nil && foreignKey.RefTable == evidence {
			evidenceForeignKeys = append(evidenceForeignKeys, foreignKey)
		}
	}
	require.Len(t, evidenceForeignKeys, 1, "a weaker evidence-ID-only FK must not remain")
	require.Equal(t, "activated_judge_capabilities_worker_evidence_fkey", evidenceForeignKeys[0].Symbol)
	require.Equal(t, localNames, columnNames(evidenceForeignKeys[0].Columns))
	require.Equal(t, targetNames, columnNames(evidenceForeignKeys[0].RefColumns))
	require.Equal(t, entschema.NoAction, evidenceForeignKeys[0].OnUpdate)
	require.Equal(t, entschema.NoAction, evidenceForeignKeys[0].OnDelete)

	ddl, err := state.RelationalDDL(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(ddl, `CONSTRAINT "activated_judge_capabilities_worker_evidence_fkey" FOREIGN KEY (`))
	require.NotContains(t, ddl, `FOREIGN KEY ("proof_evidence_id") REFERENCES "judge_worker_capabilities" ("id")`)
}

func TestContestProblemUsesExactProblemOwnedSnapshots(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)
	contestProblem := requireTable(t, state.tables, contestProblemsTable)

	want := map[string][]string{
		"contest_problems_problem_version_owner_fkey": {"problem_version_id", "problem_id"},
	}
	for symbol, columns := range want {
		var matches []*entschema.ForeignKey
		for _, foreignKey := range contestProblem.ForeignKeys {
			if foreignKey != nil && foreignKey.Symbol == symbol {
				matches = append(matches, foreignKey)
			}
		}
		require.Len(t, matches, 1, symbol)
		require.Equal(t, columns, columnNames(matches[0].Columns))
		require.Equal(t, entschema.NoAction, matches[0].OnUpdate)
		require.Equal(t, entschema.NoAction, matches[0].OnDelete)
	}
}

func TestExtendJudgeWorkerCapabilityIdentityFailsClosedAndIsIdempotent(t *testing.T) {
	t.Run("idempotent", func(t *testing.T) {
		tables := validWorkerCapabilityIdentityTables(t)
		require.NoError(t, extendJudgeWorkerCapabilityIdentity(tables))
		require.NoError(t, extendJudgeWorkerCapabilityIdentity(tables))
	})

	tests := []struct {
		name    string
		mutate  func([]*entschema.Table)
		wantErr string
	}{
		{
			name: "missing worker table",
			mutate: func(tables []*entschema.Table) {
				tables[0].Name = "other_workers"
			},
			wantErr: `expected exactly one table "judge_worker_instances", found 0`,
		},
		{
			name: "missing local boot column",
			mutate: func(tables []*entschema.Table) {
				tables[1].Columns = removeColumn(tables[1].Columns, "boot_id")
			},
			wantErr: `expected exactly one column "boot_id" on table "judge_worker_capabilities", found 0`,
		},
		{
			name: "missing exact target unique index",
			mutate: func(tables []*entschema.Table) {
				tables[0].Indexes = nil
			},
			wantErr: `expected exactly one unique index on table "judge_worker_instances" for columns (id, boot_id), found 0`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tables := validWorkerCapabilityIdentityTables(t)
			test.mutate(tables)
			require.ErrorContains(t, extendJudgeWorkerCapabilityIdentity(tables), test.wantErr)
		})
	}
}

func validWorkerCapabilityIdentityTables(t *testing.T) []*entschema.Table {
	t.Helper()
	worker := entschema.NewTable(judgeWorkerInstancesTable)
	worker.AddColumn(&entschema.Column{Name: "id"})
	worker.AddColumn(&entschema.Column{Name: "boot_id"})
	worker.AddIndex("judgeworkerinstance_id_boot_id", true, []string{"id", "boot_id"})
	evidence := entschema.NewTable(judgeWorkerEvidenceTable)
	evidence.AddColumn(&entschema.Column{Name: "worker_instance_id"})
	evidence.AddColumn(&entschema.Column{Name: "boot_id"})
	evidence.AddForeignKey(&entschema.ForeignKey{
		Symbol:   entWorkerEvidenceForeignKey,
		Columns:  requireColumns(t, evidence, "worker_instance_id"),
		RefTable: worker, RefColumns: requireColumns(t, worker, "id"),
		OnDelete: entschema.NoAction,
	})
	return []*entschema.Table{worker, evidence}
}

func TestLoadExtendsActualEntSchemaWithRenderSourceIdentity(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)

	source := requireTable(t, state.tables, contentRenderSourcesTable)
	artifact := requireTable(t, state.tables, contentRenderArtifactsTable)
	requireExactUniqueIndex(t, source, []string{"id", "source_kind", "source_checksum"})

	var single, composite []*entschema.ForeignKey
	for _, fk := range artifact.ForeignKeys {
		switch {
		case fk.Symbol == renderSourceIdentityForeignKey:
			composite = append(composite, fk)
		case fk.RefTable == source && strings.Join(columnNames(fk.Columns), ",") == "render_source_id":
			single = append(single, fk)
		}
	}
	require.Len(t, single, 1, "the Ent edge's single-column foreign key must remain present")
	require.Equal(t, []string{"id"}, columnNames(single[0].RefColumns))
	require.Len(t, composite, 1)
	require.Equal(t, []string{"render_source_id", "render_source_kind", "source_checksum"}, columnNames(composite[0].Columns))
	require.Same(t, source, composite[0].RefTable)
	require.Equal(t, []string{"id", "source_kind", "source_checksum"}, columnNames(composite[0].RefColumns))
	require.Equal(t, entschema.NoAction, composite[0].OnUpdate)
	require.Equal(t, entschema.NoAction, composite[0].OnDelete)

	ddl, err := state.DDL(ctx)
	require.NoError(t, err)
	require.NotContains(t, ddl, "-- atlas:pos ", "DDL must not leak checkout-specific Ent source paths")
	wantConstraint := `CONSTRAINT "content_render_artifacts_render_source_identity_fkey" FOREIGN KEY ("render_source_id", "render_source_kind", "source_checksum") REFERENCES "content_render_sources" ("id", "source_kind", "source_checksum") ON UPDATE NO ACTION ON DELETE NO ACTION`
	require.Equal(t, 1, strings.Count(ddl, wantConstraint))
	for _, constraint := range []string{
		`CONSTRAINT "content_render_source_nonzero_identity" CHECK (id <> '00000000-0000-0000-0000-000000000000'::uuid AND owner_content_id <> '00000000-0000-0000-0000-000000000000'::uuid AND (created_by IS NULL OR created_by <> '00000000-0000-0000-0000-000000000000'::uuid))`,
		`CONSTRAINT "content_render_source_nonzero_checksum" CHECK (source_checksum <> decode(repeat('00', 32), 'hex'))`,
		`CONSTRAINT "content_render_artifact_nonzero_identity" CHECK (id <> '00000000-0000-0000-0000-000000000000'::uuid AND render_source_id <> '00000000-0000-0000-0000-000000000000'::uuid AND (created_by IS NULL OR created_by <> '00000000-0000-0000-0000-000000000000'::uuid))`,
		`CONSTRAINT "content_render_artifact_nonzero_checksums" CHECK (source_checksum <> decode(repeat('00', 32), 'hex') AND (artifact_checksum IS NULL OR artifact_checksum <> decode(repeat('00', 32), 'hex')))`,
		`CONSTRAINT "content_render_artifact_renderer_version_bound" CHECK (octet_length(renderer_version) BETWEEN 1 AND 64 AND renderer_version ~ '^[a-z0-9._-]+$')`,
		`CONSTRAINT "content_render_artifact_sanitizer_policy_version_bound" CHECK (octet_length(sanitizer_policy_version) BETWEEN 1 AND 64 AND sanitizer_policy_version ~ '^[a-z0-9._-]+$')`,
		`CONSTRAINT "content_render_artifact_diagnostics_safe_codes" CHECK (diagnostics <@ '[{"code":"invalid_utf8"},{"code":"ambiguous_encoding"},{"code":"source_too_large"},{"code":"output_too_large"},{"code":"nesting_too_deep"},{"code":"render_rejected"}]'::jsonb AND NOT (diagnostics @? '$[*] ? (!(exists(@.code)))'))`,
	} {
		require.Equal(t, 1, strings.Count(ddl, constraint), "desired DDL must contain %s exactly once", constraint)
	}
	appendOnlyDDL, err := schemaextras.JudgifyAppendOnlyDDL("")
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(ddl, appendOnlyDDL), "desired DDL must contain the exact append-only block")

	relationalDDL, err := state.RelationalDDL(ctx)
	require.NoError(t, err)
	require.NotContains(t, relationalDDL, appendOnlyDDL)
	require.NotContains(t, relationalDDL, "judgify_reject_append_only_mutation")
	require.NotContains(t, relationalDDL, `CREATE VIEW "submission_run_execution"`, "Atlas OSS relational state must not contain unsupported view DDL")
	require.Contains(t, relationalDDL, wantConstraint)
	require.Contains(t, ddl, `CREATE VIEW "submission_run_execution"`, "the full migration state owns the execution view")
	require.Contains(t, ddl, `GRANT SELECT ON TABLE "submission_run_execution" TO judgify_api`)
	require.Contains(t, ddl, `CREATE TRIGGER outbox_event_payload_write_guard`)

	again, err := state.DDL(ctx)
	require.NoError(t, err)
	require.Equal(t, ddl, again, "DDL emission must be deterministic for one desired state")
}

func TestRankingSourceIndexesArePartOfDesiredSchema(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)
	ddl, err := state.RelationalDDL(ctx)
	require.NoError(t, err)

	indexes := []string{
		`CREATE INDEX "user_stats_total_exp_ranking_idx" ON "user_stats" ("total_exp" DESC, "user_id") WHERE "deleted_at" IS NULL`,
		`CREATE INDEX "user_stats_rating_ranking_idx" ON "user_stats" ("rating" DESC, "user_id") WHERE "deleted_at" IS NULL`,
		`CREATE INDEX "user_element_exps_ranking_idx" ON "user_element_exps" ("element_id", "exp" DESC, "user_id") WHERE "deleted_at" IS NULL`,
	}
	for _, index := range indexes {
		require.Equal(t, 1, strings.Count(ddl, index), "desired schema must declare each source index once")
	}
}

func TestContestChildrenResolveOrganizationThroughContest(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)

	children := []string{
		"contest_problems",
		"contest_registrations",
		"contest_announcements",
		"contest_clarifications",
		"contest_content_commands",
		"contest_content_revisions",
		"rating_sequence_slots",
	}
	for _, name := range children {
		table := requireTable(t, state.tables, name)
		_, hasTenant := table.Column("tenant_id")
		require.Falsef(t, hasTenant, "%s must inherit tenant scope through contests", name)
		_, hasCopiedContestTenant := table.Column("contest_tenant_id")
		require.Falsef(t, hasCopiedContestTenant, "%s must not copy the contest tenant", name)
	}
	for _, name := range children[:6] {
		_, hasContest := requireTable(t, state.tables, name).Column("contest_id")
		require.Truef(t, hasContest, "%s must reference its owning contest", name)
	}
}

func TestExtendContentRenderIdentityFailsClosed(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func([]*entschema.Table)
		wantErr string
	}{
		{
			name: "missing artifact table",
			mutate: func(tables []*entschema.Table) {
				tables[1].Name = "other_artifacts"
			},
			wantErr: `expected exactly one table "content_render_artifacts", found 0`,
		},
		{
			name: "ambiguous source table",
			mutate: func(tables []*entschema.Table) {
				tables[1] = tables[0]
			},
			wantErr: `expected exactly one table "content_render_sources", found 2`,
		},
		{
			name: "missing artifact column",
			mutate: func(tables []*entschema.Table) {
				artifact := tables[1]
				artifact.Columns = removeColumn(artifact.Columns, "render_source_kind")
			},
			wantErr: `expected exactly one column "render_source_kind" on table "content_render_artifacts", found 0`,
		},
		{
			name: "ambiguous artifact column",
			mutate: func(tables []*entschema.Table) {
				tables[1].Columns = append(tables[1].Columns, &entschema.Column{Name: "source_checksum"})
			},
			wantErr: `expected exactly one column "source_checksum" on table "content_render_artifacts", found 2`,
		},
		{
			name: "missing exact referenced unique index",
			mutate: func(tables []*entschema.Table) {
				source := tables[0]
				source.Indexes[0].Columns = append(source.Indexes[0].Columns, &entschema.Column{Name: "owner_content_id"})
			},
			wantErr: `expected exactly one unique index on table "content_render_sources" for columns (id, source_kind, source_checksum), found 0`,
		},
		{
			name: "ambiguous referenced unique index",
			mutate: func(tables []*entschema.Table) {
				source := tables[0]
				duplicate := *source.Indexes[0]
				source.Indexes = append(source.Indexes, &duplicate)
			},
			wantErr: `expected exactly one unique index on table "content_render_sources" for columns (id, source_kind, source_checksum), found 2`,
		},
		{
			name: "duplicate symbol",
			mutate: func(tables []*entschema.Table) {
				tables[1].ForeignKeys = append(tables[1].ForeignKeys, &entschema.ForeignKey{Symbol: renderSourceIdentityForeignKey})
			},
			wantErr: `foreign key symbol "content_render_artifacts_render_source_identity_fkey" already exists`,
		},
		{
			name: "duplicate tuple under another symbol",
			mutate: func(tables []*entschema.Table) {
				source, artifact := tables[0], tables[1]
				artifact.ForeignKeys = append(artifact.ForeignKeys, &entschema.ForeignKey{
					Symbol:     "same_tuple_other_name",
					Columns:    requireColumns(t, artifact, "render_source_id", "render_source_kind", "source_checksum"),
					RefTable:   source,
					RefColumns: requireColumns(t, source, "id", "source_kind", "source_checksum"),
				})
			},
			wantErr: `composite foreign key tuple already exists as "same_tuple_other_name"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tables := validContentRenderTables(t)
			test.mutate(tables)

			err := extendContentRenderIdentity(tables)
			require.ErrorContains(t, err, test.wantErr)
		})
	}
}

func TestLoadExtendsProblemRenderArtifactIdentity(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)
	ddl, err := state.DDL(ctx)
	require.NoError(t, err)

	foreignKeys := []compositeForeignKey{{
		symbol:     "problems_render_artifact_fkey",
		table:      problemsTable,
		columns:    []string{"render_artifact_id"},
		refTable:   contentRenderArtifactsTable,
		refColumns: []string{"id"},
	}}
	for _, expected := range foreignKeys {
		expected := expected
		t.Run(expected.symbol, func(t *testing.T) {
			table := requireTable(t, state.tables, expected.table)
			refTable := requireTable(t, state.tables, expected.refTable)
			require.Equal(t, expected.refColumns, columnNames(refTable.PrimaryKey))

			var matches []*entschema.ForeignKey
			for _, foreignKey := range table.ForeignKeys {
				if foreignKey != nil && foreignKey.Symbol == expected.symbol {
					matches = append(matches, foreignKey)
				}
			}
			require.Len(t, matches, 1)
			require.Equal(t, expected.columns, columnNames(matches[0].Columns))
			require.Same(t, refTable, matches[0].RefTable)
			require.Equal(t, expected.refColumns, columnNames(matches[0].RefColumns))
			require.Equal(t, entschema.NoAction, matches[0].OnUpdate)
			require.Equal(t, entschema.NoAction, matches[0].OnDelete)

			constraint := `CONSTRAINT "` + expected.symbol + `" FOREIGN KEY ("` +
				strings.Join(expected.columns, `", "`) + `") REFERENCES "` +
				expected.refTable + `" ("` + strings.Join(expected.refColumns, `", "`) +
				`") ON UPDATE NO ACTION ON DELETE NO ACTION`
			require.Equal(t, 1, strings.Count(ddl, constraint))
		})
	}
}

func TestLoadExtendsActualEntSchemaWithEveryMaterialIdentity(t *testing.T) {
	t.Chdir("../../..")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	state, err := Load(ctx)
	require.NoError(t, err)
	ddl, err := state.DDL(ctx)
	require.NoError(t, err)

	foreignKeys := materialIdentityForeignKeys()
	require.Len(t, foreignKeys, 3, "the reviewed material identity catalog must remain closed")
	for _, expected := range foreignKeys {
		table := requireTable(t, state.tables, expected.table)
		refTable := requireTable(t, state.tables, expected.refTable)
		requireExactUniqueIndex(t, refTable, expected.refColumns)

		var matches []*entschema.ForeignKey
		for _, foreignKey := range table.ForeignKeys {
			if foreignKey != nil && foreignKey.Symbol == expected.symbol {
				matches = append(matches, foreignKey)
			}
		}
		require.Len(t, matches, 1, expected.symbol)
		require.Equal(t, expected.columns, columnNames(matches[0].Columns))
		require.Same(t, refTable, matches[0].RefTable)
		require.Equal(t, expected.refColumns, columnNames(matches[0].RefColumns))
		require.Equal(t, entschema.NoAction, matches[0].OnUpdate)
		require.Equal(t, entschema.NoAction, matches[0].OnDelete)

		constraint := `CONSTRAINT "` + expected.symbol + `" FOREIGN KEY ("` +
			strings.Join(expected.columns, `", "`) + `") REFERENCES "` +
			expected.refTable + `" ("` + strings.Join(expected.refColumns, `", "`) +
			`") ON UPDATE NO ACTION ON DELETE NO ACTION`
		require.Equal(t, 1, strings.Count(ddl, constraint))
	}
}

func TestLoadHonorsAlreadyCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Load(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

func validContentRenderTables(t *testing.T) []*entschema.Table {
	t.Helper()
	source := entschema.NewTable(contentRenderSourcesTable)
	for _, name := range []string{"id", "source_kind", "source_checksum", "owner_content_id"} {
		source.AddColumn(&entschema.Column{Name: name})
	}
	source.AddIndex("source_identity", true, []string{"id", "source_kind", "source_checksum"})

	artifact := entschema.NewTable(contentRenderArtifactsTable)
	for _, name := range []string{"id", "render_source_id", "render_source_kind", "source_checksum"} {
		artifact.AddColumn(&entschema.Column{Name: name})
	}
	artifact.AddForeignKey(&entschema.ForeignKey{
		Symbol:     "ent_single_source_fk",
		Columns:    requireColumns(t, artifact, "render_source_id"),
		RefTable:   source,
		RefColumns: requireColumns(t, source, "id"),
		OnDelete:   entschema.NoAction,
	})
	return []*entschema.Table{source, artifact}
}

func requireTable(t *testing.T, tables []*entschema.Table, name string) *entschema.Table {
	t.Helper()
	var matches []*entschema.Table
	for _, table := range tables {
		if table != nil && table.Name == name {
			matches = append(matches, table)
		}
	}
	require.Len(t, matches, 1)
	return matches[0]
}

func requireColumns(t *testing.T, table *entschema.Table, names ...string) []*entschema.Column {
	t.Helper()
	columns := make([]*entschema.Column, 0, len(names))
	for _, name := range names {
		column, ok := table.Column(name)
		require.Truef(t, ok, "missing test fixture column %q", name)
		columns = append(columns, column)
	}
	return columns
}

func requireExactUniqueIndex(t *testing.T, table *entschema.Table, names []string) {
	t.Helper()
	var matches int
	for _, index := range table.Indexes {
		if index.Unique && strings.Join(columnNames(index.Columns), ",") == strings.Join(names, ",") {
			matches++
		}
	}
	require.Equal(t, 1, matches)
}

func removeColumn(columns []*entschema.Column, name string) []*entschema.Column {
	kept := columns[:0]
	for _, column := range columns {
		if column.Name != name {
			kept = append(kept, column)
		}
	}
	return kept
}

func columnNames(columns []*entschema.Column) []string {
	names := make([]string, 0, len(columns))
	for _, column := range columns {
		if column == nil {
			names = append(names, "<nil>")
			continue
		}
		names = append(names, column.Name)
	}
	return names
}
