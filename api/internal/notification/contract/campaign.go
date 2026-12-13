package contract

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	CampaignStateDraft int8 = iota
	CampaignStateScheduled
	CampaignStatePublished
	CampaignStateCancelled
)

const (
	CampaignAudienceAll int8 = iota
	CampaignAudienceExperiment
)

const (
	CampaignCohortA int8 = iota
	CampaignCohortB
)

const (
	CampaignInteractionView int8 = iota
	CampaignInteractionClick
)

const (
	EventCampaignChanged             = "notification.campaign.changed.v1"
	EventCampaignInteractionRecorded = "notification.campaign.interaction_recorded.v1"
	CampaignAggregateType            = "notification_campaign"
	CampaignInteractionAggregateType = "notification_campaign_interaction"

	MaximumCampaignTitleBytes         = 160
	MaximumCampaignBodyBytes          = 64 << 10
	MaximumCampaignPageSize           = 100
	DefaultCampaignPageSize           = 25
	MaximumCampaignScheduleAheadHours = 24 * 365
)

var (
	ErrInvalidCampaign = errors.New("invalid notification campaign")
	cohortIDPattern    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,127}$`)
)

func ValidCampaignTitle(value string) bool {
	return validCampaignText(value, MaximumCampaignTitleBytes)
}

func ValidCampaignBody(value string) bool {
	return validCampaignText(value, MaximumCampaignBodyBytes)
}

func ValidExperimentID(value string) bool {
	return cohortIDPattern.MatchString(value)
}

func ValidCampaignState(value int8) bool {
	return value >= CampaignStateDraft && value <= CampaignStateCancelled
}

func ValidCampaignAudience(value int8) bool {
	return value == CampaignAudienceAll || value == CampaignAudienceExperiment
}

func ValidCampaignInteraction(value int8) bool {
	return value == CampaignInteractionView || value == CampaignInteractionClick
}

func validCampaignText(value string, maximum int) bool {
	return value != "" && len(value) <= maximum && utf8.ValidString(value) &&
		strings.TrimSpace(value) == value
}
