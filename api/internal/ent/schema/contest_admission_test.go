package schema

import (
	"testing"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"github.com/stretchr/testify/require"
)

func TestContestAdmissionSchemaUsesCatalogStatusAndDurablePolicy(t *testing.T) {
	t.Parallel()

	fields := schemaFieldsWithMixins(t, Contest{})
	require.Equal(t, field.TypeInt, fields["status_id"].Info.Type)
	require.False(t, fields["status_id"].Optional)
	require.Contains(t, fields, "version")
	require.Contains(t, fields, "registration_mode")
	require.Contains(t, fields, "registration_opens_at")
	require.Contains(t, fields, "registration_closes_at")
	require.Contains(t, fields, "next_submission_sequence")
	require.True(t, fields["max_participants"].Optional)
	require.True(t, fields["max_participants"].Nillable)
}

func TestContestRegistrationSchemaUsesCatalogStatusAndRetainsRegistrationHistory(t *testing.T) {
	t.Parallel()

	fields := schemaFieldsWithMixins(t, ContestRegistration{})
	require.Equal(t, field.TypeInt, fields["status_id"].Info.Type)
	require.False(t, fields["status_id"].Optional)
	require.Equal(t, []string{"explicit", "implicit_open", "admin"}, enumValues(t, fields["source"]))
	for _, name := range []string{"version", "registered_at", "withdrawn_at", "banned_at", "reason"} {
		require.Contains(t, fields, name)
	}
	require.True(t, hasExactUniqueFields(ContestRegistration{}.Indexes(), "contest_id", "user_id"))
}

func TestContestProblemSnapshotIdentityIsUnique(t *testing.T) {
	t.Parallel()

	fields := schemaFieldsByName(t, ContestProblem{}.Fields())
	for _, name := range []string{
		"contest_id", "problem_id", "problem_version_id", "testset_revision_id",
		"checker_key", "checker_version", "checker_config", "allowed_runtime_keys", "snapshot_checksum",
	} {
		require.Contains(t, fields, name)
	}
	require.True(t, hasExactUniqueFields(ContestProblem{}.Indexes(), "contest_id", "problem_id"))
	require.True(t, hasExactUniqueFields(ContestProblem{}.Indexes(), "contest_id", "alias"))
	require.True(t, hasExactUniqueFields(ContestProblem{}.Indexes(), "contest_id", "display_order"))
}

func TestContestProblemSnapshotUsesImmutableUUIDRecordFields(t *testing.T) {
	t.Parallel()
	descriptors := schemaFieldsWithMixins(t, ContestProblem{})
	for _, name := range []string{"id", "created_at"} {
		require.Contains(t, descriptors, name)
		require.True(t, descriptors[name].Immutable)
	}
}

func schemaFieldsByName(t *testing.T, fields []ent.Field) map[string]*field.Descriptor {
	t.Helper()
	result := make(map[string]*field.Descriptor, len(fields))
	for _, item := range fields {
		descriptor := item.Descriptor()
		result[descriptor.Name] = descriptor
	}
	return result
}

func schemaFieldsWithMixins(t *testing.T, schema interface {
	Fields() []ent.Field
	Mixin() []ent.Mixin
}) map[string]*field.Descriptor {
	t.Helper()
	fields := append([]ent.Field(nil), schema.Fields()...)
	for _, mixin := range schema.Mixin() {
		fields = append(fields, mixin.Fields()...)
	}
	return schemaFieldsByName(t, fields)
}

func enumValues(t *testing.T, descriptor *field.Descriptor) []string {
	t.Helper()
	require.NotNil(t, descriptor)
	values := make([]string, 0, len(descriptor.Enums))
	for _, enum := range descriptor.Enums {
		values = append(values, enum.V)
	}
	return values
}

func hasExactUniqueFields(indexes []ent.Index, names ...string) bool {
	for _, item := range indexes {
		descriptor := item.Descriptor()
		if !descriptor.Unique || len(descriptor.Fields) != len(names) {
			continue
		}
		match := true
		for index, name := range names {
			if descriptor.Fields[index] != name {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
