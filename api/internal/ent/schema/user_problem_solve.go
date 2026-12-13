package schema

import (
	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
)

var rewardProvenances = []string{"live"}

// UserProblemSolve is the canonical current solved-state projection for one
// immutable user/problem ownership pair.
type UserProblemSolve struct{ ent.Schema }

func (UserProblemSolve) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}}
}

func (UserProblemSolve) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.UUID("problem_id", uuid.UUID{}).Immutable(),
		field.Enum("status").Values("solved", "unsolved").Default("unsolved"),
		field.UUID("active_submission_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("active_run_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("reward_grant_source_id", uuid.UUID{}).Optional().Nillable(),
		field.Enum("reward_provenance").Values(rewardProvenances...).Optional().Nillable(),
		field.Time("solved_at").Optional().Nillable(),
		field.Int64("version").Min(0).Default(0),
	}
}

func (UserProblemSolve) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "problem_id").Unique(),
		index.Fields("id", "user_id", "problem_id").Unique(),
		index.Fields("status", "problem_id", "solved_at", "id"),
		index.Fields("active_submission_id"),
		index.Fields("active_run_id").Unique().StorageKey("user_problem_solves_active_run_id_key"),
		index.Fields("reward_grant_source_id").Unique(),
	}
}

func (UserProblemSolve) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"user_problem_solve_nonzero_identity": `id <> ` + problemNilUUIDSQL + `
				AND user_id <> ` + problemNilUUIDSQL + `
				AND problem_id <> ` + problemNilUUIDSQL,
			"user_problem_solve_version_bound": "version >= 0 AND (status = 'unsolved' OR version >= 1)",
			"user_problem_solve_pointer_invariant": `(
				status = 'unsolved'
				AND active_submission_id IS NULL
				AND active_run_id IS NULL
				AND reward_grant_source_id IS NULL
				AND reward_provenance IS NULL
				AND solved_at IS NULL
			) OR (
				status = 'solved'
				AND active_submission_id IS NOT NULL
				AND active_run_id IS NOT NULL
				AND reward_grant_source_id IS NOT NULL
				AND reward_provenance IS NOT NULL
				AND solved_at IS NOT NULL
			)`,
		}),
	}
}
