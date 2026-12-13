package schema

import (
	"encoding/json"

	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	e "github.com/huynhanx03/go-common/pkg/database/ent"

	"github.com/huynhanx03/judgify/internal/ent/mixin"
)

// UserAttributeValue holds the schema definition for the UserAttributeValue entity.
type UserAttributeValue struct {
	ent.Schema
}

// Mixin of the UserAttributeValue.
func (UserAttributeValue) Mixin() []ent.Mixin {
	return []ent.Mixin{
		e.UUIDMixin{},
		e.TimeMixin{},
		e.VersionMixin{},
		mixin.SoftDeleteMixin{},
	}
}

// Fields of the UserAttributeValue.
func (UserAttributeValue) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}),
		field.UUID("attribute_id", uuid.UUID{}),
		field.JSON("value", json.RawMessage{}).
			SchemaType(postgresJSONBType()),
	}
}

// Edges of the UserAttributeValue.
func (UserAttributeValue) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("attributes").
			Field("user_id").
			Unique().
			Required(),
		edge.From("definition", AttributeDefinition.Type).
			Ref("values").
			Field("attribute_id").
			Unique().
			Required(),
	}
}

// Indexes of the UserAttributeValue.
func (UserAttributeValue) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "attribute_id").
			Unique().
			Annotations(entsql.IndexWhere("deleted_at IS NULL")),
	}
}
