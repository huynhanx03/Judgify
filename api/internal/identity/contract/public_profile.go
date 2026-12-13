package contract

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type PublicProfileAttributeResponse struct {
	DataType    string
	Label       string
	Description string
	Value       json.RawMessage
}

// PublicProfileResponse is intentionally narrower than the authenticated
// profile. It carries no account/definition/revision identifiers, validation
// policy, value versions, roles, security state or internal provenance.
type PublicProfileResponse struct {
	Username   string
	JoinedAt   string
	Attributes []PublicProfileAttributeResponse
}

type ProfilePrivacyResponse struct {
	Public bool
}

type ProfilePrivacyMutationReceipt struct {
	CommandID   uuid.UUID
	EventID     uuid.UUID
	State       ProfilePrivacyResponse
	CommittedAt time.Time
}
