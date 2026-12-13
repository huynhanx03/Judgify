package domain

import (
	"time"

	"github.com/google/uuid"
)

// Campaign and its immutable version form a broadcast message. Audience
// selection stays in the version so a scheduled send is deterministic.
type Campaign struct {
	ID               uuid.UUID
	CurrentVersionID *uuid.UUID
	Status           int8
	Version          int64
	ScheduledFor     *time.Time
	PublishedAt      *time.Time
	CreatedBy        uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type CampaignVersion struct {
	ID                       uuid.UUID
	CampaignID               uuid.UUID
	Number                   int64
	Title                    string
	BodyMarkdown             string
	SanitizedHTML            string
	Category                 string
	ActionPath               *string
	AudienceKind             int8
	ExperimentID             *uuid.UUID
	Cohort                   *int8
	CohortPercent            *int8
	RenderSourceID           uuid.UUID
	RenderSourceKind         string
	NormalizedSourceChecksum []byte
	RenderArtifactID         uuid.UUID
	AuthorID                 uuid.UUID
	CreatedAt                time.Time
}

type CampaignView struct {
	Campaign Campaign
	Version  CampaignVersion
	Stats    CampaignStats
}

type CampaignStats struct {
	CampaignID   uuid.UUID
	ViewerCount  int64
	ClickerCount int64
	UpdatedAt    time.Time
}

type CampaignInteraction struct {
	CampaignID uuid.UUID
	UserID     uuid.UUID
	Type       int8
	OccurredAt time.Time
}

type CampaignInteractionCursor struct {
	OccurredAt time.Time
	UserID     uuid.UUID
	Type       int8
}

type CampaignInteractionPage struct {
	Items []CampaignInteraction
	Next  *CampaignInteractionCursor
}
