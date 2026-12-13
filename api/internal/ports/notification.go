// Package ports defines Judgify's stable internal capability catalog.
package ports

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	contract "github.com/huynhanx03/judgify/internal/notification/contract"
	entity "github.com/huynhanx03/judgify/internal/notification/domain"
)

// Notification capabilities are added here during the Notification migration.

var (
	ErrCampaignNotFound = errors.New("notification campaign not found")
	ErrCampaignConflict = errors.New("notification campaign version conflict")
	ErrCampaignState    = errors.New("notification campaign state does not allow this operation")
)

type CampaignCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type CampaignListQuery struct {
	Status *int8
	Cursor *CampaignCursor
	Limit  int
}

type CampaignInteractionCursor struct {
	OccurredAt time.Time
	UserID     uuid.UUID
	Type       int8
}

type CampaignInteractionListQuery struct {
	CampaignID uuid.UUID
	Type       *int8
	Cursor     *CampaignInteractionCursor
	Limit      int
}

type CampaignPage struct {
	Items []entity.CampaignView
	Next  *CampaignCursor
}

type CampaignInteractionPage struct {
	Items []entity.CampaignInteraction
	Next  *CampaignInteractionCursor
}

type CampaignRepository interface {
	Create(context.Context, entity.Campaign, entity.CampaignVersion) (entity.CampaignView, error)
	Get(context.Context, uuid.UUID) (entity.CampaignView, error)
	Find(context.Context, CampaignListQuery) (CampaignPage, error)
	Update(context.Context, uuid.UUID, int64, entity.CampaignVersion, time.Time) (entity.CampaignView, error)
	Schedule(context.Context, uuid.UUID, int64, *time.Time, time.Time) (entity.CampaignView, bool, error)
	Cancel(context.Context, uuid.UUID, int64, time.Time) (entity.CampaignView, bool, error)
	Publish(context.Context, uuid.UUID, int64, time.Time) (entity.CampaignView, bool, error)
	RecordInteraction(context.Context, entity.CampaignInteraction) (bool, error)
	FindInteractions(context.Context, CampaignInteractionListQuery) (CampaignInteractionPage, error)
	RefreshStats(context.Context, uuid.UUID, time.Time) (entity.CampaignStats, error)
}

type CampaignService interface {
	Create(context.Context, uuid.UUID, *contract.CreateCampaignRequest) (*contract.CampaignResponse, error)
	Update(context.Context, uuid.UUID, *contract.UpdateCampaignRequest) (*contract.CampaignResponse, error)
	Get(context.Context, uuid.UUID) (*contract.CampaignResponse, error)
	Find(context.Context, *contract.CampaignListRequest) (*contract.CampaignListResponse, error)
	Schedule(context.Context, uuid.UUID, *contract.ScheduleCampaignRequest) (*contract.CampaignScheduleResponse, error)
	Cancel(context.Context, uuid.UUID, *contract.CancelCampaignRequest) (*contract.CampaignCancelResponse, error)
	RecordInteraction(context.Context, uuid.UUID, *contract.RecordCampaignInteractionRequest) (bool, error)
	FindInteractions(context.Context, *contract.CampaignInteractionListRequest) (*contract.CampaignInteractionListResponse, error)
}

var (
	ErrInvalidRequest            = errors.New("notification: invalid request")
	ErrInvalidCursor             = errors.New("notification: invalid cursor")
	ErrNotFound                  = errors.New("notification: not found")
	ErrPreferenceVersionConflict = errors.New("notification: preference version conflict")
)

type CreateCommand struct {
	UserID        uuid.UUID
	SourceEventID uuid.UUID
	Type          string
	Category      string
	TitleKey      *string
	BodyKey       *string
	Params        json.RawMessage
	ActionPath    *string
	OccurredAt    time.Time
}

type ListQuery struct {
	UserID uuid.UUID
	Cursor string
	Limit  int
	Now    time.Time
}

type MutationResult struct {
	Notification *entity.Notification
	Inbox        entity.InboxState
	Changed      bool
}

type Repository interface {
	Create(context.Context, CreateCommand) (*entity.Notification, entity.InboxState, bool, error)
	Find(context.Context, ListQuery) ([]entity.Notification, *string, entity.InboxState, error)
	Unread(context.Context, uuid.UUID, time.Time) (entity.InboxState, error)
	MarkRead(context.Context, uuid.UUID, uuid.UUID, time.Time) (MutationResult, error)
	MarkAllRead(context.Context, uuid.UUID, time.Time) (MutationResult, error)
	Preferences(context.Context, uuid.UUID) ([]entity.Preference, error)
	UpdatePreference(context.Context, uuid.UUID, string, bool, int64, time.Time) (entity.Preference, error)
}

type Service interface {
	CreateFromEvent(context.Context, CreateCommand) (*contract.NotificationResponse, bool, error)
	Find(context.Context, uuid.UUID, *contract.ListRequest) (*contract.ListResponse, error)
	Unread(context.Context, uuid.UUID) (*contract.UnreadCountResponse, error)
	MarkRead(context.Context, uuid.UUID, uuid.UUID) (*contract.MutationResponse, error)
	MarkAllRead(context.Context, uuid.UUID) (*contract.MutationResponse, error)
	Preferences(context.Context, uuid.UUID) ([]contract.PreferenceResponse, error)
	UpdatePreference(context.Context, uuid.UUID, *contract.UpdatePreferenceRequest) (*contract.PreferenceResponse, error)
}
