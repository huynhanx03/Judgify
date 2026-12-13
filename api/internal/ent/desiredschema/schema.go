// Package desiredschema builds the complete Atlas desired state for Judgify.
package desiredschema

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	entdialect "entgo.io/ent/dialect"
	entschema "entgo.io/ent/dialect/sql/schema"
	"entgo.io/ent/entc"
	"entgo.io/ent/entc/gen"

	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ent/schemaextras"
)

const (
	entSchemaPath = "./internal/ent/schema"

	contentRenderSourcesTable         = "content_render_sources"
	contentRenderArtifactsTable       = "content_render_artifacts"
	materialsTable                    = "materials"
	materialVersionsTable             = "material_versions"
	problemsTable                     = "problems"
	problemVersionsTable              = "problem_versions"
	usersTable                        = "users"
	userAttributeValuesTable          = "user_attribute_values"
	rankingEntriesTable               = "ranking_entries"
	contestProblemsTable              = "contest_problems"
	contestAnnouncementsTable         = "contest_announcements"
	contestClarificationsTable        = "contest_clarifications"
	contestContentRevisionsTable      = "contest_content_revisions"
	contestRegistrationsTable         = "contest_registrations"
	judgeWorkerInstancesTable         = "judge_worker_instances"
	judgeWorkerEvidenceTable          = "judge_worker_capabilities"
	activatedCapabilityTable          = "activated_judge_capabilities"
	submissionsTable                  = "submissions"
	submissionRunsTable               = "submission_runs"
	userProblemSolvesTable            = "user_problem_solves"
	notificationCampaignsTable        = "notification_campaigns"
	notificationCampaignVersionsTable = "notification_campaign_versions"
	notificationInboxStatesTable      = "notification_inbox_states"

	renderSourceIdentityForeignKey  = "content_render_artifacts_render_source_identity_fkey"
	workerBootIdentityForeignKey    = "judge_worker_capabilities_worker_boot_fkey"
	entWorkerEvidenceForeignKey     = "judge_worker_capabilities_judge_worker_instances_capabilities"
	activationProofForeignKey       = "activated_judge_capabilities_worker_evidence_fkey"
	entActivationEvidenceForeignKey = "activated_judge_capabilities_judge_worker_capabilities_activations"
	postgresVersion                 = "16"
)

var (
	artifactIdentityColumns = []string{"render_source_id", "render_source_kind", "source_checksum"}
	sourceIdentityColumns   = []string{"id", "source_kind", "source_checksum"}
)

// State is the validated, complete desired schema consumed by Atlas.
type State struct {
	tables []*entschema.Table
}

// entc.LoadGraph writes into a hardcoded ".entc" directory next to the working
// directory and removes that whole directory on the way out, with a temp file
// name that only has one-second resolution. Concurrent loads therefore delete
// each other's sources. The Ent schema cannot change inside a running process,
// so serialise the load and reuse the graph. Callers still get freshly built
// tables from graph.Tables(), so no state is shared between them.
var (
	entGraphMutex sync.Mutex
	entGraphValue *gen.Graph
	entGraphErr   error
	entGraphDone  bool
)

func loadEntGraph() (*gen.Graph, error) {
	entGraphMutex.Lock()
	defer entGraphMutex.Unlock()
	if !entGraphDone {
		entGraphValue, entGraphErr = entc.LoadGraph(entSchemaPath, &gen.Config{})
		entGraphDone = true
	}
	return entGraphValue, entGraphErr
}

// Load reads the pinned Ent schema graph and adds constraints Ent cannot express.
// It must be called from the API module root so entSchemaPath resolves to the
// same package used by the normal Ent and Atlas authoring workflows.
func Load(ctx context.Context) (*State, error) {
	if ctx == nil {
		return nil, errors.New("nil context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	graph, err := loadEntGraph()
	if err != nil {
		return nil, fmt.Errorf("desired schema: load Ent graph %q: %w", entSchemaPath, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tables, err := graph.Tables()
	if err != nil {
		return nil, fmt.Errorf("desired schema: build Ent tables: %w", err)
	}
	if err := extendContentRenderIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendMaterialIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendContestContentIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendProblemIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendContestProblemIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendSubmissionJudgeIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendRankingEntryIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendJudgeWorkerCapabilityIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendActivationEvidenceIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendNotificationCampaignIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendNotificationCampaignVersionIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	if err := extendNotificationInboxIdentity(tables); err != nil {
		return nil, fmt.Errorf("desired schema: %w", err)
	}
	return &State{tables: tables}, nil
}

// extendNotificationInboxIdentity keeps the inbox's user_id primary key as its
// only identity column while enforcing that it belongs to an existing account.
func extendNotificationInboxIdentity(tables []*entschema.Table) error {
	inbox, err := exactTable(tables, notificationInboxStatesTable)
	if err != nil {
		return err
	}
	users, err := exactTable(tables, usersTable)
	if err != nil {
		return err
	}
	inboxUserID, err := exactColumns(inbox, []string{"user_id"})
	if err != nil {
		return err
	}
	userID, err := exactColumns(users, []string{"id"})
	if err != nil {
		return err
	}
	for _, foreignKey := range inbox.ForeignKeys {
		if foreignKey == nil {
			return fmt.Errorf("table %q contains a nil foreign key", inbox.Name)
		}
		if foreignKey.Symbol == "notification_inbox_states_user_id_fkey" ||
			(foreignKey.RefTable == users && equalColumnNames(foreignKey.Columns, []string{"user_id"})) {
			return fmt.Errorf("notification inbox user foreign key already exists")
		}
	}
	inbox.AddForeignKey(&entschema.ForeignKey{
		Symbol:     "notification_inbox_states_user_id_fkey",
		Columns:    inboxUserID,
		RefTable:   users,
		RefColumns: userID,
		OnUpdate:   entschema.NoAction,
		OnDelete:   entschema.NoAction,
	})
	return nil
}

// extendNotificationCampaignVersionIdentity binds each immutable campaign
// version to its exact render source and artifact, including the source owner
// and checksum so a version cannot mix content from another campaign version.
func extendNotificationCampaignVersionIdentity(tables []*entschema.Table) error {
	return addCompositeForeignKeys(tables, []compositeForeignKey{
		{
			symbol:     "notification_campaign_versions_render_source_identity_fkey",
			table:      notificationCampaignVersionsTable,
			columns:    []string{"render_source_id", "id", "render_source_kind", "normalized_source_checksum"},
			refTable:   contentRenderSourcesTable,
			refColumns: []string{"id", "owner_content_id", "source_kind", "source_checksum"},
		},
		{
			symbol:     "notification_campaign_versions_render_artifact_identity_fkey",
			table:      notificationCampaignVersionsTable,
			columns:    []string{"render_artifact_id", "render_source_id", "render_source_kind", "normalized_source_checksum"},
			refTable:   contentRenderArtifactsTable,
			refColumns: []string{"id", "render_source_id", "render_source_kind", "source_checksum"},
		},
	})
}

// extendNotificationCampaignIdentity prevents a campaign from pointing at a
// version owned by another campaign. Ent's edge models only the version ID;
// the composite key binds that pointer to the same parent row.
func extendNotificationCampaignIdentity(tables []*entschema.Table) error {
	campaigns, err := exactTable(tables, notificationCampaignsTable)
	if err != nil {
		return err
	}
	versions, err := exactTable(tables, notificationCampaignVersionsTable)
	if err != nil {
		return err
	}
	localColumns, err := exactColumns(campaigns, []string{"current_version_id", "id"})
	if err != nil {
		return err
	}
	versionColumns, err := exactColumns(versions, []string{"id", "campaign_id"})
	if err != nil {
		return err
	}
	if err := validateExactUniqueIndex(versions, []string{"id", "campaign_id"}); err != nil {
		return err
	}
	var entForeignKey *entschema.ForeignKey
	for _, foreignKey := range campaigns.ForeignKeys {
		if foreignKey == nil {
			return fmt.Errorf("table %q contains a nil foreign key", campaigns.Name)
		}
		if foreignKey.RefTable != versions {
			continue
		}
		if !equalColumnNames(foreignKey.Columns, []string{"current_version_id"}) ||
			!equalColumnNames(foreignKey.RefColumns, []string{"id"}) || entForeignKey != nil {
			return fmt.Errorf("unexpected current campaign version foreign key")
		}
		entForeignKey = foreignKey
	}
	if entForeignKey != nil {
		foreignKeys := campaigns.ForeignKeys[:0]
		for _, foreignKey := range campaigns.ForeignKeys {
			if foreignKey != entForeignKey {
				foreignKeys = append(foreignKeys, foreignKey)
			}
		}
		campaigns.ForeignKeys = foreignKeys
	}
	campaigns.AddForeignKey(&entschema.ForeignKey{
		Symbol:     "notification_campaigns_current_version_owner_fkey",
		Columns:    localColumns,
		RefTable:   versions,
		RefColumns: versionColumns,
		OnUpdate:   entschema.NoAction,
		OnDelete:   entschema.NoAction,
	})
	stats, err := exactTable(tables, "notification_campaign_stats")
	if err != nil {
		return err
	}
	statsCampaignID, err := exactColumns(stats, []string{"campaign_id"})
	if err != nil {
		return err
	}
	campaignID, err := exactColumns(campaigns, []string{"id"})
	if err != nil {
		return err
	}
	stats.AddForeignKey(&entschema.ForeignKey{
		Symbol:     "notification_campaign_stats_campaign_id_fkey",
		Columns:    statsCampaignID,
		RefTable:   campaigns,
		RefColumns: campaignID,
		OnUpdate:   entschema.NoAction,
		OnDelete:   entschema.NoAction,
	})
	return nil
}

func extendActivationEvidenceIdentity(tables []*entschema.Table) error {
	evidence, err := exactTable(tables, judgeWorkerEvidenceTable)
	if err != nil {
		return err
	}
	activation, err := exactTable(tables, activatedCapabilityTable)
	if err != nil {
		return err
	}
	localNames := []string{
		"proof_evidence_id", "proof_worker_instance_id", "proof_boot_id",
		"run_execution_protocol", "runtime_key", "runtime_profile_version",
		"compiler_version", "runtime_bootstrap_version", "compile_command_id", "run_command_id",
		"image_digest", "manifest_version", "manifest_checksum", "supervisor_protocol",
		"checker_key", "checker_version", "capability_profile_hash",
		"checker_implementation_checksum", "smoke_checksum", "golden_checksum",
	}
	targetNames := []string{
		"id", "worker_instance_id", "boot_id",
		"run_execution_protocol", "runtime_key", "runtime_profile_version",
		"compiler_version", "runtime_bootstrap_version", "compile_command_id", "run_command_id",
		"image_digest", "manifest_version", "manifest_checksum", "supervisor_protocol",
		"checker_key", "checker_version", "capability_profile_hash",
		"checker_implementation_checksum", "smoke_checksum", "golden_checksum",
	}
	localColumns, err := exactColumns(activation, localNames)
	if err != nil {
		return err
	}
	targetColumns, err := exactColumns(evidence, targetNames)
	if err != nil {
		return err
	}
	if err := validateExactUniqueIndex(evidence, targetNames); err != nil {
		return err
	}

	var entSingle, exactComposite *entschema.ForeignKey
	for _, foreignKey := range activation.ForeignKeys {
		if foreignKey == nil {
			return fmt.Errorf("table %q contains a nil foreign key", activation.Name)
		}
		if foreignKey.RefTable != evidence {
			continue
		}
		switch foreignKey.Symbol {
		case entActivationEvidenceForeignKey:
			if entSingle != nil || !equalColumnNames(foreignKey.Columns, []string{"proof_evidence_id"}) ||
				!equalColumnNames(foreignKey.RefColumns, []string{"id"}) {
				return fmt.Errorf("unexpected Ent activation evidence foreign key shape")
			}
			entSingle = foreignKey
		case activationProofForeignKey:
			if exactComposite != nil || !equalColumnNames(foreignKey.Columns, localNames) ||
				!equalColumnNames(foreignKey.RefColumns, targetNames) {
				return fmt.Errorf("unexpected activation proof foreign key shape")
			}
			exactComposite = foreignKey
		default:
			return fmt.Errorf("unexpected activation evidence foreign key %q", foreignKey.Symbol)
		}
	}
	if exactComposite != nil {
		if entSingle != nil {
			return fmt.Errorf("exact activation proof foreign key coexists with weaker Ent foreign key")
		}
		return nil
	}
	if entSingle == nil {
		return fmt.Errorf("expected exactly one Ent activation evidence foreign key, found 0")
	}
	entSingle.Symbol = activationProofForeignKey
	entSingle.Columns = localColumns
	entSingle.RefColumns = targetColumns
	entSingle.OnUpdate = entschema.NoAction
	entSingle.OnDelete = entschema.NoAction
	return nil
}

// extendJudgeWorkerCapabilityIdentity replaces Ent's edge-derived
// single-column reference with the boot-bound identity. Keeping both would
// leave a weaker relational contract available to schema consumers.
func extendJudgeWorkerCapabilityIdentity(tables []*entschema.Table) error {
	worker, err := exactTable(tables, judgeWorkerInstancesTable)
	if err != nil {
		return err
	}
	evidence, err := exactTable(tables, judgeWorkerEvidenceTable)
	if err != nil {
		return err
	}
	localNames := []string{"worker_instance_id", "boot_id"}
	targetNames := []string{"id", "boot_id"}
	localColumns, err := exactColumns(evidence, localNames)
	if err != nil {
		return err
	}
	targetColumns, err := exactColumns(worker, targetNames)
	if err != nil {
		return err
	}
	if err := validateExactUniqueIndex(worker, targetNames); err != nil {
		return err
	}

	var entSingle, exactComposite *entschema.ForeignKey
	for _, foreignKey := range evidence.ForeignKeys {
		if foreignKey == nil {
			return fmt.Errorf("table %q contains a nil foreign key", evidence.Name)
		}
		if foreignKey.RefTable != worker {
			continue
		}
		switch foreignKey.Symbol {
		case entWorkerEvidenceForeignKey:
			if entSingle != nil || !equalColumnNames(foreignKey.Columns, []string{"worker_instance_id"}) ||
				!equalColumnNames(foreignKey.RefColumns, []string{"id"}) {
				return fmt.Errorf("unexpected Ent worker evidence foreign key shape")
			}
			entSingle = foreignKey
		case workerBootIdentityForeignKey:
			if exactComposite != nil || !equalColumnNames(foreignKey.Columns, localNames) ||
				!equalColumnNames(foreignKey.RefColumns, targetNames) {
				return fmt.Errorf("unexpected exact worker boot foreign key shape")
			}
			exactComposite = foreignKey
		default:
			return fmt.Errorf("unexpected worker evidence foreign key %q", foreignKey.Symbol)
		}
	}
	if exactComposite != nil {
		if entSingle != nil {
			return fmt.Errorf("exact worker boot foreign key coexists with weaker Ent foreign key")
		}
		return nil
	}
	if entSingle == nil {
		return fmt.Errorf("expected exactly one Ent worker evidence foreign key, found 0")
	}
	// Mutating the edge-derived object preserves Ent's graph ownership while
	// making the emitted relational contract exact. Reapplying is idempotent.
	entSingle.Symbol = workerBootIdentityForeignKey
	entSingle.Columns = localColumns
	entSingle.RefColumns = targetColumns
	entSingle.OnUpdate = entschema.NoAction
	entSingle.OnDelete = entschema.NoAction
	return nil
}

// RelationalDDL emits the PostgreSQL 18 tables, indexes, checks, and foreign
// keys that Atlas can round-trip through its dev database. PostgreSQL
// functions and triggers intentionally stay out of this representation:
// Atlas OSS does not model them, and applying them while Atlas constructs both
// the current and desired states would create the same function twice.
func (state *State) RelationalDDL(ctx context.Context) (string, error) {
	if ctx == nil {
		return "", errors.New("nil context")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if state == nil || state.tables == nil {
		return "", errors.New("desired schema: uninitialized state")
	}
	ddl, err := entschema.DDL(ctx, entschema.DDLArgs{
		Dialect: entdialect.Postgres,
		Version: postgresVersion,
		Tables:  state.tables,
	})
	if err != nil {
		return "", fmt.Errorf("desired schema: emit PostgreSQL %s DDL: %w", postgresVersion, err)
	}
	ddl = strings.TrimSpace(stripAtlasPositionDirectives(ddl))
	return ddl + "\n\n" + rankingSourceIndexesDDL + "\n\n" + rankingEntryDeferredUniquenessDDL + "\n", nil
}

const rankingSourceIndexesDDL = `CREATE INDEX "user_stats_total_exp_ranking_idx" ON "user_stats" ("total_exp" DESC, "user_id") WHERE "deleted_at" IS NULL;
CREATE INDEX "user_stats_rating_ranking_idx" ON "user_stats" ("rating" DESC, "user_id") WHERE "deleted_at" IS NULL;
CREATE INDEX "user_element_exps_ranking_idx" ON "user_element_exps" ("element_id", "exp" DESC, "user_id") WHERE "deleted_at" IS NULL;`

const rankingEntryDeferredUniquenessDDL = `ALTER TABLE "ranking_entries"
  ADD CONSTRAINT "ranking_entries_board_user_key"
  UNIQUE ("board", "user_id") DEFERRABLE INITIALLY DEFERRED;`

// extendRankingEntryIdentity gives each displayed slot its actual relational
// identity. Ent still uses the UUID as its entity lookup key, so retain a
// unique index on id while PostgreSQL owns the board/position primary key.
// The board/user uniqueness is emitted separately as a deferred constraint:
// a refresh can then exchange two users' positions in one transaction.
func extendRankingEntryIdentity(tables []*entschema.Table) error {
	table, err := exactTable(tables, rankingEntriesTable)
	if err != nil {
		return err
	}
	columns, err := exactColumns(table, []string{"id", "board", "position", "user_id"})
	if err != nil {
		return err
	}
	id, board, position := columns[0], columns[1], columns[2]
	if !equalColumnNames(table.PrimaryKey, []string{"id"}) {
		return fmt.Errorf("expected Ent id primary key on %q", rankingEntriesTable)
	}
	if id.Key != entschema.PrimaryKey || board.Key != "" || position.Key != "" {
		return fmt.Errorf("unexpected ranking entry primary-key column state")
	}

	kept := table.Indexes[:0]
	for _, index := range table.Indexes {
		if index == nil {
			return fmt.Errorf("table %q contains a nil index", table.Name)
		}
		if index.Unique && (equalColumnNames(index.Columns, []string{"board", "position"}) ||
			equalColumnNames(index.Columns, []string{"board", "user_id"})) {
			continue
		}
		kept = append(kept, index)
	}
	table.Indexes = kept

	id.Key = ""
	board.Key = entschema.PrimaryKey
	position.Key = entschema.PrimaryKey
	table.PrimaryKey = []*entschema.Column{board, position}
	table.AddIndex("ranking_entries_id_key", true, []string{"id"})
	return nil
}

// DDL emits the complete desired state, including reviewed triggers and role
// grants that Atlas OSS cannot model. Runtime migration verification and drift
// tests use this full representation; cmd/migrate schema uses RelationalDDL for
// diffing.
func (state *State) DDL(ctx context.Context) (string, error) {
	ddl, err := state.RelationalDDL(ctx)
	if err != nil {
		return "", err
	}
	footerDDL, err := schemaextras.JudgifyMigrationFooterDDL("", constant.ContestStatusDraftID)
	if err != nil {
		return "", fmt.Errorf("desired schema: build migration footer DDL: %w", err)
	}
	return strings.TrimSpace(ddl) + "\n\n" + footerDDL + "\n", nil
}

func stripAtlasPositionDirectives(ddl string) string {
	lines := strings.Split(ddl, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if line == "-- atlas:pos" || strings.HasPrefix(line, "-- atlas:pos ") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func extendContentRenderIdentity(tables []*entschema.Table) error {
	return addCompositeForeignKeys(tables, []compositeForeignKey{{
		symbol:     renderSourceIdentityForeignKey,
		table:      contentRenderArtifactsTable,
		columns:    artifactIdentityColumns,
		refTable:   contentRenderSourcesTable,
		refColumns: sourceIdentityColumns,
	}})
}

// extendMaterialIdentity binds each current Material row and immutable version
// to the exact render source and artifact recorded for that content.
func extendMaterialIdentity(tables []*entschema.Table) error {
	return addCompositeForeignKeys(tables, materialIdentityForeignKeys())
}

func materialIdentityForeignKeys() []compositeForeignKey {
	sourceIdentity := []string{"id", "owner_content_id", "source_kind", "source_checksum"}
	artifactIdentity := []string{"id", "render_source_id", "render_source_kind", "source_checksum"}
	return []compositeForeignKey{
		{
			symbol: "material_versions_render_source_identity_fkey",
			table:  materialVersionsTable,
			columns: []string{
				"render_source_id", "id", "render_source_kind", "source_checksum",
			},
			refTable: contentRenderSourcesTable, refColumns: sourceIdentity,
		},
		{
			symbol: "material_versions_render_artifact_identity_fkey",
			table:  materialVersionsTable,
			columns: []string{
				"render_artifact_id", "render_source_id", "render_source_kind", "source_checksum",
			},
			refTable: contentRenderArtifactsTable, refColumns: artifactIdentity,
		},
		{
			symbol: "materials_render_artifact_identity_fkey",
			table:  materialsTable,
			columns: []string{
				"render_artifact_id", "render_source_id", "render_source_kind", "source_checksum",
			},
			refTable: contentRenderArtifactsTable, refColumns: artifactIdentity,
		},
	}
}

// extendContestContentIdentity binds every mutable aggregate pointer to one
// exact immutable owner revision, typed source, checksum, and ready artifact.
// Ent cannot express these cross-table tuples with ordinary edges.
func extendContestContentIdentity(tables []*entschema.Table) error {
	revisionIdentity := []string{
		"id", "owner_type", "owner_id", "content_kind",
		"render_source_id", "render_source_kind", "normalized_source_checksum",
	}
	artifactIdentity := []string{"id", "render_source_id", "render_source_kind", "source_checksum"}
	foreignKeys := []compositeForeignKey{
		{
			symbol:     "contest_content_revisions_render_source_identity_fkey",
			table:      contestContentRevisionsTable,
			columns:    []string{"render_source_id", "id", "render_source_kind", "normalized_source_checksum"},
			refTable:   contentRenderSourcesTable,
			refColumns: []string{"id", "owner_content_id", "source_kind", "source_checksum"},
		},
		{
			symbol:     "contest_content_revisions_render_artifact_identity_fkey",
			table:      contestContentRevisionsTable,
			columns:    []string{"render_artifact_id", "render_source_id", "render_source_kind", "normalized_source_checksum"},
			refTable:   contentRenderArtifactsTable,
			refColumns: artifactIdentity,
		},
		{
			symbol: "contest_announcements_draft_revision_identity_fkey",
			table:  contestAnnouncementsTable,
			columns: []string{
				"current_draft_revision_id", "current_draft_owner_type", "id", "current_draft_content_kind",
				"current_draft_render_source_id", "current_draft_render_source_kind", "current_draft_normalized_source_checksum",
			},
			refTable: contestContentRevisionsTable, refColumns: revisionIdentity,
		},
		{
			symbol:   "contest_announcements_draft_artifact_identity_fkey",
			table:    contestAnnouncementsTable,
			columns:  []string{"current_draft_render_artifact_id", "current_draft_render_source_id", "current_draft_render_source_kind", "current_draft_normalized_source_checksum"},
			refTable: contentRenderArtifactsTable, refColumns: artifactIdentity,
		},
		{
			symbol: "contest_announcements_published_revision_identity_fkey",
			table:  contestAnnouncementsTable,
			columns: []string{
				"published_revision_id", "published_owner_type", "id", "published_content_kind",
				"published_render_source_id", "published_render_source_kind", "published_normalized_source_checksum",
			},
			refTable: contestContentRevisionsTable, refColumns: revisionIdentity,
		},
		{
			symbol:   "contest_announcements_published_artifact_identity_fkey",
			table:    contestAnnouncementsTable,
			columns:  []string{"published_render_artifact_id", "published_render_source_id", "published_render_source_kind", "published_normalized_source_checksum"},
			refTable: contentRenderArtifactsTable, refColumns: artifactIdentity,
		},
		{
			symbol: "contest_clarifications_question_revision_identity_fkey",
			table:  contestClarificationsTable,
			columns: []string{
				"question_revision_id", "question_owner_type", "id", "question_content_kind",
				"question_render_source_id", "question_render_source_kind", "question_normalized_source_checksum",
			},
			refTable: contestContentRevisionsTable, refColumns: revisionIdentity,
		},
		{
			symbol:   "contest_clarifications_question_artifact_identity_fkey",
			table:    contestClarificationsTable,
			columns:  []string{"question_render_artifact_id", "question_render_source_id", "question_render_source_kind", "question_normalized_source_checksum"},
			refTable: contentRenderArtifactsTable, refColumns: artifactIdentity,
		},
		{
			symbol: "contest_clarifications_public_revision_identity_fkey",
			table:  contestClarificationsTable,
			columns: []string{
				"current_public_question_revision_id", "current_public_question_owner_type", "id", "current_public_question_content_kind",
				"current_public_question_render_source_id", "current_public_question_render_source_kind", "current_public_question_normalized_source_checksum",
			},
			refTable: contestContentRevisionsTable, refColumns: revisionIdentity,
		},
		{
			symbol:   "contest_clarifications_public_artifact_identity_fkey",
			table:    contestClarificationsTable,
			columns:  []string{"current_public_question_render_artifact_id", "current_public_question_render_source_id", "current_public_question_render_source_kind", "current_public_question_normalized_source_checksum"},
			refTable: contentRenderArtifactsTable, refColumns: artifactIdentity,
		},
		{
			symbol: "contest_clarifications_answer_revision_identity_fkey",
			table:  contestClarificationsTable,
			columns: []string{
				"current_answer_revision_id", "current_answer_owner_type", "id", "current_answer_content_kind",
				"current_answer_render_source_id", "current_answer_render_source_kind", "current_answer_normalized_source_checksum",
			},
			refTable: contestContentRevisionsTable, refColumns: revisionIdentity,
		},
		{
			symbol:   "contest_clarifications_answer_artifact_identity_fkey",
			table:    contestClarificationsTable,
			columns:  []string{"current_answer_render_artifact_id", "current_answer_render_source_id", "current_answer_render_source_kind", "current_answer_normalized_source_checksum"},
			refTable: contentRenderArtifactsTable, refColumns: artifactIdentity,
		},
		{
			symbol:     "contest_clarifications_contest_problem_identity_fkey",
			table:      contestClarificationsTable,
			columns:    []string{"contest_problem_id", "contest_id"},
			refTable:   contestProblemsTable,
			refColumns: []string{"id", "contest_id"},
		},
	}
	return addCompositeForeignKeys(tables, foreignKeys)
}

func extendProblemIdentity(tables []*entschema.Table) error {
	return addPrimaryKeyForeignKeys(tables, []compositeForeignKey{{
		symbol:     "problems_render_artifact_fkey",
		table:      problemsTable,
		columns:    []string{"render_artifact_id"},
		refTable:   contentRenderArtifactsTable,
		refColumns: []string{"id"},
	}})
}

func extendContestProblemIdentity(tables []*entschema.Table) error {
	return addCompositeForeignKeys(tables, []compositeForeignKey{{
		symbol:     "contest_problems_problem_version_owner_fkey",
		table:      contestProblemsTable,
		columns:    []string{"problem_version_id", "problem_id"},
		refTable:   problemVersionsTable,
		refColumns: []string{"id", "problem_id"},
	}})
}

// extendSubmissionJudgeIdentity preserves the cross-row identities used by
// submission finalization and solve projections.
func extendSubmissionJudgeIdentity(tables []*entschema.Table) error {
	foreignKeys := []compositeForeignKey{
		{
			symbol:     "submissions_contest_problem_snapshot_fkey",
			table:      submissionsTable,
			columns:    []string{"contest_problem_id", "contest_id", "problem_id"},
			refTable:   contestProblemsTable,
			refColumns: []string{"id", "contest_id", "problem_id"},
		},
		{
			symbol:     "user_problem_solves_active_submission_fkey",
			table:      userProblemSolvesTable,
			columns:    []string{"active_submission_id", "user_id", "problem_id"},
			refTable:   submissionsTable,
			refColumns: []string{"id", "user_id", "problem_id"},
		},
		{
			symbol:     "user_problem_solves_active_run_fkey",
			table:      userProblemSolvesTable,
			columns:    []string{"active_run_id", "active_submission_id"},
			refTable:   submissionRunsTable,
			refColumns: []string{"id", "submission_id"},
		},
	}
	if err := addCompositeForeignKeys(tables, foreignKeys); err != nil {
		return err
	}
	return addPrimaryKeyForeignKeys(tables, []compositeForeignKey{
		{
			symbol: "user_problem_solves_user_fkey",
			table:  userProblemSolvesTable, columns: []string{"user_id"},
			refTable: usersTable, refColumns: []string{"id"},
		},
		{
			symbol: "user_problem_solves_problem_fkey",
			table:  userProblemSolvesTable, columns: []string{"problem_id"},
			refTable: problemsTable, refColumns: []string{"id"},
		},
	})
}

func quotePostgreSQLIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func quotePostgreSQLIdentifiers(values []string) string {
	quoted := make([]string, len(values))
	for index, value := range values {
		quoted[index] = quotePostgreSQLIdentifier(value)
	}
	return strings.Join(quoted, ", ")
}

func ensureExactUniqueIndex(table *entschema.Table, name string, columns []string) {
	for _, index := range table.Indexes {
		if index != nil && index.Unique && equalColumnNames(index.Columns, columns) {
			return
		}
	}
	table.AddIndex(name, true, columns)
}

func addPrimaryKeyForeignKeys(tables []*entschema.Table, values []compositeForeignKey) error {
	for _, value := range values {
		if value.symbol == "" || len(value.columns) != 1 || len(value.refColumns) != 1 {
			return fmt.Errorf("invalid primary-key foreign key specification %q", value.symbol)
		}
		table, err := exactTable(tables, value.table)
		if err != nil {
			return err
		}
		refTable, err := exactTable(tables, value.refTable)
		if err != nil {
			return err
		}
		columns, err := exactColumns(table, value.columns)
		if err != nil {
			return err
		}
		refColumns, err := exactColumns(refTable, value.refColumns)
		if err != nil {
			return err
		}
		if !equalColumnNames(refTable.PrimaryKey, value.refColumns) {
			return fmt.Errorf(
				"expected primary key on table %q for columns (%s)",
				refTable.Name,
				strings.Join(value.refColumns, ", "),
			)
		}
		for _, foreignKey := range table.ForeignKeys {
			if foreignKey == nil {
				return fmt.Errorf("table %q contains a nil foreign key", table.Name)
			}
			if foreignKey.Symbol == value.symbol {
				return fmt.Errorf("foreign key symbol %q already exists", value.symbol)
			}
		}
		table.AddForeignKey(&entschema.ForeignKey{
			Symbol: value.symbol, Columns: columns,
			RefTable: refTable, RefColumns: refColumns,
			OnUpdate: entschema.NoAction, OnDelete: entschema.NoAction,
		})
	}
	return nil
}

type compositeForeignKey struct {
	symbol     string
	table      string
	columns    []string
	refTable   string
	refColumns []string
}

func addCompositeForeignKeys(tables []*entschema.Table, values []compositeForeignKey) error {
	seenSymbols := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value.symbol == "" || len(value.columns) < 2 ||
			len(value.columns) != len(value.refColumns) {
			return fmt.Errorf("invalid composite foreign key specification %q", value.symbol)
		}
		if _, duplicate := seenSymbols[value.symbol]; duplicate {
			return fmt.Errorf("duplicate composite foreign key symbol %q", value.symbol)
		}
		seenSymbols[value.symbol] = struct{}{}

		refTable, err := exactTable(tables, value.refTable)
		if err != nil {
			return err
		}
		table, err := exactTable(tables, value.table)
		if err != nil {
			return err
		}
		columns, err := exactColumns(table, value.columns)
		if err != nil {
			return err
		}
		refColumns, err := exactColumns(refTable, value.refColumns)
		if err != nil {
			return err
		}
		if err := validateExactUniqueIndex(refTable, value.refColumns); err != nil {
			return err
		}
		for _, foreignKey := range table.ForeignKeys {
			if foreignKey == nil {
				return fmt.Errorf("table %q contains a nil foreign key", table.Name)
			}
			if foreignKey.Symbol == value.symbol {
				return fmt.Errorf("foreign key symbol %q already exists", value.symbol)
			}
			if foreignKey.RefTable == refTable &&
				equalColumnNames(foreignKey.Columns, value.columns) &&
				equalColumnNames(foreignKey.RefColumns, value.refColumns) {
				return fmt.Errorf("composite foreign key tuple already exists as %q", foreignKey.Symbol)
			}
		}
		table.AddForeignKey(&entschema.ForeignKey{
			Symbol:     value.symbol,
			Columns:    columns,
			RefTable:   refTable,
			RefColumns: refColumns,
			OnUpdate:   entschema.NoAction,
			OnDelete:   entschema.NoAction,
		})
	}
	return nil
}

func exactTable(tables []*entschema.Table, name string) (*entschema.Table, error) {
	matches := make([]*entschema.Table, 0, 1)
	for _, table := range tables {
		if table != nil && table.Name == name {
			matches = append(matches, table)
		}
	}
	if len(matches) != 1 {
		return nil, fmt.Errorf("expected exactly one table %q, found %d", name, len(matches))
	}
	return matches[0], nil
}

func exactColumns(table *entschema.Table, names []string) ([]*entschema.Column, error) {
	columns := make([]*entschema.Column, 0, len(names))
	for _, name := range names {
		matches := make([]*entschema.Column, 0, 1)
		for _, column := range table.Columns {
			if column != nil && column.Name == name {
				matches = append(matches, column)
			}
		}
		if len(matches) != 1 {
			return nil, fmt.Errorf(
				"expected exactly one column %q on table %q, found %d",
				name,
				table.Name,
				len(matches),
			)
		}
		columns = append(columns, matches[0])
	}
	return columns, nil
}

func validateExactUniqueIndex(table *entschema.Table, names []string) error {
	var matches int
	for _, index := range table.Indexes {
		if index != nil && index.Unique && equalColumnNames(index.Columns, names) {
			matches++
		}
	}
	if matches != 1 {
		return fmt.Errorf(
			"expected exactly one unique index on table %q for columns (%s), found %d",
			table.Name,
			strings.Join(names, ", "),
			matches,
		)
	}
	return nil
}

func equalColumnNames(columns []*entschema.Column, names []string) bool {
	if len(columns) != len(names) {
		return false
	}
	for index, name := range names {
		if columns[index] == nil || columns[index].Name != name {
			return false
		}
	}
	return true
}
