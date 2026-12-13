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

// OAuthFlow owns a one-time, purpose-bound provider authorization attempt.
// State is hashed and the PKCE verifier is encrypted, never stored raw.
type OAuthFlow struct{ ent.Schema }

func (OAuthFlow) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}}
}

func (OAuthFlow) Fields() []ent.Field {
	return []ent.Field{
		field.String("provider").NotEmpty().MaxLen(64).Immutable(),
		field.Enum("purpose").Values("login", "link").Immutable(),
		field.Bytes("state_hash").NotEmpty().MaxLen(32).Unique().Immutable().Sensitive(),
		field.UUID("pre_session_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.UUID("session_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.String("redirect_uri").NotEmpty().MaxLen(2048).Immutable().Sensitive(),
		field.Bytes("pkce_verifier_ciphertext").NotEmpty().Immutable().Sensitive(),
		field.String("key_id").NotEmpty().MaxLen(128).Immutable(),
		field.UUID("completion_ticket_id", uuid.UUID{}).Optional().Nillable(),
		field.Bytes("ticket_hash").MaxLen(32).Optional().Nillable().Sensitive(),
		field.String("provider_subject").MaxLen(256).Optional().Nillable().Sensitive(),
		field.Bytes("provider_profile_ciphertext").Optional().Nillable().Sensitive(),
		field.UUID("bound_user_id", uuid.UUID{}).Optional().Nillable(),
		field.Time("completion_expires_at").Optional().Nillable(),
		field.Time("completion_consumed_at").Optional().Nillable(),
		field.Enum("status").
			Values(oauthFlowStatusPending, oauthFlowStatusConsumed, oauthFlowStatusExpired).
			Default(oauthFlowStatusPending),
		field.Time("expires_at").Immutable(),
		field.Time("consumed_at").Optional().Nillable(),
	}
}

func (OAuthFlow) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("session", AuthSession.Type).
			Ref("oauth_flows").
			Field("session_id").
			Unique().
			Immutable(),
		edge.From("bound_user", User.Type).
			Ref("oauth_flows").
			Field("bound_user_id").
			Unique().
			Annotations(entsql.OnDelete(entsql.SetNull)),
	}
}

func (OAuthFlow) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("provider", "status", "expires_at"),
		index.Fields("session_id", "purpose", "status"),
		index.Fields("pre_session_id", "purpose", "status"),
		index.Fields("status", "expires_at"),
		index.Fields("completion_ticket_id").Unique().
			Annotations(entsql.IndexWhere("completion_ticket_id IS NOT NULL")),
		index.Fields("ticket_hash").Unique().
			Annotations(entsql.IndexWhere("ticket_hash IS NOT NULL")),
		index.Fields("status", "completion_expires_at").
			Annotations(entsql.IndexWhere("completion_ticket_id IS NOT NULL")),
	}
}

func (OAuthFlow) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		&entsql.Annotation{Table: "oauth_flows", Checks: map[string]string{
			"oauth_flow_purpose_closed":   "purpose IN ('login', 'link')",
			"oauth_flow_status_closed":    "status IN ('pending', 'consumed', 'expired')",
			"oauth_flow_purpose_binding":  "(purpose = 'login' AND pre_session_id IS NOT NULL AND session_id IS NULL) OR (purpose = 'link' AND session_id IS NOT NULL)",
			"oauth_flow_completion_shape": "(completion_ticket_id IS NULL AND ticket_hash IS NULL AND provider_subject IS NULL AND provider_profile_ciphertext IS NULL AND bound_user_id IS NULL AND completion_expires_at IS NULL AND completion_consumed_at IS NULL) OR (completion_ticket_id IS NOT NULL AND ticket_hash IS NOT NULL AND octet_length(ticket_hash) = 32 AND provider_subject IS NOT NULL AND length(provider_subject) > 0 AND provider_profile_ciphertext IS NOT NULL AND octet_length(provider_profile_ciphertext) > 1 AND completion_expires_at IS NOT NULL AND consumed_at IS NOT NULL AND status = 'consumed' AND completion_expires_at > consumed_at AND ((purpose = 'login' AND bound_user_id IS NULL) OR (purpose = 'link' AND bound_user_id IS NOT NULL)) AND (completion_consumed_at IS NULL OR (completion_consumed_at >= consumed_at AND completion_expires_at > completion_consumed_at)))",
		}},
	}
}
