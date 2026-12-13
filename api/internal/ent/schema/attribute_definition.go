package schema

import (
	"encoding/json"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	e "github.com/huynhanx03/go-common/pkg/database/ent"

	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ent/mixin"
)

// AttributeDefinition holds the schema definition for the AttributeDefinition entity.
type AttributeDefinition struct {
	ent.Schema
}

// Mixin of the AttributeDefinition.
func (AttributeDefinition) Mixin() []ent.Mixin {
	return []ent.Mixin{
		e.UUIDMixin{},
		e.TimeMixin{},
		e.VersionMixin{},
		mixin.SoftDeleteMixin{},
	}
}

// Fields of the AttributeDefinition.
func (AttributeDefinition) Fields() []ent.Field {
	return []ent.Field{
		field.Enum("kind").
			Values("system", "custom").
			Default("custom").
			Immutable(),
		field.Bool("required").
			Default(false),
		field.Int("status_id").
			Min(constant.AttributeStatusActiveID).
			Max(constant.AttributeStatusArchivedID).
			Default(constant.AttributeStatusActiveID),
		field.Enum("data_type").Values("string", "number", "boolean", "date"),
		field.String("label").NotEmpty().MaxLen(128),
		field.String("description").MaxLen(1024).Optional(),
		field.Enum("visibility").Values("public", "private", "admin"),
		field.Bool("user_editable").Default(false),
		field.Int("display_order").Min(0).Max(10000).Default(0),
		field.JSON("validation", json.RawMessage{}).
			SchemaType(postgresJSONBType()),
	}
}

func (AttributeDefinition) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status_id", "display_order", "label", "id").
			StorageKey("attribute_definition_status_order_label_id_idx"),
	}
}

// Edges of the AttributeDefinition.
func (AttributeDefinition) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("status", Status.Type).
			Ref("attribute_definitions").
			Field("status_id").
			Unique().
			Required(),
		edge.To("values", UserAttributeValue.Type),
	}
}

func (AttributeDefinition) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"attribute_definition_kind_closed":       "kind IN ('system', 'custom')",
			"attribute_definition_data_type_closed":  "data_type IN ('string', 'number', 'boolean', 'date')",
			"attribute_definition_visibility_closed": "visibility IN ('public', 'private', 'admin')",
			"attribute_definition_status_closed":     "status_id IN (40, 41)",
		}),
	}
}
