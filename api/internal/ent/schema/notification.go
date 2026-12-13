package schema

import (
	"encoding/json"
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
)

// Notification is the durable, account-owned inbox item. Campaigns are joined
// into the inbox from their published immutable version, not copied here.
type Notification struct{ ent.Schema }

func (Notification) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.VersionMixin{}}
}

func (Notification) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.String("type").NotEmpty().MaxLen(contract.MaximumTypeBytes).Immutable(),
		field.Enum("category").Values(contract.Categories()...).Immutable(),
		field.String("title_key").NotEmpty().MaxLen(contract.MaximumMessageKeyBytes).Immutable(),
		field.String("body_key").NotEmpty().MaxLen(contract.MaximumMessageKeyBytes).Immutable(),
		field.JSON("params", json.RawMessage{}).
			SchemaType(postgresJSONBType()).
			Optional().
			Immutable(),
		field.String("action_path").MaxLen(contract.MaximumActionPathBytes).Optional().Nillable().Immutable(),
		field.UUID("source_event_id", uuid.UUID{}).Immutable(),
		field.Time("created_at").Immutable(),
		field.Time("read_at").Optional().Nillable(),
	}
}

func (Notification) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("notifications").
			Field("user_id").
			Unique().
			Required().
			Immutable(),
	}
}

func (Notification) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "source_event_id", "type").Unique(),
		index.Fields("user_id", "created_at", "id"),
		index.Fields("user_id", "read_at", "created_at", "id"),
	}
}

func (Notification) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"notification_params_bound": fmt.Sprintf(
				"params IS NULL OR octet_length(params::text) <= %d",
				contract.MaximumParamsBytes,
			),
			"notification_positive_version": "version >= 1",
		}),
	}
}
