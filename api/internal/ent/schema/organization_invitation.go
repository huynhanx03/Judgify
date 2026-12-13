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

// OrganizationInvitation invites an existing account into a tenant or team.
type OrganizationInvitation struct{ ent.Schema }

func (OrganizationInvitation) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}}
}

func (OrganizationInvitation) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("organization_id", uuid.UUID{}),
		field.UUID("invited_user_id", uuid.UUID{}),
		field.UUID("invited_by", uuid.UUID{}),
		field.Enum("status").Values("pending", "accepted", "declined", "revoked", "expired").Default("pending"),
		field.Time("expires_at"),
		field.Time("responded_at").Optional().Nillable(),
	}
}

func (OrganizationInvitation) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("organization", Organization.Type).Ref("invitations").Field("organization_id").Unique().Required(),
		edge.From("invitee", User.Type).Ref("organization_invitations").Field("invited_user_id").Unique().Required(),
		edge.From("inviter", User.Type).Ref("sent_organization_invitations").Field("invited_by").Unique().Required(),
	}
}

func (OrganizationInvitation) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("organization_id", "invited_user_id", "status"),
		index.Fields("invited_user_id", "status"),
		index.Fields("organization_id", "invited_user_id").Unique().StorageKey("organizationinvitation_pending_invitee").Annotations(entsql.IndexWhere("status = 'pending'")),
	}
}

func (OrganizationInvitation) Annotations() []entschema.Annotation {
	return []entschema.Annotation{entsql.Check("status IN ('pending', 'accepted', 'declined', 'revoked', 'expired')")}
}
