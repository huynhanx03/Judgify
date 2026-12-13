package http

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/common/apperr"
	commonrequest "github.com/huynhanx03/go-common/pkg/common/http/request"
	"github.com/huynhanx03/go-common/pkg/common/http/response"

	dto "github.com/huynhanx03/judgify/internal/identity/contract"
)

type completeMFAChallengeRequest struct {
	ChallengeID uuid.UUID `json:"challenge_id" validate:"required"`
	Method      string    `json:"method" validate:"required,oneof=totp recovery_code"`
	Code        string    `json:"code" validate:"required,max=40"`
}

type totpConfirmRequest struct {
	SetupID uuid.UUID `json:"setup_id" validate:"required"`
	Code    string    `json:"code" validate:"required,len=6,numeric"`
}

type totpDisableRequest struct {
	Method string `json:"method" validate:"required,oneof=totp recovery_code"`
	Code   string `json:"code" validate:"required,max=40"`
}

type mfaChallengeHTTPResponse struct {
	Status      string    `json:"status"`
	ChallengeID uuid.UUID `json:"challenge_id"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type totpSetupHTTPResponse struct {
	SetupID   uuid.UUID `json:"setup_id"`
	QRDataURL string    `json:"qr_data_url"`
	SetupKey  string    `json:"setup_key"`
	ExpiresAt time.Time `json:"expires_at"`
}

type totpConfirmHTTPResponse struct {
	Enabled       bool     `json:"enabled"`
	RecoveryCodes []string `json:"recovery_codes"`
}

type totpStatusHTTPResponse struct {
	Enabled                bool `json:"enabled"`
	RecoveryCodesRemaining int  `json:"recovery_codes_remaining"`
}

func (h *IdentityHandler) completeMFAChallengeSession(c *gin.Context) {
	if h == nil || h.TwoFactorService == nil || h.BrowserSession.Validate() != nil {
		identityHTTPFail(c, apperr.New(apperr.CodeInternalServer, "two-factor transport unavailable", nil))
		return
	}
	preSessionID, err := h.requirePreSessionMutation(c)
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	request, err := commonrequest.ParseRequest[completeMFAChallengeRequest](c)
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	credentials, err := h.TwoFactorService.CompleteLogin(c.Request.Context(), &dto.CompleteMFAChallengeRequest{
		ChallengeID: request.ChallengeID, PreSessionID: preSessionID,
		Method: request.Method, Code: request.Code,
	})
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	if credentials.SessionID == uuid.Nil {
		identityHTTPFail(c, apperr.New(apperr.CodeInternalServer, "invalid session issuance", nil))
		return
	}
	if err := h.writeSessionCookies(
		c, credentials.SessionID, credentials.AccessToken, credentials.AccessTokenExpiresAt,
		credentials.RefreshToken, credentials.RefreshTokenExpiresAt,
	); err != nil {
		identityHTTPFail(c, err)
		return
	}
	noStore(c)
	response.Respond(c, &successResponse{Success: true})
}

func (h *IdentityHandler) getTOTPStatus(c *gin.Context) {
	userID, _, err := recoveryContactPrincipal(c.Request.Context())
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	result, err := h.TwoFactorService.TOTPStatus(c.Request.Context(), userID)
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	noStore(c)
	response.Respond(c, totpStatusHTTPResponse{
		Enabled: result.Enabled, RecoveryCodesRemaining: result.RecoveryCodesRemaining,
	})
}

func (h *IdentityHandler) setupTOTP(c *gin.Context) {
	userID, sessionID, err := recoveryContactPrincipal(c.Request.Context())
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	result, err := h.TwoFactorService.SetupTOTP(c.Request.Context(), userID, sessionID)
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	noStore(c)
	response.Respond(c, totpSetupHTTPResponse{
		SetupID: result.SetupID, QRDataURL: result.QRDataURL, SetupKey: result.SetupKey, ExpiresAt: result.ExpiresAt,
	})
}

func (h *IdentityHandler) confirmTOTP(c *gin.Context) {
	userID, sessionID, err := recoveryContactPrincipal(c.Request.Context())
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	request, err := commonrequest.ParseRequest[totpConfirmRequest](c)
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	result, err := h.TwoFactorService.ConfirmTOTP(
		c.Request.Context(), userID, sessionID, request.SetupID, request.Code,
	)
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	noStore(c)
	response.Respond(c, totpConfirmHTTPResponse{
		Enabled: result.Enabled, RecoveryCodes: result.RecoveryCodes,
	})
}

func (h *IdentityHandler) disableTOTP(c *gin.Context) {
	userID, sessionID, err := recoveryContactPrincipal(c.Request.Context())
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	request, err := commonrequest.ParseRequest[totpDisableRequest](c)
	if err != nil {
		identityHTTPFail(c, err)
		return
	}
	if err := h.TwoFactorService.DisableTOTP(
		c.Request.Context(), userID, sessionID, request.Method, request.Code,
	); err != nil {
		identityHTTPFail(c, err)
		return
	}
	noStore(c)
	response.Respond(c, &successResponse{Success: true})
}

func completeMFAResponse(challenge *dto.MFAChallengeResponse) *mfaChallengeHTTPResponse {
	if challenge == nil {
		return nil
	}
	return &mfaChallengeHTTPResponse{
		Status: "mfa_required", ChallengeID: challenge.ChallengeID, ExpiresAt: challenge.ExpiresAt,
	}
}

func validMFAChallengeResponse(challenge *dto.MFAChallengeResponse) bool {
	return challenge != nil && challenge.ChallengeID != uuid.Nil && !challenge.ExpiresAt.IsZero()
}
