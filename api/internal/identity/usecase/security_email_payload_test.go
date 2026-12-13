package usecase

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/huynhanx03/judgify/internal/ports"
)

func TestSecurityEmailPayloadCodecRoundTripsBothDeliveryKinds(t *testing.T) {
	now := time.Date(2026, 7, 22, 8, 0, 0, 0, time.UTC)
	codec := newSecurityEmailPayloadCodecForTest(t, "", nil, now, 0)

	t.Run("password reset link", func(t *testing.T) {
		metadata := securityEmailPayloadMetadataForTest(now.Add(15 * time.Minute))
		want := ports.PasswordResetDeliveryMessage{
			Recipient: "security.user@example.com",
			Token:     "jpr1." + "token-value",
			ExpiresAt: metadata.ExpiresAt, ProviderIdempotencyKey: metadata.ProviderIdempotencyKey,
		}
		payload, err := codec.EncodePasswordReset(metadata, want)
		require.NoError(t, err)

		got, err := codec.DecodePasswordReset(metadata, payload, now)
		require.NoError(t, err)
		require.Equal(t, want, got)
	})

	t.Run("password reset code", func(t *testing.T) {
		metadata := securityEmailPayloadMetadataForTest(now.Add(15 * time.Minute))
		want := ports.PasswordResetDeliveryMessage{
			Recipient: "security.user@example.com", ChallengeID: metadata.ChallengeID,
			Code: "00123456", ExpiresAt: metadata.ExpiresAt,
			ProviderIdempotencyKey: metadata.ProviderIdempotencyKey,
		}
		payload, err := codec.EncodePasswordReset(metadata, want)
		require.NoError(t, err)

		got, err := codec.DecodePasswordReset(metadata, payload, now)
		require.NoError(t, err)
		require.Equal(t, want, got)
	})

	t.Run("recovery contact", func(t *testing.T) {
		metadata := SecurityEmailPayloadMetadata{
			DeliveryID: uuid.New(), ChallengeID: uuid.New(),
			Kind:                   ports.SecurityEmailKindRecoveryContactVerification,
			ProviderIdempotencyKey: "security-email/" + uuid.NewString(),
			ExpiresAt:              now.Add(24 * time.Hour),
		}
		want := ports.RecoveryContactVerificationDeliveryMessage{
			Recipient: "verify.user@example.com", Token: "jcv1.token-value",
			ExpiresAt:              metadata.ExpiresAt,
			ProviderIdempotencyKey: metadata.ProviderIdempotencyKey,
		}
		payload, err := codec.EncodeRecoveryContactVerification(metadata, want)
		require.NoError(t, err)

		got, err := codec.DecodeRecoveryContactVerification(metadata, payload, now)
		require.NoError(t, err)
		require.Equal(t, want, got)
	})
}

func TestSecurityEmailPayloadCodecRejectsMismatchedExpiredAndOversizedPayloads(t *testing.T) {
	now := time.Date(2026, 7, 22, 8, 0, 0, 0, time.UTC)
	codec := newSecurityEmailPayloadCodecForTest(t, "", nil, now, 0)
	metadata := securityEmailPayloadMetadataForTest(now.Add(15 * time.Minute))
	message := ports.PasswordResetDeliveryMessage{
		Recipient: "security.user@example.com", Token: "jpr1.token-value",
		ExpiresAt:              metadata.ExpiresAt,
		ProviderIdempotencyKey: metadata.ProviderIdempotencyKey,
	}
	payload, err := codec.EncodePasswordReset(metadata, message)
	require.NoError(t, err)

	changedMetadata := metadata
	changedMetadata.ChallengeID = uuid.New()
	_, err = codec.DecodePasswordReset(changedMetadata, payload, now)
	require.ErrorIs(t, err, ErrSecurityEmailPayloadMismatch)

	_, err = codec.DecodePasswordReset(metadata, payload, metadata.ExpiresAt)
	require.ErrorIs(t, err, ErrSecurityEmailPayloadExpired)

	smallCodec, err := NewSecurityEmailPayloadCodec(SecurityEmailPayloadCodecConfig{MaximumPayloadBytes: 256})
	require.NoError(t, err)
	_, err = smallCodec.EncodePasswordReset(metadata, message)
	require.ErrorIs(t, err, ErrSecurityEmailPayloadInvalid)
	_, err = smallCodec.DecodePasswordReset(metadata, make([]byte, 257), now)
	require.ErrorIs(t, err, ErrSecurityEmailPayloadInvalid)
}

func newSecurityEmailPayloadCodecForTest(
	t *testing.T,
	_ string,
	_ map[string][]byte,
	_ time.Time,
	_ byte,
) *SecurityEmailPayloadCodec {
	t.Helper()
	codec, err := NewSecurityEmailPayloadCodec(SecurityEmailPayloadCodecConfig{
		MaximumPayloadBytes: 4096,
	})
	require.NoError(t, err)
	return codec
}

func securityEmailPayloadMetadataForTest(expiresAt time.Time) SecurityEmailPayloadMetadata {
	return SecurityEmailPayloadMetadata{
		DeliveryID: uuid.New(), ChallengeID: uuid.New(),
		Kind:                   ports.SecurityEmailKindPasswordReset,
		ProviderIdempotencyKey: "security-email/" + uuid.NewString(),
		ExpiresAt:              expiresAt.UTC(),
	}
}

func decodeRecoveryContactIntent(
	t *testing.T,
	codec *SecurityEmailPayloadCodec,
	intent ports.SecurityEmailDeliveryIntent,
	now time.Time,
) ports.RecoveryContactVerificationDeliveryMessage {
	t.Helper()
	message, err := codec.DecodeRecoveryContactVerification(SecurityEmailPayloadMetadata{
		DeliveryID: intent.ID, ChallengeID: intent.ChallengeID, Kind: intent.Kind,
		ProviderIdempotencyKey: intent.ProviderIdempotencyKey,
		ExpiresAt:              intent.PayloadExpiresAt,
	}, intent.Payload, now)
	require.NoError(t, err)
	return message
}
