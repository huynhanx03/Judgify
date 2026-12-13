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

	e "github.com/huynhanx03/go-common/pkg/database/ent"

	"github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ent/mixin"
)

// Contest holds the schema definition for the Contest entity.
type Contest struct {
	ent.Schema
}

func (Contest) Mixin() []ent.Mixin {
	return []ent.Mixin{
		e.UUIDMixin{},
		e.TimeMixin{},
		e.VersionMixin{},
		mixin.SoftDeleteMixin{},

		mixin.TenantOwnedMixin{}}
}

func (Contest) Fields() []ent.Field {
	return []ent.Field{
		field.String("title").NotEmpty().MaxLen(300),
		field.Text("description").Optional(),
		field.Time("start_time"),
		field.Time("end_time"),
		field.Int("status_id").Min(constant.ContestStatusDraftID).
			Max(constant.ContestStatusCancelledID).
			Default(constant.ContestStatusDraftID),
		field.UUID("author_id", uuid.UUID{}),
		field.Enum("registration_mode").Values("registered", "open").Default("registered"),
		field.Time("registration_opens_at").Optional().Nillable(),
		field.Time("registration_closes_at").Optional().Nillable(),
		field.Int("max_participants").Positive().Optional().Nillable().Comment("NULL = unlimited"),
		field.Int64("next_submission_sequence").Min(1).Default(1),
		field.Enum("scoring_policy").Values("icpc").Default("icpc"),
		field.Int64("scoring_policy_version").Min(1).Default(1),
		field.Int64("standings_projection_version").Min(1).Default(1),
		field.Bool("rated").Default(true),
		field.String("rating_algorithm_version").
			NotEmpty().
			MaxLen(64).
			Default("expected-score-v2"),
		field.Time("published_at").Optional().Nillable(),
		field.Time("started_at").Optional().Nillable(),
		field.Time("ended_at").Optional().Nillable(),
		field.Time("cancelled_at").Optional().Nillable(),
		field.Time("rating_completed_at").Optional().Nillable(),
	}
}

func (Contest) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status_id"),
		index.Fields("start_time"),
		index.Fields("status_id", "start_time", "id"),
		index.Fields("status_id", "rating_completed_at", "end_time", "id"),
		index.Fields("status_id", "rated", "rating_completed_at", "end_time", "id"),
	}
}

func (Contest) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("status_entry", Status.Type).Ref("contests").Field("status_id").Unique().Required(),
		edge.From("author", User.Type).Ref("contests").Field("author_id").Unique().Required(),
		edge.To("contest_problems", ContestProblem.Type),
		edge.To("registrations", ContestRegistration.Type),
		edge.To("standings", ContestStanding.Type),
		edge.To("submissions", Submission.Type),
		edge.To("rating_histories", RatingHistory.Type),
		edge.To("rating_sequence_slots", RatingSequenceSlot.Type),
		edge.To("rating_runs", ContestRatingRun.Type),
		edge.To("announcements", ContestAnnouncement.Type),
		edge.To("clarifications", ContestClarification.Type),
		edge.To("content_revisions", ContestContentRevision.Type),
		edge.To("content_commands", ContestContentCommand.Type),
		edge.To("problem_results", ContestProblemResult.Type),
	}
}

func (Contest) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"contest_valid_window":                 "start_time < end_time",
			"contest_positive_version":             "version >= 1",
			"contest_positive_submission_sequence": "next_submission_sequence >= 1",
			"contest_positive_scoring_version":     "scoring_policy_version >= 1",
			"contest_positive_standings_version":   "standings_projection_version >= 1",
			"contest_rating_algorithm":             "rating_algorithm_version IN ('expected-rank-v1', 'expected-score-v2')",
			"contest_status_closed": fmt.Sprintf(
				"status_id IN (%d, %d, %d, %d, %d)",
				constant.ContestStatusDraftID,
				constant.ContestStatusUpcomingID,
				constant.ContestStatusRunningID,
				constant.ContestStatusEndedID,
				constant.ContestStatusCancelledID,
			),
			"contest_rating_completion": fmt.Sprintf(
				"rating_completed_at IS NULL OR (rated AND status_id = %d AND ended_at IS NOT NULL AND rating_completed_at >= ended_at)",
				constant.ContestStatusEndedID,
			),
			"contest_positive_capacity": "max_participants IS NULL OR max_participants > 0",
			"contest_registration_policy": fmt.Sprintf(`status_id IN (%d, %d) OR ((
				registration_mode = 'registered'
				AND registration_opens_at IS NOT NULL
				AND registration_closes_at IS NOT NULL
				AND registration_opens_at <= registration_closes_at
				AND registration_closes_at <= start_time
			) OR (
				registration_mode = 'open'
				AND registration_opens_at IS NULL
				AND registration_closes_at IS NULL
			))`, constant.ContestStatusDraftID, constant.ContestStatusCancelledID),
			"contest_lifecycle_timestamps": fmt.Sprintf(`(
				status_id = %d AND published_at IS NULL AND started_at IS NULL AND ended_at IS NULL AND cancelled_at IS NULL
			) OR (
				status_id = %d AND published_at IS NOT NULL AND started_at IS NULL AND ended_at IS NULL AND cancelled_at IS NULL
			) OR (
				status_id = %d AND published_at IS NOT NULL AND started_at IS NOT NULL AND ended_at IS NULL AND cancelled_at IS NULL
			) OR (
				status_id = %d AND published_at IS NOT NULL AND started_at IS NOT NULL AND ended_at IS NOT NULL AND cancelled_at IS NULL
			) OR (
				status_id = %d AND cancelled_at IS NOT NULL AND ended_at IS NULL
			)`,
				constant.ContestStatusDraftID,
				constant.ContestStatusUpcomingID,
				constant.ContestStatusRunningID,
				constant.ContestStatusEndedID,
				constant.ContestStatusCancelledID,
			),
		}),
	}
}
