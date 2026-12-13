package usecase

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	entity "github.com/huynhanx03/judgify/internal/identity/domain"
)

func TestOAuthFinalizeFingerprintCanonicalizesProfileEvidence(t *testing.T) {
	ticket := oauthLoginTicket()
	first := oauthOnboardingEvidence()
	second := first
	second.ProfileValues = []dto.ProfileValueInput{
		first.ProfileValues[1], first.ProfileValues[0],
	}

	firstFingerprint, err := oauthFinalizeFingerprint(
		ticket,
		oauthFinalizeRequest(ticket.Binding.PreSessionID, &first),
	)
	require.NoError(t, err)
	secondFingerprint, err := oauthFinalizeFingerprint(
		ticket,
		oauthFinalizeRequest(ticket.Binding.PreSessionID, &second),
	)
	require.NoError(t, err)
	require.Equal(t, firstFingerprint, secondFingerprint)

	second.ProfileValues[0].Value = []byte(`"different"`)
	changedFingerprint, err := oauthFinalizeFingerprint(
		ticket,
		oauthFinalizeRequest(ticket.Binding.PreSessionID, &second),
	)
	require.NoError(t, err)
	require.False(t, bytes.Equal(firstFingerprint, changedFingerprint))
}

func TestOAuthFinalizeFingerprintDistinguishesLoginFromProfileOnboarding(t *testing.T) {
	ticket := oauthLoginTicket()
	loginFingerprint, err := oauthFinalizeFingerprint(
		ticket,
		oauthFinalizeRequest(ticket.Binding.PreSessionID, nil),
	)
	require.NoError(t, err)
	onboarding := oauthOnboardingEvidence()
	onboardingFingerprint, err := oauthFinalizeFingerprint(
		ticket,
		oauthFinalizeRequest(ticket.Binding.PreSessionID, &onboarding),
	)
	require.NoError(t, err)
	require.False(t, bytes.Equal(loginFingerprint, onboardingFingerprint))
}

func TestOAuthFinalizeFingerprintRejectsChangedSessionAndDuplicateProfileValues(t *testing.T) {
	ticket := oauthLoginTicket()
	_, err := oauthFinalizeFingerprint(ticket, oauthFinalizeRequest(uuid.New(), nil))
	require.Error(t, err)

	onboarding := oauthOnboardingEvidence()
	onboarding.ProfileValues[1].DefinitionID = onboarding.ProfileValues[0].DefinitionID
	_, err = oauthFinalizeFingerprint(
		ticket,
		oauthFinalizeRequest(ticket.Binding.PreSessionID, &onboarding),
	)
	require.Error(t, err)
}

func oauthLoginTicket() *entity.OAuthCompletionTicket {
	return &entity.OAuthCompletionTicket{
		ID: uuid.New(), FlowID: uuid.New(), Provider: "google",
		Purpose: entity.OAuthPurposeLogin,
		Binding: entity.OAuthBinding{PreSessionID: uuid.New()},
	}
}

func oauthFinalizeRequest(
	preSessionID uuid.UUID,
	onboarding *dto.OAuthOnboardingRequest,
) *dto.OAuthFinalizeLoginRequest {
	return &dto.OAuthFinalizeLoginRequest{
		Onboarding: onboarding, PreSessionID: preSessionID,
		UserAgent: "oauth-onboarding-test", IPHash: bytes.Repeat([]byte{0x42}, 32),
	}
}

func oauthOnboardingEvidence() dto.OAuthOnboardingRequest {
	return dto.OAuthOnboardingRequest{ProfileSchemaEvidence: dto.ProfileSchemaEvidence{
		ProfileSchemaChecksum: "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		ProfileValues: []dto.ProfileValueInput{
			{DefinitionID: uuid.New(), Value: []byte(`"Alice"`)},
			{DefinitionID: uuid.New(), Value: []byte(`"Learner"`)},
		},
	}}
}
