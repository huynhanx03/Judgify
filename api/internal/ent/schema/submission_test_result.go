package schema

import (
	"fmt"
	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
	"github.com/huynhanx03/judgify/internal/status"
)

// SubmissionTestResult is the compact user-facing result for one ordered test
// in one completed run. Inputs and expected outputs remain in the immutable
// test package, never in this row.
type SubmissionTestResult struct{ ent.Schema }

func (SubmissionTestResult) Mixin() []ent.Mixin {
	return []ent.Mixin{
		commonent.UUIDMixin{},
		commonent.TimeMixin{},
		commonent.AppendOnlyMixin{},
	}
}

func (SubmissionTestResult) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("run_id", uuid.UUID{}).Immutable(),
		field.Int("test_number").Positive().Immutable(),
		field.Int("status_id").Min(status.SubmissionAccepted).Max(status.SubmissionOutputLimitExceeded).Immutable(),
		field.Int("time_ms").Min(0).Immutable(),
		field.Int("memory_kb").Min(0).Immutable(),
	}
}

func (SubmissionTestResult) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("run_id", "test_number").Unique(),
		index.Fields("status_id", "created_at", "id"),
	}
}

func (SubmissionTestResult) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("run", SubmissionRun.Type).Ref("test_results").Field("run_id").Unique().Immutable().Required(),
		edge.From("status_entry", Status.Type).Ref("submission_test_results").Field("status_id").Unique().Immutable().Required(),
	}
}

func (SubmissionTestResult) Annotations() []entschema.Annotation {
	return []entschema.Annotation{entsql.Checks(map[string]string{
		"submission_test_result_nonzero_run": fmt.Sprintf("run_id <> %s", problemNilUUIDSQL),
		"submission_test_result_measurements": fmt.Sprintf(
			"test_number >= 1 AND time_ms >= 0 AND memory_kb >= 0 AND status_id BETWEEN %d AND %d",
			status.SubmissionAccepted, status.SubmissionOutputLimitExceeded,
		),
	})}
}
