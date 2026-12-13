package db

import "github.com/google/uuid"

func authChallengeUUID(value *uuid.UUID) uuid.UUID {
	if value == nil {
		return uuid.Nil
	}
	return *value
}

func authChallengeInt64(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func authChallengeBytes(value *[]byte) []byte {
	if value == nil {
		return nil
	}
	return append([]byte(nil), (*value)...)
}

func authChallengeEnum[T ~string](value *T) string {
	if value == nil {
		return ""
	}
	return string(*value)
}
