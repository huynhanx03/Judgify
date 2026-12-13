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
	contract "github.com/huynhanx03/judgify/internal/notification/contract"
)

// NotificationCampaignInteraction stores the first view or click by one user.
type NotificationCampaignInteraction struct{ ent.Schema }

func (NotificationCampaignInteraction) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.AppendOnlyMixin{}}
}

func (NotificationCampaignInteraction) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("campaign_id", uuid.UUID{}).Immutable(),
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.Int8("type").Min(contract.CampaignInteractionView).
			Max(contract.CampaignInteractionClick).Immutable(),
		field.Time("occurred_at").Immutable(),
	}
}

func (NotificationCampaignInteraction) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("campaign", NotificationCampaign.Type).
			Ref("interactions").
			Field("campaign_id").
			Unique().
			Required().
			Immutable(),
		edge.From("user", User.Type).
			Ref("notification_campaign_interactions").
			Field("user_id").
			Unique().
			Required().
			Immutable(),
	}
}

func (NotificationCampaignInteraction) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("campaign_id", "user_id", "type").Unique(),
		index.Fields("campaign_id", "type", "occurred_at", "user_id"),
	}
}

func (NotificationCampaignInteraction) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"notification_campaign_interaction_type": "type IN (0, 1)",
		}),
	}
}
