package schema

import (
	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	e "github.com/huynhanx03/go-common/pkg/database/ent"
)

// ContestStanding holds the schema definition for the ContestStanding entity.
type ContestStanding struct {
	ent.Schema
}

// Mixin of the ContestStanding.
func (ContestStanding) Mixin() []ent.Mixin {
	return []ent.Mixin{
		e.UUIDMixin{},
		e.VersionMixin{},
	}
}

func (ContestStanding) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("contest_id", uuid.UUID{}),
		field.UUID("user_id", uuid.UUID{}),
		field.Int("score").Default(0).NonNegative(),
		field.Int("penalty_seconds").Default(0).NonNegative(),
		field.Int64("last_accepted_elapsed_ms").Min(0).Optional().Nillable(),
	}
}

func (ContestStanding) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("contest_id", "user_id").Unique(),
		index.Fields("contest_id", "score", "penalty_seconds", "last_accepted_elapsed_ms", "user_id").
			Annotations(entsql.DescColumns("score")),
	}
}

func (ContestStanding) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("contest", Contest.Type).Ref("standings").Field("contest_id").Unique().Required(),
		edge.From("user", User.Type).Ref("contest_standings").Field("user_id").Unique().Required(),
	}
}

func (ContestStanding) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"contest_standing_nonzero_ids":      "contest_id <> '00000000-0000-0000-0000-000000000000'::uuid AND user_id <> '00000000-0000-0000-0000-000000000000'::uuid",
			"contest_standing_nonnegative":      "score >= 0 AND penalty_seconds >= 0 AND (last_accepted_elapsed_ms IS NULL OR last_accepted_elapsed_ms >= 0)",
			"contest_standing_positive_version": "version >= 1",
		}),
	}
}
