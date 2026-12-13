package http

import dto "github.com/huynhanx03/judgify/internal/identity/contract"

func toRegisterRequest(value *registerRequest) *dto.RegisterRequest {
	if value == nil {
		return nil
	}
	profileValues := make([]dto.ProfileValueInput, len(value.ProfileValues))
	for index, item := range value.ProfileValues {
		profileValues[index] = dto.ProfileValueInput{DefinitionID: item.DefinitionID, Value: append([]byte(nil), item.Value...)}
	}
	return &dto.RegisterRequest{Username: value.Username, Password: value.Password,
		ProfileSchemaEvidence: dto.ProfileSchemaEvidence{ProfileSchemaChecksum: value.ProfileSchemaChecksum, ProfileValues: profileValues}, PreSessionID: value.PreSessionID, IdempotencyKey: value.IdempotencyKey, UserAgent: value.UserAgent, IPHash: append([]byte(nil), value.IPHash...)}
}
