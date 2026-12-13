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

// SubmissionRun is one explicit evaluation of a submission against a pinned
// immutable problem version. Worker retries reuse the run and advance its
// fencing epoch; a rejudge creates the next run number.
type SubmissionRun struct{ ent.Schema }

func (SubmissionRun) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}}
}

func (SubmissionRun) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("submission_id", uuid.UUID{}).Immutable(),
		field.Int("run_number").Positive().Immutable(),
		field.UUID("problem_version_id", uuid.UUID{}).Immutable(),
		field.UUID("runtime_profile_id", uuid.UUID{}).Immutable(),
		field.UUID("activated_capability_id", uuid.UUID{}).Immutable(),
		field.Bytes("execution_checksum").NotEmpty().Immutable(),
		field.Enum("lane").Values("contest", "regular", "maintenance").Default("regular").Immutable(),
		field.Int("base_priority").Min(-maximumJudgePriority).Max(maximumJudgePriority).Default(0).Immutable(),
		field.Int("max_attempts").Min(1).Max(maximumRunAttempts).Default(5).Immutable(),
		field.String("origin_cid").NotEmpty().MaxLen(maximumSubmissionCorrelationIDBytes).Immutable(),
		field.String("origin_traceparent").MaxLen(55).Optional().Nillable().Immutable(),
		field.Int("status_id").Min(status.SubmissionQueued).Max(status.SubmissionCancelled),
		field.Int("attempt_count").Min(0).Default(0),
		field.Int64("lease_epoch").Min(0).Default(0),
		field.Time("lease_until").Optional().Nillable(),
		field.Time("retry_at").Optional().Nillable(),
		field.String("lease_owner").MaxLen(maximumJudgeOwnerBytes).Optional().Nillable(),
		field.Bytes("lease_token_hash").Sensitive().Optional().Nillable(),
		field.UUID("worker_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("worker_boot_id", uuid.UUID{}).Optional().Nillable(),
		field.Time("heartbeat_at").Optional().Nillable(),
		field.Time("started_at").Optional().Nillable(),
		field.Time("completed_at").Optional().Nillable(),
		field.Int("passed_count").Min(0).Default(0),
		field.String("compile_diagnostic_summary").MaxLen(maximumJudgeDiagnosticBytes).
			Optional().Nillable().Sensitive(),
	}
}

func (SubmissionRun) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("submission_id", "run_number").Unique(),
		index.Fields("id", "submission_id").Unique().StorageKey("submission_runs_id_submission_identity"),
		index.Fields("id", "submission_id", "run_number").Unique().StorageKey("submission_runs_active_identity"),
		index.Fields("status_id", "created_at", "id"),
		index.Fields("status_id", "lane", "retry_at", "created_at", "id"),
		index.Fields("status_id", "lease_until"),
		index.Fields("worker_id", "worker_boot_id", "status_id"),
		index.Fields("submission_id", "created_at", "id"),
	}
}

func (SubmissionRun) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("submission", Submission.Type).Ref("runs").Field("submission_id").Unique().Immutable().Required(),
		edge.From("problem_version", ProblemVersion.Type).Ref("submission_runs").Field("problem_version_id").Unique().Immutable().Required(),
		edge.From("runtime_profile", RuntimeProfile.Type).Ref("submission_runs").Field("runtime_profile_id").Unique().Immutable().Required(),
		edge.From("activated_capability", ActivatedJudgeCapability.Type).Ref("submission_runs").Field("activated_capability_id").Unique().Immutable().Required(),
		edge.From("status_entry", Status.Type).Ref("submission_runs").Field("status_id").Unique().Required(),
		edge.To("test_results", SubmissionTestResult.Type),
	}
}

func (SubmissionRun) Annotations() []entschema.Annotation {
	return []entschema.Annotation{entsql.Checks(map[string]string{
		"submission_run_execution_checksum": fmt.Sprintf("octet_length(execution_checksum) = 32 AND execution_checksum <> %s", problemZeroDigestSQL),
		"submission_run_positive_identity": fmt.Sprintf(
			"submission_id <> %s AND problem_version_id <> %s AND runtime_profile_id <> %s AND activated_capability_id <> %s",
			problemNilUUIDSQL, problemNilUUIDSQL, problemNilUUIDSQL, problemNilUUIDSQL,
		),
		"submission_run_execution_bounds":   fmt.Sprintf("run_number >= 1 AND attempt_count BETWEEN 0 AND %d AND lease_epoch >= 0 AND passed_count >= 0 AND max_attempts BETWEEN 1 AND %d", maximumRunAttempts, maximumRunAttempts),
		"submission_run_origin_cid":         fmt.Sprintf("octet_length(origin_cid) BETWEEN 1 AND %d", maximumSubmissionCorrelationIDBytes),
		"submission_run_origin_traceparent": "origin_traceparent IS NULL OR (octet_length(origin_traceparent) = 55 AND origin_traceparent ~ '^[0-9a-f]{2}-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$')",
		"submission_run_diagnostic_bound": fmt.Sprintf(
			"compile_diagnostic_summary IS NULL OR octet_length(compile_diagnostic_summary) BETWEEN 1 AND %d",
			maximumJudgeDiagnosticBytes,
		),
		"submission_run_lifecycle": fmt.Sprintf(`(
			status_id = %d AND completed_at IS NULL AND lease_until IS NULL AND lease_owner IS NULL AND lease_token_hash IS NULL AND worker_id IS NULL AND worker_boot_id IS NULL AND passed_count = 0
		) OR (
			status_id = %d AND started_at IS NOT NULL AND completed_at IS NULL AND lease_until IS NOT NULL AND lease_owner IS NOT NULL AND lease_token_hash IS NOT NULL AND worker_id IS NOT NULL AND worker_boot_id IS NOT NULL
		) OR (
			status_id BETWEEN %d AND %d AND completed_at IS NOT NULL AND lease_until IS NULL AND lease_owner IS NULL AND lease_token_hash IS NULL AND worker_id IS NULL AND worker_boot_id IS NULL
			AND (status_id = %d OR started_at IS NOT NULL)
		) OR (
			status_id = %d AND completed_at IS NOT NULL AND (
				(lease_until IS NULL AND lease_owner IS NULL AND lease_token_hash IS NULL AND worker_id IS NULL AND worker_boot_id IS NULL)
				OR (lease_until IS NOT NULL AND lease_owner IS NOT NULL AND lease_token_hash IS NOT NULL AND worker_id IS NOT NULL AND worker_boot_id IS NOT NULL)
			)
		)`,
			status.SubmissionQueued,
			status.SubmissionJudging,
			status.SubmissionAccepted,
			status.SubmissionSystemError,
			status.SubmissionCancelled,
			status.SubmissionCancelled,
		),
		"submission_run_lease_identity": `(
			lease_token_hash IS NULL AND lease_owner IS NULL AND worker_id IS NULL AND worker_boot_id IS NULL AND heartbeat_at IS NULL
		) OR (
			lease_token_hash IS NOT NULL AND octet_length(lease_token_hash) = 32 AND lease_owner IS NOT NULL AND worker_id IS NOT NULL AND worker_boot_id IS NOT NULL AND heartbeat_at IS NOT NULL
		)`,
		"submission_run_retry_schedule": fmt.Sprintf("retry_at IS NULL OR (status_id = %d AND lease_until IS NULL)", status.SubmissionQueued),
	})}
}
