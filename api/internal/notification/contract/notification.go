package contract

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	InboxItemNotification int8 = iota
	InboxItemCampaign
)

const CampaignInboxType = "notification.campaign.published.v1"

type NotificationResponse struct {
	ID            uuid.UUID
	Kind          int8
	Type          string
	Category      string
	TitleKey      *string
	BodyKey       *string
	Params        json.RawMessage
	Title         *string
	SanitizedHTML *string
	ActionPath    *string
	Version       int64
	CreatedAt     time.Time
	ReadAt        *time.Time
}

type ListRequest struct {
	Cursor string
	Limit  int
}

type ListResponse struct {
	Items        []NotificationResponse
	NextCursor   *string
	UnreadCount  int64
	InboxVersion int64
}

type UnreadCountResponse struct {
	Count   int64
	Version int64
}

type MutationResponse struct {
	Notification *NotificationResponse
	UnreadCount  int64
	InboxVersion int64
	Changed      bool
}

type PreferenceResponse struct {
	Category string
	InApp    bool
	Required bool
	Version  int64
}

type UpdatePreferenceRequest struct {
	Category        string
	InApp           bool
	ExpectedVersion int64
}
