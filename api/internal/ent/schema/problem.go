package schema

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	"github.com/huynhanx03/judgify/internal/ent/mixin"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

// Problem stores the current authorable and publicly visible problem state.
type Problem struct{ ent.Schema }

func (Problem) Mixin() []ent.Mixin {
	return []ent.Mixin{
		commonent.UUIDMixin{},
		commonent.TimeMixin{},
		commonent.VersionMixin{},
		mixin.TenantOwnedMixin{},
	}
}

func (Problem) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("author_id", uuid.UUID{}),
		field.String("title").NotEmpty().MaxLen(problemcontract.MaximumTitleBytes),
		field.Text("description").NotEmpty(),
		field.UUID("difficulty_id", uuid.UUID{}),
		field.Int("status_id").Min(problemcontract.StatusPublished).Max(problemcontract.StatusArchived),
		field.Int("cpu_time_limit_ms").Min(problemcontract.MinimumCPUTimeLimitMilliseconds).Max(problemcontract.MaximumCPUTimeLimitMilliseconds),
		field.Int("wall_time_limit_ms").Min(problemcontract.MinimumCPUTimeLimitMilliseconds).Max(problemcontract.MaximumWallTimeLimitMilliseconds),
		field.Int("memory_limit_kb").Min(problemcontract.MinimumMemoryLimitKilobytes).Max(problemcontract.MaximumMemoryLimitKilobytes),
		field.Int("output_limit_bytes").Min(problemcontract.MinimumOutputLimitBytes).Max(problemcontract.MaximumOutputLimitBytes),
		field.Int("process_limit").Min(problemcontract.MinimumProcessLimit).Max(problemcontract.MaximumProcessLimit),
		field.String("checker_key").NotEmpty().MaxLen(problemcontract.MaximumCheckerKeyBytes).Default("exact"),
		field.String("checker_version").NotEmpty().MaxLen(problemcontract.MaximumCheckerVersionBytes).Default("v1"),
		field.JSON("checker_config", json.RawMessage{}).SchemaType(postgresJSONBType()).Default(json.RawMessage(`{}`)),
		field.JSON("allowed_runtime_keys", []string{}).SchemaType(postgresJSONBType()).Default([]string{}),
		field.Bytes("test_package_sha256").Optional().Nillable(),
		field.Int("test_count").Default(0).Min(0).Max(problemcontract.MaximumTestCases),
		field.UUID("render_artifact_id", uuid.UUID{}).Optional().Nillable(),
	}
}

func (Problem) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("author", User.Type).Ref("problems").Field("author_id").Unique().Required(),
		edge.From("difficulty", Difficulty.Type).Ref("problems").Field("difficulty_id").Unique().Required(),
		edge.To("versions", ProblemVersion.Type),
		edge.From("status_entry", Status.Type).Ref("problems").Field("status_id").Unique().Required(),
		edge.To("stats", ProblemStats.Type).Unique(),
		edge.To("contest_memberships", ContestProblem.Type),
		edge.To("submissions", Submission.Type),
		edge.To("tags", Tag.Type),
	}
}

func (Problem) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status_id", "created_at", "id"),
		index.Fields("author_id", "status_id", "created_at", "id"),
	}
}

func (Problem) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"problem_status_closed":         fmt.Sprintf("status_id IN (%d, %d)", problemcontract.StatusPublished, problemcontract.StatusArchived),
			"problem_positive_version":      "version >= 1",
			"problem_test_package_identity": "(test_package_sha256 IS NULL AND test_count = 0) OR (octet_length(test_package_sha256) = 32 AND test_count > 0)",
			"problem_published_content_complete": fmt.Sprintf(
				"status_id <> %d OR (test_package_sha256 IS NOT NULL AND test_count > 0 AND render_artifact_id IS NOT NULL)",
				problemcontract.StatusPublished,
			),
		}),
	}
}
