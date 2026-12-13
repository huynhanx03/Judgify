package http

import (
	"github.com/google/uuid"
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
)

func toForgotPasswordRequest(value *forgotPasswordRequest) *dto.ForgotPasswordRequest {
	if value == nil {
		return nil
	}
	return &dto.ForgotPasswordRequest{
		Username: value.Username, DeliveryMethod: value.DeliveryMethod,
		IPHash: append([]byte(nil), value.IPHash...),
	}
}
func toResetPasswordRequest(value *resetPasswordRequest) *dto.ResetPasswordRequest {
	if value == nil {
		return nil
	}
	challengeID, _ := uuid.Parse(value.ChallengeID)
	return &dto.ResetPasswordRequest{
		Token: value.Token, ChallengeID: challengeID, Code: value.Code, NewPassword: value.NewPassword,
	}
}
func toForgotPasswordResponse(value *dto.ForgotPasswordResponse) *forgotPasswordResponse {
	if value == nil {
		return nil
	}
	result := &forgotPasswordResponse{Status: value.Status}
	if value.ChallengeID != uuid.Nil {
		challengeID := value.ChallengeID
		result.ChallengeID = &challengeID
	}
	return result
}
func toResetPasswordResponse(value *dto.ResetPasswordResponse) *resetPasswordResponse {
	if value == nil {
		return nil
	}
	return &resetPasswordResponse{Success: value.Success}
}
