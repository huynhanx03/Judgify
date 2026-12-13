package contract

import "time"

const (
	UserLifecyclePayloadVersionV1 = 1
	ProfilePublicPayloadVersionV1 = 1
	AggregateUser                 = "identity.user"
	AggregateUserProfilePrivacy   = "identity_user_profile_privacy"
	EventUserSuspendedV1          = "identity.user.suspended.v1"
	EventUserReactivatedV1        = "identity.user.reactivated.v1"
	EventUserDeletedV1            = "identity.user.deleted.v1"
	EventProfilePublicChangedV1   = "identity.profile_public_changed.v1"
)

// UserLifecycleStateV1 is the stable event projection for lifecycle changes.
type UserLifecycleStateV1 struct {
	UserID      string     `json:"user_id"`
	Username    string     `json:"username"`
	Status      string     `json:"status"`
	Version     int64      `json:"version"`
	SuspendedAt *time.Time `json:"suspended_at,omitempty"`
}

// UserLifecycleChangedV1 is the durable payload emitted by lifecycle commands.
type UserLifecycleChangedV1 struct {
	Version          int                  `json:"version"`
	Action           string               `json:"action"`
	CommandID        string               `json:"command_id"`
	RequestHash      string               `json:"request_hash"`
	AuditID          string               `json:"audit_id"`
	ActorID          string               `json:"actor_id"`
	ActorSessionID   string               `json:"actor_session_id"`
	ExpectedVersion  int64                `json:"expected_version"`
	ResultingVersion int64                `json:"resulting_version"`
	Before           UserLifecycleStateV1 `json:"before"`
	After            UserLifecycleStateV1 `json:"after"`
}

// UserLifecycleEventType maps a command action to its immutable event name.
func UserLifecycleEventType(action string) (string, bool) {
	switch action {
	case "suspend":
		return EventUserSuspendedV1, true
	case "reactivate":
		return EventUserReactivatedV1, true
	case "delete":
		return EventUserDeletedV1, true
	default:
		return "", false
	}
}

// ProfilePublicChangedV1 is emitted when an account changes profile discovery.
type ProfilePublicChangedV1 struct {
	Version        int                  `json:"version"`
	ActorID        string               `json:"actor_id"`
	ActorSessionID string               `json:"actor_session_id"`
	CommandID      string               `json:"command_id"`
	RequestHash    string               `json:"request_hash"`
	AuditID        string               `json:"audit_id"`
	State          ProfilePublicStateV1 `json:"state"`
}

type ProfilePublicStateV1 struct {
	Public    bool   `json:"public"`
	UpdatedAt string `json:"updated_at"`
}
