package schema

import (
	"fmt"

	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	e "github.com/huynhanx03/go-common/pkg/database/ent"

	"github.com/huynhanx03/judgify/internal/ent/mixin"
	"github.com/huynhanx03/judgify/pkg/judging"
)

// Submission holds the schema definition for the Submission entity.
type Submission struct {
	ent.Schema
}

const (
	maximumSubmissionIdempotencyKeyBytes = 128
	maximumSubmissionCorrelationIDBytes  = 128
	maximumSubmissionRuntimeKeyBytes     = 64
	maximumJudgeDiagnosticBytes          = 16 << 10
	maximumJudgeErrorCodeBytes           = 64
	maximumJudgeOwnerBytes               = 128
	maximumJudgeWorkerIDBytes            = 128
	maximumJudgeProtocolBytes            = 128
	maximumJudgeDigestTextBytes          = 71
	maximumRunAttempts                   = 100
	maximumJudgePriority                 = 1_000
	maximumAttemptWallTimeMilliseconds   = 24 * 60 * 60 * 1_000
)

// Mixin of the Submission.
func (Submission) Mixin() []ent.Mixin {
	return []ent.Mixin{
		e.UUIDMixin{},
		e.TimeMixin{},
		e.VersionMixin{},
		mixin.SoftDeleteMixin{},
	}
}

// Fields of the Submission.
func (Submission) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("problem_id", uuid.UUID{}).Immutable(),
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.UUID("contest_problem_id", uuid.UUID{}).Optional().Nillable().Immutable(),
		field.Int64("contest_scoring_policy_version").Min(1).Optional().Nillable().Immutable(),
		field.Int64("contest_elapsed_ms").Min(0).Optional().Nillable().Immutable(),
		field.Int64("contest_submission_sequence").Min(1).Optional().Nillable().Immutable(),
		field.Enum("language").
			Values(judging.LanguageValues()...).
			Immutable(),
		field.String("runtime_key").
			NotEmpty().
			MaxLen(maximumSubmissionRuntimeKeyBytes).
			SchemaType(map[string]string{dialect.Postgres: "character varying(64)"}).
			Immutable(),
		field.Text("source_code").
			NotEmpty().
			Immutable(),
		field.String("idempotency_key").
			NotEmpty().
			MaxLen(maximumSubmissionIdempotencyKeyBytes).
			SchemaType(map[string]string{dialect.Postgres: "character varying(128)"}).
			Immutable(),
		field.Bytes("request_hash").NotEmpty().Immutable(),
		field.String("origin_cid").
			NotEmpty().
			MaxLen(maximumSubmissionCorrelationIDBytes).
			SchemaType(map[string]string{dialect.Postgres: "character varying(128)"}).
			Immutable(),
		field.UUID("contest_id", uuid.UUID{}).Optional().Nillable().Immutable(),
	}
}

// Indexes of the Submission.
func (Submission) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "problem_id", "created_at", "id"),
		index.Fields("user_id", "problem_id", "contest_id", "created_at", "id"),
		index.Fields("id", "user_id", "problem_id").Unique(),
		index.Fields("user_id", "idempotency_key").Unique(),
		index.Fields("user_id"),
		index.Fields("problem_id"),
		index.Fields("contest_id"),
		index.Fields("user_id", "created_at", "id"),
		index.Fields("problem_id", "created_at", "id"),
		index.Fields("contest_id", "contest_submission_sequence").Unique(),
		index.Fields("contest_id", "user_id", "problem_id", "contest_submission_sequence"),
	}
}

// Edges of the Submission.
func (Submission) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("problem", Problem.Type).Ref("submissions").Field("problem_id").Unique().Immutable().Required(),
		edge.From("user", User.Type).Ref("submissions").Field("user_id").Unique().Immutable().Required(),
		edge.From("contest", Contest.Type).Ref("submissions").Field("contest_id").Unique().Immutable(),
		edge.To("runs", SubmissionRun.Type),
	}
}

func (Submission) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"submission_source_code_bytes": fmt.Sprintf(
				"octet_length(source_code) BETWEEN 1 AND %d",
				judging.MaximumSourceCodeBytes,
			),
			"submission_nonzero_durable_identity": `id <> ` + problemNilUUIDSQL + `
				AND user_id <> ` + problemNilUUIDSQL + `
				AND problem_id <> ` + problemNilUUIDSQL,
			"submission_request_hash": `octet_length(request_hash) = 32
				AND request_hash <> ` + problemZeroDigestSQL,
			"submission_runtime_key_bound": fmt.Sprintf(
				"octet_length(runtime_key) BETWEEN 1 AND %d AND runtime_key ~ '^[a-z0-9][a-z0-9._-]*$'",
				maximumSubmissionRuntimeKeyBytes,
			),
			"submission_idempotency_key_bound": fmt.Sprintf(
				"octet_length(idempotency_key) BETWEEN 1 AND %d AND idempotency_key ~ '^[ -~]+$'",
				maximumSubmissionIdempotencyKeyBytes,
			),
			"submission_origin_cid_bound": fmt.Sprintf(
				"octet_length(origin_cid) BETWEEN 1 AND %d",
				maximumSubmissionCorrelationIDBytes,
			),
			"submission_positive_version": "version >= 1",
			"submission_contest_snapshot_complete": `(
				contest_id IS NULL AND contest_problem_id IS NULL
				AND contest_scoring_policy_version IS NULL
				AND contest_elapsed_ms IS NULL
				AND contest_submission_sequence IS NULL
			) OR (
				contest_id IS NOT NULL AND contest_problem_id IS NOT NULL
				AND contest_scoring_policy_version >= 1
				AND contest_elapsed_ms >= 0
				AND contest_submission_sequence >= 1
			)`,
		}),
	}
}
