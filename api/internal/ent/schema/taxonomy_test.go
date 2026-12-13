package schema

import (
	"testing"

	"entgo.io/ent"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/field"

	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

func TestTaxonomyStableVersionsAreRequiredPositiveAndDefaultOne(t *testing.T) {
	t.Parallel()

	for name, currentSchema := range map[string]interface {
		Fields() []ent.Field
		Mixin() []ent.Mixin
		Annotations() []entschema.Annotation
	}{
		"difficulty": Difficulty{},
		"tag":        Tag{},
		"element":    Element{},
	} {
		name, currentSchema := name, currentSchema
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			descriptor := schemaFieldsWithMixins(t, currentSchema)["version"]
			if descriptor == nil {
				t.Fatal("field \"version\" is missing")
			}
			if descriptor.Optional || descriptor.Nillable {
				t.Fatalf("version descriptor = optional:%t nillable:%t, want required", descriptor.Optional, descriptor.Nillable)
			}
			if got, ok := descriptor.Default.(int64); !ok || got != 1 {
				t.Fatalf("version default = %#v, want int64(1)", descriptor.Default)
			}
			requireInt64PositiveValidator(t, descriptor)

			checks := sqlChecks(t, currentSchema.Annotations())
			if got, want := checks[name+"_positive_version"], "version >= 1"; got != want {
				t.Fatalf("%s positive version check = %q, want %q", name, got, want)
			}
		})
	}
}

func TestTaxonomyDifficultyRewardUsesClosedServerOwnedBounds(t *testing.T) {
	t.Parallel()

	descriptor := requiredFieldDescriptor(t, (Difficulty{}).Fields(), "exp_reward")
	if validateInt64Field(descriptor, -1) == nil {
		t.Fatal("difficulty exp reward accepts -1")
	}
	if err := validateInt64Field(descriptor, problemcontract.MaximumBaseExperience); err != nil {
		t.Fatalf("difficulty exp reward rejects maximum: %v", err)
	}
	if validateInt64Field(descriptor, problemcontract.MaximumBaseExperience+1) == nil {
		t.Fatal("difficulty exp reward accepts maximum + 1")
	}
}

func requiredFieldDescriptor(t *testing.T, fields []ent.Field, name string) *field.Descriptor {
	t.Helper()
	for _, schemaField := range fields {
		descriptor := schemaField.Descriptor()
		if descriptor.Name == name {
			return descriptor
		}
	}
	t.Fatalf("field %q is missing", name)
	return nil
}

func requireInt64PositiveValidator(t *testing.T, descriptor *field.Descriptor) {
	t.Helper()
	for _, validator := range descriptor.Validators {
		validate, ok := validator.(func(int64) error)
		if !ok {
			continue
		}
		if validate(0) != nil && validate(1) == nil {
			return
		}
	}
	t.Fatalf("field %q does not reject 0 and accept 1", descriptor.Name)
}

func validateInt64Field(descriptor *field.Descriptor, value int64) error {
	for _, validator := range descriptor.Validators {
		if validate, ok := validator.(func(int64) error); ok {
			if err := validate(value); err != nil {
				return err
			}
		}
	}
	return nil
}
