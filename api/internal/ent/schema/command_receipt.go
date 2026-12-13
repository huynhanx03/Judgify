package schema

import (
	"encoding/json"

	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
)

// CommandReceipt stores the replay result of a committed command. Sensitive
// authentication responses remain encrypted; event delivery stays in outbox_events.
type CommandReceipt struct{ ent.Schema }

func (CommandReceipt) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}}
}

func (CommandReceipt) Fields() []ent.Field {
	return []ent.Field{
		field.String("receipt_type").NotEmpty().MaxLen(64).Immutable(),
		field.String("scope_type").NotEmpty().MaxLen(64).Immutable(),
		field.String("scope_id").NotEmpty().MaxLen(128).Immutable(),
		field.UUID("tenant_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.UUID("idempotency_key", uuid.UUID{}).Immutable(),
		field.Bytes("request_fingerprint").MaxLen(32).Optional().Nillable().Sensitive().Immutable(),
		field.String("fingerprint_key_id").MaxLen(128).Optional().Nillable().Immutable(),
		field.JSON("result_payload", json.RawMessage{}).
			SchemaType(postgresJSONBType()).
			Optional().Immutable(),
		field.JSON("result_metadata", json.RawMessage{}).
			SchemaType(postgresJSONBType()).
			Optional().Immutable(),
		field.Bytes("response_ciphertext").Optional().Nillable().Sensitive().Immutable(),
		field.String("encryption_key_id").MaxLen(128).Optional().Nillable().Immutable(),
		field.Time("expires_at").Optional().Nillable().Immutable(),
		field.Time("recovered_at").Optional().Nillable(),
		field.Time("erased_at").Optional().Nillable(),
		field.UUID("audit_id", uuid.UUID{}).Optional().Nillable().Immutable(),
	}
}

func (CommandReceipt) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("receipt_type", "scope_type", "scope_id", "idempotency_key").
			Unique().StorageKey("command_receipts_scope_key"),
		index.Fields("receipt_type", "expires_at", "id").
			StorageKey("command_receipts_expiry").
			Annotations(entsql.IndexWhere("expires_at IS NOT NULL")),
		index.Fields("audit_id").Unique().
			StorageKey("command_receipts_audit_id_key").
			Annotations(entsql.IndexWhere("audit_id IS NOT NULL")),
	}
}

func (CommandReceipt) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"command_receipt_type_closed": "receipt_type IN ('auth.refresh.v1', 'auth.session_issuance.v1', 'auth.session_command.v1', 'auth.recovery_contact.v1', 'operation.control.v1', 'material.command.v1', 'cultivation.ranking.refresh.v1', 'contest.lifecycle.v1', 'contest.registration.v1')",
			"command_receipt_result_shape": `(
				(result_payload IS NOT NULL AND response_ciphertext IS NULL AND encryption_key_id IS NULL) OR
				(result_payload IS NULL AND response_ciphertext IS NOT NULL AND encryption_key_id IS NOT NULL)
			)`,
			"command_receipt_fingerprint_key":   "fingerprint_key_id IS NULL OR request_fingerprint IS NOT NULL",
			"command_receipt_fingerprint_size":  "request_fingerprint IS NULL OR octet_length(request_fingerprint) = 32",
			"command_receipt_audit_type":        "(receipt_type = 'operation.control.v1' AND audit_id IS NOT NULL) OR (receipt_type <> 'operation.control.v1' AND audit_id IS NULL)",
			"command_receipt_expiry_policy":     "(receipt_type IN ('operation.control.v1', 'material.command.v1', 'cultivation.ranking.refresh.v1', 'contest.lifecycle.v1', 'contest.registration.v1') AND expires_at IS NULL) OR (receipt_type NOT IN ('operation.control.v1', 'material.command.v1', 'cultivation.ranking.refresh.v1', 'contest.lifecycle.v1', 'contest.registration.v1') AND expires_at IS NOT NULL)",
			"command_receipt_sensitive_result":  "(receipt_type IN ('auth.refresh.v1', 'auth.session_issuance.v1') AND response_ciphertext IS NOT NULL) OR (receipt_type NOT IN ('auth.refresh.v1', 'auth.session_issuance.v1') AND result_payload IS NOT NULL)",
			"command_receipt_ciphertext_size":   "response_ciphertext IS NULL OR octet_length(response_ciphertext) > 0",
			"command_receipt_encryption_key":    "encryption_key_id IS NULL OR length(encryption_key_id) > 0",
			"command_receipt_issuance_metadata": "receipt_type NOT IN ('auth.refresh.v1', 'auth.session_issuance.v1') OR (result_metadata IS NOT NULL AND jsonb_typeof(result_metadata) = 'object')",
			"command_receipt_metadata_shape":    "result_metadata IS NULL OR jsonb_typeof(result_metadata) = 'object'",
			"command_receipt_payload_shape":     "result_payload IS NULL OR jsonb_typeof(result_payload) = 'object'",
		}),
	}
}
