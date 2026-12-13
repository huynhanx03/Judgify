package schema

import (
	"github.com/google/uuid"
	"github.com/huynhanx03/judgify/internal/ent/mixin"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	contract "github.com/huynhanx03/judgify/internal/notification/contract"
)

// NotificationCampaign is a tenant-wide broadcast scheduled as one durable
// Temporal workflow. User-specific rows are created only for real interactions.
type NotificationCampaign struct{ ent.Schema }

func (NotificationCampaign) Mixin() []ent.Mixin {
	return []ent.Mixin{
		commonent.UUIDMixin{},
		commonent.TimeMixin{},
		commonent.VersionMixin{},
		mixin.TenantOwnedMixin{},
	}
}

func (NotificationCampaign) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("current_version_id", uuid.UUID{}).Optional().Nillable(),
		field.Int8("status").Min(contract.CampaignStateDraft).Max(contract.CampaignStateCancelled).
			Default(contract.CampaignStateDraft),
		field.Time("scheduled_for").Optional().Nillable(),
		field.Time("published_at").Optional().Nillable(),
		field.UUID("created_by", uuid.UUID{}).Immutable(),
	}
}

func (NotificationCampaign) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("creator", User.Type).
			Ref("created_notification_campaigns").
			Field("created_by").
			Unique().
			Required().
			Immutable(),
		edge.To("versions", NotificationCampaignVersion.Type),
		edge.To("interactions", NotificationCampaignInteraction.Type),
	}
}

func (NotificationCampaign) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status", "scheduled_for", "id"),
		index.Fields("created_by", "created_at", "id"),
	}
}

func (NotificationCampaign) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"notification_campaign_status_range": "status BETWEEN 0 AND 3",
		}),
	}
}
