package schema

import (
	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
)

// ProblemStats keeps high-write submission counters away from Problem content.
type ProblemStats struct{ ent.Schema }

func (ProblemStats) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}}
}

func (ProblemStats) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("problem_id", uuid.UUID{}).Immutable(),
		field.Int64("submission_count").Default(0),
		field.Int64("accepted_count").Default(0),
	}
}

func (ProblemStats) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("problem", Problem.Type).Ref("stats").Field("problem_id").Unique().Required().Immutable(),
	}
}

func (ProblemStats) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"problem_stats_nonnegative_counts": "submission_count >= 0 AND accepted_count >= 0 AND accepted_count <= submission_count",
		}),
	}
}
