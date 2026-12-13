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

// AuthChallenge stores short-lived, single-use Identity proofs. Purpose
// specific columns are constrained in PostgreSQL so unrelated proof shapes
// cannot be mixed in one row.
type AuthChallenge struct{ ent.Schema }

func (AuthChallenge) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}}
}

func (AuthChallenge) Fields() []ent.Field {
	return []ent.Field{
		field.Enum("purpose").Values("mfa_login", "password_reset", "recovery_contact_verification").Immutable(),
		field.Enum("status").Values("pending", "consumed", "superseded", "expired", "exhausted").Default("pending"),
		field.Enum("proof_format").Values("totp", "recovery_code", "link", "email_code").Optional().Nillable().Immutable(),
		field.Enum("login_method").Values("password", "oauth").Optional().Nillable().Immutable(),
		field.Enum("contact_action").Values("registration", "replacement").Optional().Nillable().Immutable(),
		field.UUID("user_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.UUID("credential_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.Int64("credential_generation").Optional().Nillable().Immutable(),
		field.Int64("user_security_version").Optional().Nillable().Immutable(),
		field.UUID("request_or_ticket_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.UUID("pre_session_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.UUID("idempotency_key", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.Bytes("request_fingerprint").Optional().Nillable().MaxLen(16 << 10).Immutable().Sensitive(),
		field.String("user_agent").Optional().Nillable().MaxLen(512).Immutable(),
		field.Bytes("ip_hash").Optional().Nillable().MaxLen(32).Immutable().Sensitive(),
		field.UUID("contact_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.Int64("contact_version").Optional().Nillable().Immutable(),
		field.String("hash_key_id").Optional().Nillable().MaxLen(128).Immutable(),
		field.Bytes("token_hash").Optional().Nillable().MaxLen(32).Immutable().Sensitive(),
		field.Uint32("attempt_count").Default(0),
		field.Time("expires_at").Immutable(),
		field.Time("consumed_at").Optional().Nillable(),
		field.Time("superseded_at").Optional().Nillable(),
		field.Time("expired_at").Optional().Nillable(),
		field.Time("exhausted_at").Optional().Nillable(),
		field.Time("last_attempt_at").Optional().Nillable(),
	}
}

func (AuthChallenge) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).Ref("auth_challenges").Field("user_id").Unique().Immutable().
			Annotations(entsql.OnDelete(entsql.NoAction)),
		edge.From("credential", Credential.Type).Ref("auth_challenges").Field("credential_id").Unique().Immutable().
			Annotations(entsql.OnDelete(entsql.NoAction)),
		edge.From("contact", UserRecoveryContact.Type).Ref("auth_challenges").Field("contact_id").Unique().Immutable().
			Annotations(entsql.OnDelete(entsql.NoAction)),
	}
}

func (AuthChallenge) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("hash_key_id", "token_hash").Unique().
			Annotations(entsql.IndexWhere("token_hash IS NOT NULL")),
		index.Fields("user_id", "pre_session_id", "idempotency_key").Unique().
			Annotations(entsql.IndexWhere("purpose = 'mfa_login' AND login_method = 'password'")),
		index.Fields("request_or_ticket_id", "idempotency_key").Unique().
			Annotations(entsql.IndexWhere("purpose = 'mfa_login' AND login_method = 'oauth'")),
		index.Fields("user_id", "purpose", "status", "created_at"),
		index.Fields("contact_id", "contact_version", "purpose", "status", "created_at"),
		index.Fields("credential_id", "credential_generation", "status", "expires_at"),
		index.Fields("status", "expires_at"),
	}
}

func (AuthChallenge) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"auth_challenge_purpose_closed": "purpose IN ('mfa_login', 'password_reset', 'recovery_contact_verification')",
			"auth_challenge_status_closed":  "status IN ('pending', 'consumed', 'superseded', 'expired', 'exhausted')",
			"auth_challenge_attempt_limit":  "attempt_count >= 0 AND attempt_count <= 5",
			"auth_challenge_state_shape": `(
				(status = 'pending' AND consumed_at IS NULL AND superseded_at IS NULL AND expired_at IS NULL AND exhausted_at IS NULL) OR
				(status = 'consumed' AND consumed_at IS NOT NULL AND superseded_at IS NULL AND expired_at IS NULL AND exhausted_at IS NULL) OR
				(status = 'superseded' AND consumed_at IS NULL AND superseded_at IS NOT NULL AND expired_at IS NULL AND exhausted_at IS NULL) OR
				(status = 'expired' AND consumed_at IS NULL AND superseded_at IS NULL AND expired_at IS NOT NULL AND exhausted_at IS NULL) OR
				(status = 'exhausted' AND consumed_at IS NULL AND superseded_at IS NULL AND expired_at IS NULL AND exhausted_at IS NOT NULL)
			)`,
			"auth_challenge_proof_shape": `(
				purpose = 'mfa_login' AND user_id IS NOT NULL AND credential_id IS NOT NULL AND credential_generation IS NOT NULL AND credential_generation > 0 AND
				user_security_version IS NOT NULL AND user_security_version > 0 AND login_method IS NOT NULL AND pre_session_id IS NOT NULL AND idempotency_key IS NOT NULL AND
				request_fingerprint IS NOT NULL AND octet_length(request_fingerprint) BETWEEN 1 AND 16384 AND user_agent IS NOT NULL AND
				contact_id IS NULL AND contact_version IS NULL AND contact_action IS NULL AND hash_key_id IS NULL AND token_hash IS NULL AND
				((login_method = 'password' AND request_or_ticket_id IS NULL) OR (login_method = 'oauth' AND request_or_ticket_id IS NOT NULL)) AND
				(proof_format IS NULL OR proof_format IN ('totp', 'recovery_code'))
			) OR (
				purpose = 'password_reset' AND user_id IS NOT NULL AND contact_id IS NOT NULL AND contact_version IS NOT NULL AND contact_version > 0 AND
				user_security_version IS NOT NULL AND user_security_version > 0 AND proof_format IS NOT NULL AND proof_format IN ('link', 'email_code') AND
				hash_key_id IS NOT NULL AND length(hash_key_id) BETWEEN 1 AND 128 AND
				token_hash IS NOT NULL AND octet_length(token_hash) = 32 AND credential_id IS NULL AND credential_generation IS NULL AND
				login_method IS NULL AND request_or_ticket_id IS NULL AND pre_session_id IS NULL AND idempotency_key IS NULL AND
				request_fingerprint IS NULL AND user_agent IS NULL AND ip_hash IS NULL AND contact_action IS NULL
			) OR (
				purpose = 'recovery_contact_verification' AND user_id IS NULL AND contact_id IS NOT NULL AND contact_version IS NOT NULL AND contact_version > 0 AND
				contact_action IS NOT NULL AND contact_action IN ('registration', 'replacement') AND proof_format IS NOT NULL AND proof_format IN ('link', 'email_code') AND
				hash_key_id IS NOT NULL AND length(hash_key_id) BETWEEN 1 AND 128 AND token_hash IS NOT NULL AND octet_length(token_hash) = 32 AND
				credential_id IS NULL AND credential_generation IS NULL AND user_security_version IS NULL AND login_method IS NULL AND
				request_or_ticket_id IS NULL AND pre_session_id IS NULL AND idempotency_key IS NULL AND request_fingerprint IS NULL AND
				user_agent IS NULL AND ip_hash IS NULL
			)`,
			"auth_challenge_ip_hash_shape": "ip_hash IS NULL OR octet_length(ip_hash) IN (0, 32)",
		}),
	}
}
