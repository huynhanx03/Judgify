package db

import (
	"encoding/base64"
	"encoding/binary"
	"time"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ports"
)

const notificationCursorBytes = 25

type notificationCursor struct {
	createdAt time.Time
	kind      int8
	id        uuid.UUID
}

func encodeNotificationCursor(createdAt time.Time, kind int8, id uuid.UUID) (string, error) {
	if createdAt.IsZero() || id == uuid.Nil {
		return "", ports.ErrInvalidCursor
	}
	encoded := make([]byte, notificationCursorBytes)
	binary.BigEndian.PutUint64(encoded[:8], uint64(createdAt.UTC().UnixNano()))
	encoded[8] = byte(kind)
	copy(encoded[9:], id[:])
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeNotificationCursor(value string) (notificationCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) != notificationCursorBytes {
		return notificationCursor{}, ports.ErrInvalidCursor
	}
	var id uuid.UUID
	copy(id[:], decoded[9:])
	createdAt := time.Unix(0, int64(binary.BigEndian.Uint64(decoded[:8]))).UTC()
	kind := int8(decoded[8])
	if createdAt.IsZero() || id == uuid.Nil || kind < 0 || kind > 1 {
		return notificationCursor{}, ports.ErrInvalidCursor
	}
	return notificationCursor{createdAt: createdAt, kind: kind, id: id}, nil
}
