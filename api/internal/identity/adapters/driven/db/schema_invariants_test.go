package db_test

import (
	"slices"
	"strings"
	"testing"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschemaapi "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"github.com/stretchr/testify/require"

	entschema "github.com/huynhanx03/judgify/internal/ent/schema"
)

type fieldSchema interface{ Fields() []ent.Field }
type mixinSchema interface{ Mixin() []ent.Mixin }
type indexSchema interface{ Indexes() []ent.Index }
type annotationSchema interface {
	Annotations() []entschemaapi.Annotation
}

func TestSchemaInvariants(t *testing.T) {
	t.Run("closed security states", testClosedSecurityStates)
	t.Run("opaque secret storage", testOpaqueSecretStorage)
	t.Run("refresh rotation identity", testRefreshRotationIdentity)
	t.Run("recoverable issuance identity", testIssuanceIdentity)
	t.Run("bounded recovery contacts", testRecoveryContactCardinality)
	t.Run("oauth provider identity", testOAuthIdentity)
	t.Run("authorization singleton and catalog", testAuthorizationState)
	t.Run("flat profile attributes", testFlatProfileAttributes)
	t.Run("operational polling indexes", testOperationalIndexes)
}

func testClosedSecurityStates(t *testing.T) {
	t.Helper()
	userFields := fields(entschema.User{})
	require.Contains(t, userFields, "status_id")
	requireEnum(t, entschema.AuthSession{}, "status", "active", "revoked", "expired")
	requireEnum(t, entschema.AuthRefreshToken{}, "status", "issued", "consumed", "revoked")
	requireEnum(t, entschema.UserRecoveryContact{}, "status", "pending", "verified", "revoked")
	requireEnum(t, entschema.UserRecoveryContact{}, "purpose", "registration", "replacement", "oauth_link")
	requireEnum(t, entschema.AuthChallenge{}, "purpose", "mfa_login", "password_reset", "recovery_contact_verification")
	requireEnum(t, entschema.AuthChallenge{}, "status", "pending", "consumed", "superseded", "expired", "exhausted")
	requireEnum(t, entschema.OutboxEvent{}, "state", "pending", "leased", "published", "dead", "cancelled")
	requireEnum(t, entschema.OAuthFlow{}, "status", "pending", "consumed", "expired")
	requireNamedCheck(t, entschema.User{}, "user_status_closed")
	requireNamedCheck(t, entschema.AuthSession{}, "auth_session_status_closed")
	requireNamedCheck(t, entschema.AuthRefreshToken{}, "auth_refresh_status_closed")
	requireNamedCheck(t, entschema.UserRecoveryContact{}, "recovery_contact_status_closed")
	requireNamedCheck(t, entschema.AuthChallenge{}, "auth_challenge_purpose_closed")
	requireNamedCheck(t, entschema.AuthChallenge{}, "auth_challenge_status_closed")
	requireNamedCheck(t, entschema.AuthChallenge{}, "auth_challenge_proof_shape")
	requireNamedCheck(t, entschema.OutboxEvent{}, "outbox_payload_retention_shape")
	requireNamedCheck(t, entschema.OutboxEvent{}, "outbox_state_timestamps")
	requireNamedCheck(t, entschema.OAuthFlow{}, "oauth_flow_status_closed")
	requireNamedCheck(t, entschema.OAuthFlow{}, "oauth_flow_completion_shape")
	requireNamedCheck(t, entschema.Role{}, "role_status_closed")
	requireNamedCheck(t, entschema.CommandReceipt{}, "command_receipt_type_closed")
	requireNamedCheck(t, entschema.CommandReceipt{}, "command_receipt_result_shape")
	requireNamedCheck(t, entschema.CommandReceipt{}, "command_receipt_issuance_metadata")
	requireNamedCheck(t, entschema.CommandReceipt{}, "command_receipt_expiry_policy")
	requireNamedCheck(t, entschema.CommandReceipt{}, "command_receipt_fingerprint_size")
}

func testOpaqueSecretStorage(t *testing.T) {
	t.Helper()
	schemas := []fieldSchema{
		entschema.AuthRefreshToken{},
		entschema.CommandReceipt{},
		entschema.UserRecoveryContact{},
		entschema.AuthChallenge{},
		entschema.OutboxEvent{},
		entschema.OAuthFlow{},
	}
	for _, schema := range schemas {
		for _, descriptor := range fields(schema) {
			name := descriptor.Name
			for _, forbidden := range []string{
				"raw_token", "raw_secret", "refresh_token", "reset_token", "verification_token",
				"email_address", "recipient_address", "ip_address", "pkce_verifier",
			} {
				require.NotEqualf(t, forbidden, name, "%T persists forbidden plaintext field %q", schema, name)
			}
			if strings.HasSuffix(name, "_hash") || strings.HasSuffix(name, "_ciphertext") {
				require.Truef(t, descriptor.Sensitive, "%T.%s must be redacted by Ent", schema, name)
			}
		}
	}

	requireUniqueField(t, entschema.AuthRefreshToken{}, "token_hash")
	requireField(t, entschema.AuthChallenge{}, "hash_key_id")
	requireUniqueIndex(t, entschema.AuthChallenge{}, "hash_key_id", "token_hash")
	requireUniqueField(t, entschema.OAuthFlow{}, "state_hash")
	requirePartialUniqueIndex(t, entschema.OAuthFlow{}, "ticket_hash IS NOT NULL", "ticket_hash")
	receiptFields := fields(entschema.CommandReceipt{})
	require.True(t, receiptFields["request_fingerprint"] != nil && receiptFields["request_fingerprint"].Sensitive)
	require.True(t, receiptFields["response_ciphertext"] != nil && receiptFields["response_ciphertext"].Sensitive)
	outboxFields := fields(entschema.OutboxEvent{})
	require.True(t, outboxFields["payload"] != nil && outboxFields["payload"].Immutable)
	require.True(t, outboxFields["payload_expires_at"] != nil && outboxFields["payload_expires_at"].Immutable)
}

func testRefreshRotationIdentity(t *testing.T) {
	t.Helper()
	requireUniqueIndex(t, entschema.CommandReceipt{}, "receipt_type", "scope_type", "scope_id", "idempotency_key")
	requireIndex(t, entschema.AuthSession{}, "user_id", "status")
	requireIndex(t, entschema.AuthSession{}, "family_id")
	requireIndex(t, entschema.AuthSession{}, "status", "idle_expires_at")
	requireIndex(t, entschema.AuthSession{}, "status", "absolute_expires_at")
	requireIndex(t, entschema.AuthSession{}, "user_id", "created_at", "id")
}

func testIssuanceIdentity(t *testing.T) {
	t.Helper()
	requireNamedCheck(t, entschema.CommandReceipt{}, "command_receipt_metadata_shape")
}

func testRecoveryContactCardinality(t *testing.T) {
	t.Helper()
	requirePartialUniqueIndex(t, entschema.UserRecoveryContact{}, "status = 'verified'", "user_id", "kind")
	requirePartialUniqueIndex(t, entschema.UserRecoveryContact{}, "status = 'pending'", "user_id", "kind")
	requireIndex(t, entschema.UserRecoveryContact{}, "fingerprint_hash")
	requireIndex(t, entschema.UserRecoveryContact{}, "lookup_hash")
	requireIndex(t, entschema.AuthChallenge{}, "contact_id", "contact_version", "purpose", "status", "created_at")
}

func testOAuthIdentity(t *testing.T) {
	t.Helper()
	requireUniqueIndex(t, entschema.FederatedIdentity{}, "provider", "provider_subject")
	requirePartialUniqueIndex(t, entschema.OAuthFlow{}, "completion_ticket_id IS NOT NULL", "completion_ticket_id")
}

func testAuthorizationState(t *testing.T) {
	t.Helper()
	stateFields := fields(entschema.AuthorizationState{})
	require.Contains(t, stateFields, "id")
	require.Equal(t, "default", stateFields["id"].Default)
	requireUniqueField(t, entschema.AuthorizationResource{}, "key")
	requireUniqueIndex(t, entschema.AuthorizationAction{}, "resource_id", "key")
}

func testFlatProfileAttributes(t *testing.T) {
	t.Helper()
	definitionFields := fields(entschema.AttributeDefinition{})
	require.NotContains(t, definitionFields, "key")
	requireEnum(t, entschema.AttributeDefinition{}, "data_type", "string", "number", "boolean", "date")
	requireEnum(t, entschema.AttributeDefinition{}, "visibility", "public", "private", "admin")
	require.Contains(t, definitionFields, "version")
	require.Contains(t, definitionFields, "required")
	for _, removed := range []string{"tenant_id", "active_revision_id", "draft_revision_id"} {
		require.NotContains(t, definitionFields, removed)
	}

	valueFields := fields(entschema.UserAttributeValue{})
	requireUniqueIndex(t, entschema.UserAttributeValue{}, "user_id", "attribute_id")
	for _, removed := range []string{"tenant_id", "definition_revision_id", "source_revision_id", "source_value_version"} {
		require.NotContains(t, valueFields, removed)
	}
}

func testOperationalIndexes(t *testing.T) {
	t.Helper()
	requireIndex(t, entschema.OutboxEvent{}, "state", "next_attempt_at", "occurred_at", "id")
	requireIndex(t, entschema.OutboxEvent{}, "state", "leased_until")
	requireIndex(t, entschema.OAuthFlow{}, "status", "expires_at")
	requireIndex(t, entschema.OAuthFlow{}, "status", "completion_expires_at")
	requireIndex(t, entschema.CommandReceipt{}, "receipt_type", "expires_at", "id")
}

func fields(schema fieldSchema) map[string]*field.Descriptor {
	result := make(map[string]*field.Descriptor)
	for _, schemaField := range schema.Fields() {
		descriptor := schemaField.Descriptor()
		result[descriptor.Name] = descriptor
	}
	if schemaWithMixins, ok := schema.(mixinSchema); ok {
		for _, inherited := range schemaWithMixins.Mixin() {
			mixinFields, ok := inherited.(fieldSchema)
			if !ok {
				continue
			}
			for _, schemaField := range mixinFields.Fields() {
				descriptor := schemaField.Descriptor()
				result[descriptor.Name] = descriptor
			}
		}
	}
	return result
}

func requireEnum(t *testing.T, schema fieldSchema, name string, expected ...string) {
	t.Helper()
	descriptor, ok := fields(schema)[name]
	require.Truef(t, ok, "%T is missing field %q", schema, name)
	actual := make([]string, 0, len(descriptor.Enums))
	for _, enum := range descriptor.Enums {
		actual = append(actual, enum.V)
	}
	require.Equal(t, expected, actual, "%T.%s enum drifted", schema, name)
}

func requireUniqueIndex(t *testing.T, schema indexSchema, expected ...string) {
	t.Helper()
	requireIndexMatching(t, schema, true, "", expected...)
}

func requireUniqueField(t *testing.T, schema fieldSchema, name string) {
	t.Helper()
	descriptor, ok := fields(schema)[name]
	require.Truef(t, ok, "%T is missing field %q", schema, name)
	require.Truef(t, descriptor.Unique, "%T.%s must be unique", schema, name)
}

func requireField(t *testing.T, schema fieldSchema, name string) {
	t.Helper()
	_, ok := fields(schema)[name]
	require.Truef(t, ok, "%T is missing field %q", schema, name)
}

func requireIndex(t *testing.T, schema indexSchema, expected ...string) {
	t.Helper()
	requireIndexMatching(t, schema, false, "", expected...)
}

func requirePartialUniqueIndex(t *testing.T, schema indexSchema, predicate string, expected ...string) {
	t.Helper()
	requireIndexMatching(t, schema, true, predicate, expected...)
}

func requireIndexMatching(t *testing.T, schema indexSchema, unique bool, predicate string, expected ...string) {
	t.Helper()
	for _, schemaIndex := range schema.Indexes() {
		descriptor := schemaIndex.Descriptor()
		if !slices.Equal(descriptor.Fields, expected) || unique && !descriptor.Unique {
			continue
		}
		if predicate == "" {
			return
		}
		for _, annotation := range descriptor.Annotations {
			if sqlAnnotation, ok := annotation.(*entsql.IndexAnnotation); ok && sqlAnnotation.Where == predicate {
				return
			}
		}
	}
	require.Failf(t, "missing index", "%T needs unique=%v predicate=%q fields=%v", schema, unique, predicate, expected)
}

func requireNamedCheck(t *testing.T, schema annotationSchema, name string) {
	t.Helper()
	for _, annotation := range schema.Annotations() {
		sqlAnnotation, ok := annotation.(*entsql.Annotation)
		if !ok {
			continue
		}
		if expression := strings.TrimSpace(sqlAnnotation.Checks[name]); expression != "" {
			return
		}
	}
	require.Failf(t, "missing database check", "%T needs named CHECK constraint %q", schema, name)
}
