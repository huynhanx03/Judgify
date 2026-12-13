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

// OrganizationMembership records participation; Casbin assigns roles.
type OrganizationMembership struct{ ent.Schema }

func (OrganizationMembership) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}}
}

func (OrganizationMembership) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("organization_id", uuid.UUID{}),
		field.UUID("user_id", uuid.UUID{}),
		field.Enum("status").Values("active", "suspended", "left").Default("active"),
		field.Time("joined_at"),
		field.Time("left_at").Optional().Nillable(),
	}
}

func (OrganizationMembership) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("organization", Organization.Type).Ref("memberships").Field("organization_id").Unique().Required(),
		edge.From("user", User.Type).Ref("organization_memberships").Field("user_id").Unique().Required(),
	}
}

func (OrganizationMembership) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("organization_id", "user_id").Unique(),
		index.Fields("user_id", "status"),
		index.Fields("organization_id", "status"),
	}
}

func (OrganizationMembership) Annotations() []entschema.Annotation {
	return []entschema.Annotation{entsql.Checks(map[string]string{
		"organization_membership_status_closed": "status IN ('active', 'suspended', 'left')",
		"organization_membership_lifecycle":     "(status = 'left' AND left_at IS NOT NULL) OR (status <> 'left' AND left_at IS NULL)",
	})}
}
