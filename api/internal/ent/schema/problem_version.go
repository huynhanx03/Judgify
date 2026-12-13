package schema

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
)

// ProblemVersion is an immutable, complete snapshot of one saved Problem state.
type ProblemVersion struct{ ent.Schema }

func (ProblemVersion) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.AppendOnlyMixin{}}
}

func (ProblemVersion) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(commonent.NewUUID).Immutable(),
		field.UUID("problem_id", uuid.UUID{}).Immutable(),
		field.Int64("version").Min(1).Immutable(),
		field.JSON("snapshot", json.RawMessage{}).SchemaType(postgresJSONBType()).Immutable(),
		field.Bytes("snapshot_checksum").NotEmpty().Immutable(),
		field.UUID("created_by", uuid.UUID{}).Immutable(),
		field.Time("created_at").Default(func() time.Time { return time.Now().UTC() }).Immutable().Annotations(entsql.Default("CURRENT_TIMESTAMP")),
	}
}

func (ProblemVersion) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("problem", Problem.Type).Ref("versions").Field("problem_id").Unique().Required().Immutable(),
		edge.To("submission_runs", SubmissionRun.Type),
	}
}

func (ProblemVersion) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("problem_id", "version").Unique(),
		index.Fields("id", "problem_id").Unique(),
	}
}
