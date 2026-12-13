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
)

// ContestProblem stores a mutable draft selection and, when the contest is
// published, the immutable problem snapshot used for official submissions.
type ContestProblem struct{ ent.Schema }

func (ContestProblem) Mixin() []ent.Mixin {
	return []ent.Mixin{
		commonent.UUIDMixin{},
		commonent.TimeMixin{},
	}
}

func (ContestProblem) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("contest_id", uuid.UUID{}).Immutable(),
		field.UUID("problem_id", uuid.UUID{}),
		field.Int("display_order").Positive(),
		field.String("alias").NotEmpty().MaxLen(16),
		field.Int("points").Positive().Optional().Nillable(),
		field.JSON("penalty_policy", json.RawMessage{}).
			SchemaType(postgresJSONBType()).
			Default(json.RawMessage(`{}`)),
		field.Bool("visible_before_start").Default(false),
		field.UUID("problem_version_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("testset_revision_id", uuid.UUID{}).Optional().Nillable(),
		field.JSON("problem_snapshot", json.RawMessage{}).
			SchemaType(postgresJSONBType()).Optional(),
		field.String("checker_key").MaxLen(64).Optional().Nillable(),
		field.String("checker_version").MaxLen(64).Optional().Nillable(),
		field.JSON("checker_config", json.RawMessage{}).
			SchemaType(postgresJSONBType()).Optional(),
		field.JSON("allowed_runtime_keys", []string{}).
			SchemaType(postgresJSONBType()).Optional(),
		field.Bytes("snapshot_checksum").Optional().Nillable(),
	}
}

func (ContestProblem) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("contest_id", "alias").Unique(),
		index.Fields("contest_id", "display_order").Unique(),
		index.Fields("contest_id", "problem_id").Unique(),
		index.Fields("id", "contest_id", "problem_id").Unique(),
		index.Fields("id", "contest_id").Unique(),
		index.Fields("problem_version_id", "problem_id"),
		index.Fields("testset_revision_id", "problem_id"),
	}
}

func (ContestProblem) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("contest", Contest.Type).Ref("contest_problems").Field("contest_id").Unique().Required().Immutable().Annotations(entsql.OnDelete(entsql.Cascade)),
		edge.From("problem", Problem.Type).Ref("contest_memberships").Field("problem_id").Unique().Required().Annotations(entsql.OnDelete(entsql.NoAction)),
		edge.To("clarifications", ContestClarification.Type),
		edge.To("scoring_results", ContestProblemResult.Type),
	}
}

func (ContestProblem) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"contest_problem_alias": "alias ~ '^[A-Z][A-Z0-9]{0,15}$'",
			"contest_problem_snapshot_state": `(
				problem_version_id IS NULL AND testset_revision_id IS NULL AND problem_snapshot IS NULL
				AND checker_key IS NULL AND checker_version IS NULL AND checker_config IS NULL
				AND allowed_runtime_keys IS NULL AND snapshot_checksum IS NULL
			) OR (
				problem_version_id IS NOT NULL AND testset_revision_id IS NOT NULL AND problem_snapshot IS NOT NULL
				AND checker_key IS NOT NULL AND checker_key <> '' AND checker_version IS NOT NULL AND checker_version <> ''
				AND checker_config IS NOT NULL AND allowed_runtime_keys IS NOT NULL
				AND octet_length(snapshot_checksum) = 32
				AND snapshot_checksum <> decode(repeat('00', 32), 'hex')
			)`,
			"contest_problem_json_bounds": fmt.Sprintf(
				"jsonb_typeof(penalty_policy) = 'object' AND octet_length(penalty_policy::text) <= %d AND (snapshot_checksum IS NULL OR (jsonb_typeof(checker_config) = 'object' AND octet_length(checker_config::text) <= %d AND jsonb_typeof(allowed_runtime_keys) = 'array' AND jsonb_array_length(allowed_runtime_keys) BETWEEN 1 AND %d AND jsonb_typeof(problem_snapshot) = 'object' AND octet_length(problem_snapshot::text) <= %d))",
				4096, 4096, 32, 512<<10,
			),
		}),
	}
}
