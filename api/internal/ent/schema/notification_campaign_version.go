package schema

import (
	"fmt"

	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	contract "github.com/huynhanx03/judgify/internal/notification/contract"
	rendercontract "github.com/huynhanx03/judgify/internal/platform/contentrender/contract"
)

// NotificationCampaignVersion freezes the message, render artifact and audience
// rule that the campaign points at when it is scheduled.
type NotificationCampaignVersion struct{ ent.Schema }

func (NotificationCampaignVersion) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.AppendOnlyMixin{}}
}

func (NotificationCampaignVersion) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("campaign_id", uuid.UUID{}).Immutable(),
		field.Int64("number").Positive().Immutable(),
		field.String("title").NotEmpty().MaxLen(contract.MaximumCampaignTitleBytes).Immutable(),
		field.Text("body_markdown").Immutable().Sensitive(),
		field.Enum("category").Values(contract.Categories()...).Immutable(),
		field.String("action_path").MaxLen(contract.MaximumActionPathBytes).Optional().Nillable().Immutable(),
		field.Int8("audience_kind").Min(contract.CampaignAudienceAll).Max(contract.CampaignAudienceExperiment).Immutable(),
		field.UUID("experiment_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.Int8("cohort").Min(contract.CampaignCohortA).Max(contract.CampaignCohortB).Optional().Nillable().Immutable(),
		field.Int8("cohort_percent").Min(1).Max(99).Optional().Nillable().Immutable(),
		field.UUID("render_source_id", uuid.UUID{}).Immutable(),
		field.Enum("render_source_kind").Values(rendercontract.SourceKindNotificationCampaignBody).Immutable(),
		field.Bytes("normalized_source_checksum").NotEmpty().Immutable().Sensitive(),
		field.UUID("render_artifact_id", uuid.UUID{}).Immutable(),
		field.UUID("author_id", uuid.UUID{}).Immutable(),
		field.Time("created_at").Immutable(),
	}
}

func (NotificationCampaignVersion) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("campaign", NotificationCampaign.Type).
			Ref("versions").
			Field("campaign_id").
			Unique().
			Required().
			Immutable().
			Annotations(entsql.OnDelete(entsql.NoAction)),
		edge.From("author", User.Type).
			Ref("notification_campaign_versions").
			Field("author_id").
			Unique().
			Required().
			Immutable(),
	}
}

func (NotificationCampaignVersion) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("campaign_id", "number").Unique(),
		index.Fields("id", "campaign_id").Unique(),
		index.Fields("campaign_id", "created_at", "id"),
	}
}

func (NotificationCampaignVersion) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"notification_campaign_version_body_bound": fmt.Sprintf(
				"octet_length(body_markdown) BETWEEN 1 AND %d", contract.MaximumCampaignBodyBytes,
			),
			"notification_campaign_version_checksum_size": "octet_length(normalized_source_checksum) = 32",
			"notification_campaign_version_audience_shape": fmt.Sprintf(`(
				audience_kind = %d AND experiment_id IS NULL AND cohort IS NULL AND cohort_percent IS NULL
			) OR (
				audience_kind = %d AND experiment_id IS NOT NULL AND cohort IN (%d, %d)
				AND cohort_percent BETWEEN 1 AND 99
			)`, contract.CampaignAudienceAll, contract.CampaignAudienceExperiment, contract.CampaignCohortA, contract.CampaignCohortB),
			"notification_campaign_version_source_kind": "render_source_kind = 'notification_campaign_body'",
		}),
	}
}
