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

// MaterialStats keeps write-heavy view counts away from Material content.
type MaterialStats struct{ ent.Schema }

func (MaterialStats) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}}
}

func (MaterialStats) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("material_id", uuid.UUID{}).Immutable(),
		field.Int64("view_count").Default(0).NonNegative(),
	}
}

func (MaterialStats) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("material", Material.Type).Ref("stats").
			Field("material_id").Unique().Required().Immutable(),
	}
}

func (MaterialStats) Indexes() []ent.Index {
	return []ent.Index{index.Fields("material_id").Unique()}
}

func (MaterialStats) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"material_stats_identity":   "id <> '00000000-0000-0000-0000-000000000000'::uuid AND material_id <> '00000000-0000-0000-0000-000000000000'::uuid",
			"material_stats_view_count": "view_count >= 0",
		}),
	}
}
