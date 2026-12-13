package domain

import (
	"bytes"
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	contract "github.com/huynhanx03/judgify/internal/notification/contract"
)

// Notification is one row in the account inbox or one campaign projected into
// that inbox. Campaign content is joined from its immutable version.
type Notification struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	Kind          int8
	Type          string
	Category      string
	TitleKey      *string
	BodyKey       *string
	Params        json.RawMessage
	Title         *string
	SanitizedHTML *string
	ActionPath    *string
	SourceEventID uuid.UUID
	Version       int64
	CreatedAt     time.Time
	ReadAt        *time.Time
}

type Preference struct {
	UserID    uuid.UUID
	Category  string
	InApp     bool
	Version   int64
	UpdatedAt time.Time
}

// InboxState is the row-locked account state. UnreadCount is persisted and
// counts personal notifications only; CampaignUnreadCount is a live
// projection used for the combined badge.
type InboxState struct {
	UserID                uuid.UUID
	Version               int64
	UnreadCount           int64
	CampaignUnreadCount   int64
	CampaignReadThroughAt *time.Time
	UpdatedAt             time.Time
}

func (preference Preference) Validate() error {
	if preference.UserID == uuid.Nil || !contract.ValidCategory(preference.Category) ||
		preference.Version < 0 || preference.UpdatedAt.IsZero() ||
		(contract.RequiredCategory(preference.Category) && !preference.InApp) {
		return contract.ErrInvalidNotification
	}
	return nil
}

func (state InboxState) Validate() error {
	if state.UserID == uuid.Nil || state.Version < 0 || state.UnreadCount < 0 ||
		state.CampaignUnreadCount < 0 || state.UpdatedAt.IsZero() {
		return contract.ErrInvalidNotification
	}
	return nil
}

func (notification Notification) Validate() error {
	if notification.ID == uuid.Nil || notification.UserID == uuid.Nil ||
		notification.Version <= 0 || notification.CreatedAt.IsZero() ||
		!contract.ValidCategory(notification.Category) ||
		contract.ValidateActionPath(deref(notification.ActionPath)) != nil {
		return contract.ErrInvalidNotification
	}
	switch notification.Kind {
	case contract.InboxItemNotification:
		if notification.SourceEventID == uuid.Nil || !contract.ValidType(notification.Type) ||
			notification.TitleKey == nil || notification.BodyKey == nil ||
			!contract.ValidMessageKey(*notification.TitleKey) ||
			!contract.ValidMessageKey(*notification.BodyKey) ||
			notification.Title != nil || notification.SanitizedHTML != nil ||
			validateParams(notification.Params) != nil {
			return contract.ErrInvalidNotification
		}
	case contract.InboxItemCampaign:
		if notification.Type != contract.CampaignInboxType ||
			notification.Title == nil || !contract.ValidCampaignTitle(*notification.Title) ||
			notification.SanitizedHTML == nil || *notification.SanitizedHTML == "" ||
			!utf8.ValidString(*notification.SanitizedHTML) || notification.SourceEventID != uuid.Nil {
			return contract.ErrInvalidNotification
		}
	default:
		return contract.ErrInvalidNotification
	}
	return nil
}

func validateParams(value json.RawMessage) error {
	if len(value) == 0 {
		return nil
	}
	if len(value) > contract.MaximumParamsBytes || !utf8.Valid(value) {
		return contract.ErrInvalidNotification
	}
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil || object == nil {
		return contract.ErrInvalidNotification
	}
	var trailing any
	if decoder.Decode(&trailing) == nil {
		return contract.ErrInvalidNotification
	}
	return nil
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
