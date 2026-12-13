package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	entschema "entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	e "github.com/huynhanx03/go-common/pkg/database/ent"

	identityconstant "github.com/huynhanx03/judgify/internal/constant"
	"github.com/huynhanx03/judgify/internal/ent/mixin"
)

// User holds the schema definition for the User entity.
type User struct {
	ent.Schema
}

// Mixin of the User.
func (User) Mixin() []ent.Mixin {
	return []ent.Mixin{
		e.UUIDMixin{},
		e.TimeMixin{},
		mixin.SoftDeleteMixin{},
	}
}

// Fields of the User.
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("username").
			Unique().
			NotEmpty().
			MaxLen(50),
		field.Int("status_id").
			Min(identityconstant.UserStatusInvitedID).
			Max(identityconstant.UserStatusDeletedID).
			Default(identityconstant.UserStatusActiveID),
		field.Int64("security_version").
			Min(1).
			Default(1),
		field.Bool("profile_public").Default(false),
	}
}

// Edges of the User.
func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("status_entry", Status.Type).Ref("users").Field("status_id").Unique().Required(),
		edge.To("credentials", Credential.Type),
		edge.To("auth_challenges", AuthChallenge.Type),
		edge.To("attributes", UserAttributeValue.Type),
		edge.To("federated_identities", FederatedIdentity.Type),
		edge.To("auth_sessions", AuthSession.Type),
		edge.To("recovery_contacts", UserRecoveryContact.Type),
		edge.To("trait_offers", OnboardingTraitOffer.Type),
		edge.To("oauth_flows", OAuthFlow.Type),
		edge.To("authorization_updates", AuthorizationState.Type),
		edge.To("problems", Problem.Type),
		edge.To("submissions", Submission.Type),
		edge.To("user_traits", UserTrait.Type),
		edge.To("user_element_exps", UserElementExp.Type),
		edge.To("user_stats", UserStats.Type),
		edge.To("daily_rankings", RankingEntry.Type),
		edge.To("difficulty_stats", UserDifficultyStats.Type),
		edge.To("tag_stats", UserTagStats.Type),
		edge.To("contests", Contest.Type),
		edge.To("contest_registrations", ContestRegistration.Type),
		edge.To("contest_standings", ContestStanding.Type),
		edge.To("rating_histories", RatingHistory.Type),
		edge.To("contest_rating_results", ContestRatingResult.Type),
		edge.To("contest_user_ratings", ContestUserRating.Type),
		edge.To("contest_problem_results", ContestProblemResult.Type),
		edge.To("materials", Material.Type),
		edge.To("created_material_versions", MaterialVersion.Type),
		edge.To("notifications", Notification.Type),
		edge.To("notification_preferences", NotificationPreference.Type),
		edge.To("created_notification_campaigns", NotificationCampaign.Type),
		edge.To("notification_campaign_versions", NotificationCampaignVersion.Type),
		edge.To("notification_campaign_interactions", NotificationCampaignInteraction.Type),
		edge.To("contest_content_revisions", ContestContentRevision.Type),
		edge.To("contest_clarifications", ContestClarification.Type),
		edge.To("contest_content_commands", ContestContentCommand.Type),
		edge.To("organization_memberships", OrganizationMembership.Type),
		edge.To("organization_invitations", OrganizationInvitation.Type),
		edge.To("sent_organization_invitations", OrganizationInvitation.Type),
	}
}

func (User) Indexes() []ent.Index {
	return []ent.Index{index.Fields("status_id", "id")}
}

// Annotations prevent a future repository from persisting an internally
// contradictory account state.
func (User) Annotations() []entschema.Annotation {
	return []entschema.Annotation{
		entsql.Checks(map[string]string{
			"user_status_closed": "status_id BETWEEN 30 AND 33",
		}),
	}
}
