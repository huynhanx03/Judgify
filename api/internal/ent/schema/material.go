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
	"github.com/huynhanx03/judgify/internal/ent/mixin"
	materialcontract "github.com/huynhanx03/judgify/internal/material/contract"
)

// Material stores the current published content for one tenant.
type Material struct{ ent.Schema }

func (Material) Mixin() []ent.Mixin {
	return []ent.Mixin{
		commonent.UUIDMixin{},
		commonent.TimeMixin{},
		commonent.VersionMixin{},
		mixin.TenantOwnedMixin{},
	}
}

func (Material) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("author_id", uuid.UUID{}),
		field.String("title").NotEmpty().MaxLen(materialcontract.MaximumTitleBytes),
		field.String("description").NotEmpty().MaxLen(materialcontract.MaximumDescriptionBytes),
		field.Text("content").NotEmpty().MaxLen(materialcontract.MaximumContentBytes).Sensitive(),
		field.UUID("difficulty_id", uuid.UUID{}),
		field.Int("status_id").Default(int(materialcontract.StatusPublished)).
			Min(int(materialcontract.StatusPublished)).Max(int(materialcontract.StatusArchived)),
		field.Enum("visibility").Values("public", "authenticated").Default("public"),
		field.Int("estimated_read_minutes").Min(1).Max(24 * 60),
		field.UUID("render_source_id", uuid.UUID{}),
		field.Enum("render_source_kind").Values("material_body"),
		field.Bytes("source_checksum").NotEmpty(),
		field.UUID("render_artifact_id", uuid.UUID{}),
	}
}

func (Material) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status_id", "created_at", "id"),
		index.Fields("author_id", "status_id", "created_at", "id"),
	}
}

func (Material) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("status_entry", Status.Type).Ref("materials").Field("status_id").Unique().Required(),
		edge.From("author", User.Type).Ref("materials").Field("author_id").Unique().Required(),
		edge.From("difficulty", Difficulty.Type).Ref("materials").Field("difficulty_id").Unique().Required(),
		edge.To("tags", Tag.Type),
		edge.To("versions", MaterialVersion.Type),
		edge.To("stats", MaterialStats.Type).Unique(),
	}
}

func (Material) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"material_nonzero_identity":      "id <> '00000000-0000-0000-0000-000000000000'::uuid AND author_id <> '00000000-0000-0000-0000-000000000000'::uuid",
			"material_status_closed":         fmt.Sprintf("status_id IN (%d, %d)", materialcontract.StatusPublished, materialcontract.StatusArchived),
			"material_positive_version":      "version >= 1",
			"material_source_checksum_shape": "octet_length(source_checksum) = 32",
			"material_content_complete":      "octet_length(title) > 0 AND octet_length(description) > 0 AND octet_length(content) > 0 AND estimated_read_minutes > 0",
		}),
	}
}
