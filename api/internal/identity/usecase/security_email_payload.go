package usecase

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/encoding/json"

	"github.com/huynhanx03/judgify/internal/ports"
)

const (
	maximumSecurityEmailKeyCount     = 8
	defaultSecurityEmailPayloadLimit = 64 << 10
)

var (
	ErrSecurityEmailPayloadInvalid  = errors.New("identity: invalid security email payload")
	ErrSecurityEmailPayloadExpired  = errors.New("identity: security email payload expired")
	ErrSecurityEmailPayloadMismatch = errors.New("identity: security email payload metadata mismatch")
)

// SecurityEmailPayloadMetadata binds an outbox payload to its event and
// challenge. Payloads are plain JSON in the transactional outbox; terminal
// transitions erase them from the row.
type SecurityEmailPayloadMetadata struct {
	DeliveryID             uuid.UUID
	ChallengeID            uuid.UUID
	Kind                   ports.SecurityEmailKind
	ProviderIdempotencyKey string
	ExpiresAt              time.Time
}

type SecurityEmailPayloadCodecConfig struct {
	MaximumPayloadBytes int
}

type SecurityEmailPayloadCodec struct {
	maximumBytes int
}

type securityEmailPayload struct {
	DeliveryID             uuid.UUID                                         `json:"delivery_id"`
	ChallengeID            uuid.UUID                                         `json:"challenge_id"`
	Kind                   ports.SecurityEmailKind                           `json:"kind"`
	ProviderIdempotencyKey string                                            `json:"provider_idempotency_key"`
	ExpiresAt              time.Time                                         `json:"expires_at"`
	PasswordReset          *ports.PasswordResetDeliveryMessage               `json:"password_reset,omitempty"`
	RecoveryVerification   *ports.RecoveryContactVerificationDeliveryMessage `json:"recovery_contact_verification,omitempty"`
}

func NewSecurityEmailPayloadCodec(config SecurityEmailPayloadCodecConfig) (*SecurityEmailPayloadCodec, error) {
	if config.MaximumPayloadBytes == 0 {
		config.MaximumPayloadBytes = defaultSecurityEmailPayloadLimit
	}
	if config.MaximumPayloadBytes < 256 || config.MaximumPayloadBytes > 1<<20 {
		return nil, ErrSecurityEmailPayloadInvalid
	}
	return &SecurityEmailPayloadCodec{maximumBytes: config.MaximumPayloadBytes}, nil
}

func (codec *SecurityEmailPayloadCodec) EncodePasswordReset(
	metadata SecurityEmailPayloadMetadata,
	message ports.PasswordResetDeliveryMessage,
) ([]byte, error) {
	if codec == nil || !validSecurityEmailMetadata(metadata) || !validPasswordResetPayload(metadata, message) {
		return nil, ErrSecurityEmailPayloadInvalid
	}
	payload := securityEmailPayload{
		DeliveryID: metadata.DeliveryID, ChallengeID: metadata.ChallengeID,
		Kind: metadata.Kind, ProviderIdempotencyKey: metadata.ProviderIdempotencyKey,
		ExpiresAt: metadata.ExpiresAt.UTC(), PasswordReset: &message,
	}
	return codec.marshal(payload)
}

func (codec *SecurityEmailPayloadCodec) EncodeRecoveryContactVerification(
	metadata SecurityEmailPayloadMetadata,
	message ports.RecoveryContactVerificationDeliveryMessage,
) ([]byte, error) {
	if codec == nil || !validSecurityEmailMetadata(metadata) ||
		metadata.Kind != ports.SecurityEmailKindRecoveryContactVerification ||
		!validRecoveryContactVerificationPayload(metadata, message) ||
		message.ExpiresAt.IsZero() ||
		!message.ExpiresAt.Equal(metadata.ExpiresAt) ||
		message.ProviderIdempotencyKey != metadata.ProviderIdempotencyKey {
		return nil, ErrSecurityEmailPayloadInvalid
	}
	payload := securityEmailPayload{
		DeliveryID: metadata.DeliveryID, ChallengeID: metadata.ChallengeID,
		Kind: metadata.Kind, ProviderIdempotencyKey: metadata.ProviderIdempotencyKey,
		ExpiresAt: metadata.ExpiresAt.UTC(), RecoveryVerification: &message,
	}
	return codec.marshal(payload)
}

func (codec *SecurityEmailPayloadCodec) DecodePasswordReset(
	metadata SecurityEmailPayloadMetadata,
	data []byte,
	now time.Time,
) (ports.PasswordResetDeliveryMessage, error) {
	if codec == nil || !validSecurityEmailMetadata(metadata) || len(data) == 0 || len(data) > codec.maximumBytes {
		return ports.PasswordResetDeliveryMessage{}, ErrSecurityEmailPayloadInvalid
	}
	if now.IsZero() || !metadata.ExpiresAt.After(now.UTC()) {
		return ports.PasswordResetDeliveryMessage{}, ErrSecurityEmailPayloadExpired
	}
	var payload securityEmailPayload
	if err := json.UnmarshalStrictLimit(data, &payload, codec.maximumBytes); err != nil {
		return ports.PasswordResetDeliveryMessage{}, fmt.Errorf("%w: %v", ErrSecurityEmailPayloadInvalid, err)
	}
	if !payload.matches(metadata) || payload.PasswordReset == nil || payload.RecoveryVerification != nil {
		return ports.PasswordResetDeliveryMessage{}, ErrSecurityEmailPayloadMismatch
	}
	if !validPasswordResetPayload(metadata, *payload.PasswordReset) {
		return ports.PasswordResetDeliveryMessage{}, ErrSecurityEmailPayloadInvalid
	}
	return *payload.PasswordReset, nil
}

func (codec *SecurityEmailPayloadCodec) DecodeRecoveryContactVerification(
	metadata SecurityEmailPayloadMetadata,
	data []byte,
	now time.Time,
) (ports.RecoveryContactVerificationDeliveryMessage, error) {
	if codec == nil || !validSecurityEmailMetadata(metadata) || len(data) == 0 || len(data) > codec.maximumBytes {
		return ports.RecoveryContactVerificationDeliveryMessage{}, ErrSecurityEmailPayloadInvalid
	}
	if now.IsZero() || !metadata.ExpiresAt.After(now.UTC()) {
		return ports.RecoveryContactVerificationDeliveryMessage{}, ErrSecurityEmailPayloadExpired
	}
	var payload securityEmailPayload
	if err := json.UnmarshalStrictLimit(data, &payload, codec.maximumBytes); err != nil {
		return ports.RecoveryContactVerificationDeliveryMessage{}, fmt.Errorf("%w: %v", ErrSecurityEmailPayloadInvalid, err)
	}
	if !payload.matches(metadata) || payload.RecoveryVerification == nil || payload.PasswordReset != nil {
		return ports.RecoveryContactVerificationDeliveryMessage{}, ErrSecurityEmailPayloadMismatch
	}
	message := *payload.RecoveryVerification
	if !validRecoveryContactVerificationPayload(metadata, message) ||
		!message.ExpiresAt.Equal(metadata.ExpiresAt) ||
		message.ProviderIdempotencyKey != metadata.ProviderIdempotencyKey {
		return ports.RecoveryContactVerificationDeliveryMessage{}, ErrSecurityEmailPayloadInvalid
	}
	return message, nil
}

func validRecoveryContactVerificationPayload(
	metadata SecurityEmailPayloadMetadata,
	message ports.RecoveryContactVerificationDeliveryMessage,
) bool {
	if message.Recipient == "" {
		return false
	}
	if message.Code != "" {
		if message.Token != "" || message.ChallengeID == uuid.Nil ||
			message.ChallengeID != metadata.ChallengeID || len(message.Code) != 8 {
			return false
		}
		for index := range message.Code {
			if message.Code[index] < '0' || message.Code[index] > '9' {
				return false
			}
		}
		return true
	}
	return message.Token != "" && message.ChallengeID == uuid.Nil
}

func (codec *SecurityEmailPayloadCodec) marshal(payload securityEmailPayload) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode security email payload: %w", err)
	}
	if len(data) > codec.maximumBytes {
		return nil, ErrSecurityEmailPayloadInvalid
	}
	return data, nil
}

func (payload securityEmailPayload) matches(metadata SecurityEmailPayloadMetadata) bool {
	return payload.DeliveryID == metadata.DeliveryID && payload.ChallengeID == metadata.ChallengeID &&
		payload.Kind == metadata.Kind && payload.ProviderIdempotencyKey == metadata.ProviderIdempotencyKey &&
		payload.ExpiresAt.Equal(metadata.ExpiresAt)
}

func validSecurityEmailMetadata(metadata SecurityEmailPayloadMetadata) bool {
	return metadata.DeliveryID != uuid.Nil && metadata.ChallengeID != uuid.Nil &&
		(metadata.Kind == ports.SecurityEmailKindPasswordReset ||
			metadata.Kind == ports.SecurityEmailKindRecoveryContactVerification) &&
		validProviderIdempotencyKey(metadata.ProviderIdempotencyKey) && !metadata.ExpiresAt.IsZero()
}

func validPasswordResetPayload(
	metadata SecurityEmailPayloadMetadata,
	message ports.PasswordResetDeliveryMessage,
) bool {
	if metadata.Kind != ports.SecurityEmailKindPasswordReset || message.Recipient == "" ||
		!message.ExpiresAt.Equal(metadata.ExpiresAt) ||
		message.ProviderIdempotencyKey != metadata.ProviderIdempotencyKey {
		return false
	}
	if message.Code != "" {
		return message.ChallengeID != uuid.Nil && message.Token == ""
	}
	return message.Token != "" && message.ChallengeID == uuid.Nil
}

func validSecurityEmailKeyID(value string) bool {
	if len(value) == 0 || len(value) > 128 {
		return false
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		if !(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == '-' || character == '_' || character == '.') {
			return false
		}
	}
	return true
}

func validProviderIdempotencyKey(value string) bool {
	if value == "" || len(value) > 128 || value != strings.TrimSpace(value) {
		return false
	}
	for index := 0; index < len(value); index++ {
		if value[index] <= 0x20 || value[index] >= 0x7f {
			return false
		}
	}
	return true
}

func securityEmailProviderIdempotencyKey(id uuid.UUID) string {
	return "security-email/" + id.String()
}
