package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const MaximumPublicProfileAttributes = 256

type ProfilePrivacyState struct {
	UserID uuid.UUID
	Public bool
}

type ProfilePrivacyChange struct {
	Before ProfilePrivacyState
	After  ProfilePrivacyState
}

// PublicProfile is an internal read model. UserID is retained only for
// consistency checks and is deliberately absent from the transport DTO.
type PublicProfile struct {
	UserID     uuid.UUID
	Username   string
	JoinedAt   time.Time
	Attributes []PublicProfileAttribute
}

// PublicProfileAttribute contains only stable display fields. Definition and
// revision identities, validation policy and value versions never cross the
// anonymous boundary.
type PublicProfileAttribute struct {
	DefinitionID uuid.UUID
	DataType     AttributeValueType
	Label        string
	Description  string
	Value        json.RawMessage
}
