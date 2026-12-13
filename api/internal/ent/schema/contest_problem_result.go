package schema

import (
	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
)

// ContestProblemResult is the normalized official contribution of one
// contestant/problem, rebuilt from the current verdicts on submissions.
type ContestProblemResult struct{ ent.Schema }

func (ContestProblemResult) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}, commonent.VersionMixin{}}
}

func (ContestProblemResult) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("contest", Contest.Type).
			Ref("problem_results").
			Field("contest_id").
			Unique().
			Required().
			Immutable().
			Annotations(entsql.OnDelete(entsql.NoAction)),
		edge.From("user", User.Type).
			Ref("contest_problem_results").
			Field("user_id").
			Unique().
			Required().
			Immutable().
			Annotations(entsql.OnDelete(entsql.NoAction)),
		edge.From("contest_problem", ContestProblem.Type).
			Ref("scoring_results").
			Field("contest_problem_id").
			Unique().
			Required().
			Immutable().
			Annotations(entsql.OnDelete(entsql.NoAction)),
	}
}

func (ContestProblemResult) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("contest_id", uuid.UUID{}).Immutable(),
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.UUID("contest_problem_id", uuid.UUID{}).Immutable(),
		field.Int("score").NonNegative().Default(0),
		field.Int64("accepted_elapsed_ms").Min(0).Optional().Nillable(),
		field.Int("wrong_attempts_before_accept").NonNegative().Default(0),
	}
}

func (ContestProblemResult) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("contest_id", "user_id", "contest_problem_id").Unique(),
	}
}

func (ContestProblemResult) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"contest_problem_result_nonzero_ids":      "contest_id <> '00000000-0000-0000-0000-000000000000'::uuid AND user_id <> '00000000-0000-0000-0000-000000000000'::uuid AND contest_problem_id <> '00000000-0000-0000-0000-000000000000'::uuid",
			"contest_problem_result_acceptance":       "(score = 0 AND accepted_elapsed_ms IS NULL) OR (score > 0 AND accepted_elapsed_ms IS NOT NULL)",
			"contest_problem_result_nonnegative":      "score >= 0 AND wrong_attempts_before_accept >= 0 AND (accepted_elapsed_ms IS NULL OR accepted_elapsed_ms >= 0)",
			"contest_problem_result_positive_version": "version >= 1",
		}),
	}
}
