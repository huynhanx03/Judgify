package schema

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
)

// MaterialVersion is an immutable saved Material snapshot.
type MaterialVersion struct{ ent.Schema }

func (MaterialVersion) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.AppendOnlyMixin{}}
}

func (MaterialVersion) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(commonent.NewUUID).Immutable(),
		field.UUID("material_id", uuid.UUID{}).Immutable(),
		field.Int64("version").Min(1).Immutable(),
		field.JSON("snapshot", json.RawMessage{}).SchemaType(postgresJSONBType()).Immutable(),
		field.Bytes("snapshot_checksum").NotEmpty().Immutable(),
		field.UUID("created_by", uuid.UUID{}).Immutable(),
		field.UUID("render_source_id", uuid.UUID{}).Immutable(),
		field.Enum("render_source_kind").Values("material_body").Immutable(),
		field.Bytes("source_checksum").NotEmpty().Immutable(),
		field.UUID("render_artifact_id", uuid.UUID{}).Immutable(),
		field.Time("created_at").Default(func() time.Time { return time.Now().UTC() }).
			Immutable().Annotations(entsql.Default("CURRENT_TIMESTAMP")),
	}
}

func (MaterialVersion) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("material", Material.Type).Ref("versions").
			Field("material_id").Unique().Required().Immutable(),
		edge.From("creator", User.Type).Ref("created_material_versions").
			Field("created_by").Unique().Required().Immutable(),
	}
}

func (MaterialVersion) Indexes() []ent.Index {
	return []ent.Index{index.Fields("material_id", "version").Unique()}
}

func (MaterialVersion) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"material_version_identity":       "id <> '00000000-0000-0000-0000-000000000000'::uuid AND material_id <> '00000000-0000-0000-0000-000000000000'::uuid AND created_by <> '00000000-0000-0000-0000-000000000000'::uuid AND render_source_id <> '00000000-0000-0000-0000-000000000000'::uuid AND render_artifact_id <> '00000000-0000-0000-0000-000000000000'::uuid",
			"material_version_checksum_shape": "octet_length(snapshot_checksum) = 32 AND octet_length(source_checksum) = 32",
			"material_version_positive":       "version >= 1",
		}),
	}
}
