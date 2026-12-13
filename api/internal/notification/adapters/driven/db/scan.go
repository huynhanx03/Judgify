package db

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	entity "github.com/huynhanx03/judgify/internal/notification/domain"
)

type rowScanner interface {
	Scan(...any) error
}

func scanNotification(row rowScanner) (entity.Notification, error) {
	var value entity.Notification
	var titleKey, bodyKey, title, sanitizedHTML, actionPath sql.NullString
	var params []byte
	var sourceEventID uuid.NullUUID
	var readAt sql.NullTime
	if err := row.Scan(
		&value.ID, &value.UserID, &value.Kind, &value.Type, &value.Category,
		&titleKey, &bodyKey, &params, &title, &sanitizedHTML, &actionPath,
		&sourceEventID, &value.Version, &value.CreatedAt, &readAt,
	); err != nil {
		return entity.Notification{}, err
	}
	value.TitleKey = nullableString(titleKey)
	value.BodyKey = nullableString(bodyKey)
	value.Params = append(json.RawMessage(nil), params...)
	value.Title = nullableString(title)
	value.SanitizedHTML = nullableString(sanitizedHTML)
	value.ActionPath = nullableString(actionPath)
	if sourceEventID.Valid {
		value.SourceEventID = sourceEventID.UUID
	}
	value.ReadAt = nullableTime(readAt)
	return value, nil
}

func scanInboxState(row rowScanner, userID uuid.UUID) (entity.InboxState, error) {
	var value entity.InboxState
	var readThrough sql.NullTime
	value.UserID = userID
	if err := row.Scan(&value.Version, &value.UnreadCount, &readThrough, &value.UpdatedAt); err != nil {
		return entity.InboxState{}, err
	}
	value.CampaignReadThroughAt = nullableTime(readThrough)
	return value, nil
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	copy := value.String
	return &copy
}

func nullableTime(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	copy := value.Time.UTC()
	return &copy
}
