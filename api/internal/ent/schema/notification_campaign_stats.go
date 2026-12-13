package schema

import (
	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// NotificationCampaignStats is a rebuildable, batch-refreshed aggregate.
type NotificationCampaignStats struct{ ent.Schema }

func (NotificationCampaignStats) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).StorageKey("campaign_id").Immutable(),
		field.Int64("viewer_count").Min(0).Default(0),
		field.Int64("clicker_count").Min(0).Default(0),
		field.Time("updated_at"),
	}
}

func (NotificationCampaignStats) Mixin() []ent.Mixin {
	return nil
}

func (NotificationCampaignStats) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"notification_campaign_stats_nonnegative": "viewer_count >= 0 AND clicker_count >= 0",
		}),
	}
}
