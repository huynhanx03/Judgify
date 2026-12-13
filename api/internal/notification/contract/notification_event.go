package contract

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type InboxNotificationPayload struct {
	ID            uuid.UUID       `json:"id"`
	Kind          int8            `json:"kind"`
	Type          string          `json:"type"`
	Category      string          `json:"category"`
	TitleKey      *string         `json:"title_key,omitempty"`
	BodyKey       *string         `json:"body_key,omitempty"`
	Params        json.RawMessage `json:"params,omitempty"`
	Title         *string         `json:"title,omitempty"`
	SanitizedHTML *string         `json:"sanitized_html,omitempty"`
	ActionPath    *string         `json:"action_path,omitempty"`
	Version       int64           `json:"version"`
	CreatedAt     time.Time       `json:"created_at"`
	ReadAt        *time.Time      `json:"read_at,omitempty"`
}

type InboxEventPayload struct {
	UserID       uuid.UUID                 `json:"user_id"`
	Notification *InboxNotificationPayload `json:"notification,omitempty"`
	UnreadCount  int64                     `json:"unread_count"`
	InboxVersion int64                     `json:"inbox_version"`
}
