package schema

import (
	"regexp"

	"entgo.io/ent"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

var statusTranslationKey = regexp.MustCompile(`^status\.[a-z0-9_-]+(\.[a-z0-9_-]+)*\.(name|description)$`)

// Status stores a stable numeric state and the i18n keys used to render it.
type Status struct{ ent.Schema }

func (Status) Fields() []ent.Field {
	return []ent.Field{
		field.Int("id").Positive().Immutable(),
		field.String("name").NotEmpty().MaxLen(128).Match(statusTranslationKey).Immutable(),
		field.String("description").NotEmpty().MaxLen(128).Match(statusTranslationKey).Immutable(),
	}
}

func (Status) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("name").Unique(),
		index.Fields("description").Unique(),
	}
}

func (Status) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("users", User.Type),
		edge.To("problems", Problem.Type),
		edge.To("materials", Material.Type),
		edge.To("submission_runs", SubmissionRun.Type),
		edge.To("submission_test_results", SubmissionTestResult.Type),
		edge.To("attribute_definitions", AttributeDefinition.Type),
		edge.To("contests", Contest.Type),
		edge.To("contest_registrations", ContestRegistration.Type),
	}
}

func (Status) Annotations() []entschema.Annotation { return nil }
