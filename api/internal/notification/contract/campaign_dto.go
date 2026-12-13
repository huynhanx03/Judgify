package contract

import (
	"time"

	"github.com/google/uuid"
)

type CampaignAudienceRequest struct {
	Kind          int8       `json:"kind" validate:"min=0,max=1"`
	ExperimentID  *uuid.UUID `json:"experiment_id,omitempty"`
	Cohort        *int8      `json:"cohort,omitempty" validate:"omitempty,min=0,max=1"`
	CohortPercent *int8      `json:"cohort_percent,omitempty" validate:"omitempty,min=1,max=99"`
}

type CreateCampaignRequest struct {
	Title        string                  `json:"title" validate:"required,max=160"`
	BodyMarkdown string                  `json:"body_markdown" validate:"required,max=65536"`
	Category     string                  `json:"category" validate:"required"`
	ActionPath   *string                 `json:"action_path,omitempty" validate:"omitempty,max=512"`
	Audience     CampaignAudienceRequest `json:"audience" validate:"required"`
}

type UpdateCampaignRequest struct {
	ID              uuid.UUID               `uri:"id,parser=encoding.TextUnmarshaler" json:"-" validate:"required"`
	ExpectedVersion int64                   `json:"expected_version" validate:"required,min=1"`
	Title           string                  `json:"title" validate:"required,max=160"`
	BodyMarkdown    string                  `json:"body_markdown" validate:"required,max=65536"`
	Category        string                  `json:"category" validate:"required"`
	ActionPath      *string                 `json:"action_path,omitempty" validate:"omitempty,max=512"`
	Audience        CampaignAudienceRequest `json:"audience" validate:"required"`
}

type CampaignIDRequest struct {
	ID uuid.UUID `uri:"id,parser=encoding.TextUnmarshaler" validate:"required"`
}

type CampaignListRequest struct {
	Status *int8  `form:"status" json:"-" validate:"omitempty,min=0,max=3"`
	Cursor string `form:"cursor" json:"-" validate:"omitempty,max=128"`
	Limit  int    `form:"limit" json:"-" validate:"omitempty,min=1,max=100"`
}

type ScheduleCampaignRequest struct {
	ID              uuid.UUID  `uri:"id,parser=encoding.TextUnmarshaler" json:"-" validate:"required"`
	ExpectedVersion int64      `json:"expected_version" validate:"required,min=1"`
	ScheduledFor    *time.Time `json:"scheduled_for,omitempty"`
}

type CancelCampaignRequest struct {
	ID              uuid.UUID `uri:"id,parser=encoding.TextUnmarshaler" json:"-" validate:"required"`
	ExpectedVersion int64     `json:"expected_version" validate:"required,min=1"`
}

type CampaignVersionResponse struct {
	ID            uuid.UUID  `json:"id"`
	Number        int64      `json:"number"`
	Title         string     `json:"title"`
	BodyMarkdown  string     `json:"body_markdown"`
	SanitizedHTML string     `json:"sanitized_html"`
	Category      string     `json:"category"`
	ActionPath    *string    `json:"action_path,omitempty"`
	AudienceKind  int8       `json:"audience_kind"`
	ExperimentID  *uuid.UUID `json:"experiment_id,omitempty"`
	Cohort        *int8      `json:"cohort,omitempty"`
	CohortPercent *int8      `json:"cohort_percent,omitempty"`
	AuthorID      uuid.UUID  `json:"author_id"`
	CreatedAt     time.Time  `json:"created_at"`
}

type CampaignStatsResponse struct {
	Viewers  int64 `json:"viewers"`
	Clickers int64 `json:"clickers"`
}

type CampaignResponse struct {
	ID             uuid.UUID               `json:"id"`
	CurrentVersion CampaignVersionResponse `json:"current_version"`
	Status         int8                    `json:"status"`
	Version        int64                   `json:"version"`
	ScheduledFor   *time.Time              `json:"scheduled_for,omitempty"`
	PublishedAt    *time.Time              `json:"published_at,omitempty"`
	Stats          CampaignStatsResponse   `json:"stats"`
	CreatedBy      uuid.UUID               `json:"created_by"`
	CreatedAt      time.Time               `json:"created_at"`
	UpdatedAt      time.Time               `json:"updated_at"`
}

type CampaignListResponse struct {
	Items      []CampaignResponse `json:"items"`
	NextCursor *string            `json:"next_cursor,omitempty"`
}

type CampaignScheduleResponse struct {
	Campaign CampaignResponse `json:"campaign"`
	Replayed bool             `json:"replayed"`
}

type CampaignCancelResponse struct {
	Campaign CampaignResponse `json:"campaign"`
	Replayed bool             `json:"replayed"`
}

type RecordCampaignInteractionRequest struct {
	CampaignID uuid.UUID `uri:"id,parser=encoding.TextUnmarshaler" json:"-" validate:"required"`
	Type       int8      `json:"type" validate:"required,min=0,max=1"`
}

type CampaignInteractionListRequest struct {
	ID     uuid.UUID `uri:"id,parser=encoding.TextUnmarshaler" json:"-" validate:"required"`
	Type   *int8     `form:"type" json:"-" validate:"omitempty,min=0,max=1"`
	Cursor string    `form:"cursor" json:"-" validate:"omitempty,max=128"`
	Limit  int       `form:"limit" json:"-" validate:"omitempty,min=1,max=100"`
}

type CampaignInteractionResponse struct {
	UserID     uuid.UUID `json:"user_id"`
	Type       int8      `json:"type"`
	OccurredAt time.Time `json:"occurred_at"`
}

type CampaignInteractionListResponse struct {
	Items      []CampaignInteractionResponse `json:"items"`
	NextCursor *string                       `json:"next_cursor,omitempty"`
}
