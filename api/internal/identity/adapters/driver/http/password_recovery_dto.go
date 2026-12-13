package http

import "github.com/google/uuid"

type forgotPasswordRequest struct {
	Username       string `json:"username" validate:"required,max=50"`
	DeliveryMethod string `json:"delivery_method" validate:"omitempty,oneof=link email_code"`
	IPHash         []byte
}
type resetPasswordRequest struct {
	Token       string `json:"token" validate:"omitempty,max=4096"`
	ChallengeID string `json:"challenge_id" validate:"omitempty,uuid"`
	Code        string `json:"code" validate:"omitempty,len=8,numeric"`
	NewPassword string `json:"new_password" validate:"required,min=8,max=256"`
}
type forgotPasswordResponse struct {
	Status      string     `json:"status"`
	ChallengeID *uuid.UUID `json:"challenge_id,omitempty"`
}
type resetPasswordResponse struct {
	Success bool `json:"success"`
}
