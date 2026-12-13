package schema

import (
	"github.com/google/uuid"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	commonent "github.com/huynhanx03/go-common/pkg/database/ent"
)

// RankingEntry is one slot in the most recently published daily top ten.
type RankingEntry struct{ ent.Schema }

func (RankingEntry) Mixin() []ent.Mixin {
	return []ent.Mixin{commonent.UUIDMixin{}, commonent.TimeMixin{}}
}

func (RankingEntry) Fields() []ent.Field {
	return []ent.Field{
		field.Int16("board").Min(1).Max(7).Immutable(),
		field.Int16("position").Min(1).Max(10).Immutable(),
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.Int64("score").NonNegative(),
	}
}

func (RankingEntry) Annotations() []entschema.Annotation {
	return []entschema.Annotation{entsql.Checks(map[string]string{
		"ranking_entry_board_range":       "board BETWEEN 1 AND 7",
		"ranking_entry_position_range":    "position BETWEEN 1 AND 10",
		"ranking_entry_score_nonnegative": "score >= 0",
	})}
}

func (RankingEntry) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).Ref("daily_rankings").Field("user_id").Unique().Required().Immutable(),
	}
}

func (RankingEntry) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("board", "position").Unique().StorageKey("ranking_entries_board_position_key"),
		index.Fields("board", "user_id").Unique().StorageKey("ranking_entries_board_user_key"),
	}
}
