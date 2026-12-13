package http

import dto "github.com/huynhanx03/judgify/internal/identity/contract"

func toOAuthFinalizeLoginRequest(value *oauthFinalizeLoginRequest) *dto.OAuthFinalizeLoginRequest {
	if value == nil {
		return nil
	}
	result := &dto.OAuthFinalizeLoginRequest{
		CompletionTicket: value.CompletionTicket,
		PreSessionID:     value.PreSessionID,
		IdempotencyKey:   value.IdempotencyKey,
		UserAgent:        value.UserAgent,
		IPHash:           append([]byte(nil), value.IPHash...),
	}
	if value.Onboarding != nil {
		profileValues := make([]dto.ProfileValueInput, len(value.Onboarding.ProfileValues))
		for index, profileValue := range value.Onboarding.ProfileValues {
			profileValues[index] = dto.ProfileValueInput{DefinitionID: profileValue.DefinitionID, Value: append([]byte(nil), profileValue.Value...)}
		}
		result.Onboarding = &dto.OAuthOnboardingRequest{
			ProfileSchemaEvidence: dto.ProfileSchemaEvidence{ProfileSchemaChecksum: value.Onboarding.ProfileSchemaChecksum, ProfileValues: profileValues},
		}
	}
	return result
}
