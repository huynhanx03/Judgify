package schema

import (
	"time"

	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
)

// Organization represents a tenant or a team inside one tenant.
type Organization struct{ ent.Schema }

func (Organization) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}}
}

func (Organization) Fields() []ent.Field {
	return []ent.Field{
		field.Enum("type").Values("tenant", "team").Default("tenant").Immutable(),
		field.UUID("parent_tenant_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.String("name").NotEmpty().MaxLen(120),
		field.String("slug").NotEmpty().MaxLen(80).Immutable(),
		field.Enum("status").Values("active", "suspended", "archived").Default("active"),
		field.Time("name_changed_at").Optional().Nillable(),
	}
}

func (Organization) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("slug").Unique().StorageKey("organization_tenant_slug").Annotations(entsql.IndexWhere("type = 'tenant'")),
		index.Fields("parent_tenant_id", "slug").Unique().StorageKey("organization_team_parent_slug").Annotations(entsql.IndexWhere("type = 'team'")),
		index.Fields("type", "status"),
	}
}

func (Organization) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("teams", Organization.Type).Annotations(entsql.OnDelete(entsql.Restrict)),
		edge.From("parent_tenant", Organization.Type).Ref("teams").Field("parent_tenant_id").Unique().Immutable(),
		edge.To("memberships", OrganizationMembership.Type),
		edge.To("invitations", OrganizationInvitation.Type),
		edge.To("rating_sequence_slots", RatingSequenceSlot.Type),
		edge.To("outbox_events", OutboxEvent.Type).Annotations(entsql.OnDelete(entsql.Restrict)),
		edge.To("audit_logs", AuditLog.Type).Annotations(entsql.OnDelete(entsql.Restrict)),
	}
}

func (Organization) Annotations() []entschema.Annotation {
	return []entschema.Annotation{entsql.Checks(map[string]string{
		"organization_type_closed":         "type IN ('tenant', 'team')",
		"organization_parent_matches_type": "(type = 'tenant' AND parent_tenant_id IS NULL) OR (type = 'team' AND parent_tenant_id IS NOT NULL)",
		"organization_name_nonempty":       "length(btrim(name)) > 0",
		"organization_slug_nonempty":       "length(btrim(slug)) > 0",
		"organization_rename_not_future":   "name_changed_at IS NULL OR name_changed_at <= CURRENT_TIMESTAMP",
	})}
}

const tenantRenameCooldown = 365 * 24 * time.Hour
