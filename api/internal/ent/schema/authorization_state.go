package schema

import (
	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	authent "github.com/huynhanx03/go-common/pkg/security/authorization/ent"
)

const defaultAuthorizationStateID = "default"

// AuthorizationState is the application-wide policy revision fence. Runtime
// readiness and every authorization read compare their applied snapshot to
// this committed desired revision.
type AuthorizationState struct{ ent.Schema }

func (AuthorizationState) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.TimeMixin{}, authent.RevisionMixin{}}
}

func (AuthorizationState) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").Default(defaultAuthorizationStateID).Immutable().MaxLen(32),
		field.UUID("updated_by", uuid.UUID{}).Optional().Nillable(),
	}
}

func (AuthorizationState) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("updater", User.Type).
			Ref("authorization_updates").
			Field("updated_by").
			Unique(),
	}
}

func (AuthorizationState) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Check("id = 'default'"),
	}
}
