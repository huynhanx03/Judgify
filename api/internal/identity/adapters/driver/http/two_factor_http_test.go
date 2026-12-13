package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/huynhanx03/go-common/pkg/security/authentication"
	dto "github.com/huynhanx03/judgify/internal/identity/contract"
	"github.com/huynhanx03/judgify/internal/ports"
	"github.com/stretchr/testify/require"
)

func TestTOTPSetupRequiresSessionAndDisablesCaching(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID, sessionID := uuid.New(), uuid.New()
	now := time.Now().UTC()
	service := &twoFactorHTTPServiceStub{
		setupResponse: &dto.TOTPSetupResponse{
			SetupID: userID, QRDataURL: "data:image/png;base64,AA==",
			SetupKey: "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP", ExpiresAt: now.Add(10 * time.Minute),
		},
	}
	requestContext := context.Background()
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(requestContext)
		c.Next()
	})
	(&IdentityHandler{TwoFactorService: service}).RegisterProtected(router.Group(""), nil)

	unauthenticated := httptest.NewRecorder()
	router.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodPost, "/auth/2fa/totp/setup", nil))
	require.Equal(t, http.StatusUnauthorized, unauthenticated.Code)
	require.Zero(t, service.setupCalls)

	requestContext = authentication.WithPrincipal(context.Background(), authentication.Principal{
		Authenticated: true, Subject: userID.String(), UserID: userID.String(),
		SessionID: sessionID.String(), TokenID: uuid.NewString(),
		AuthenticatedAt: now.Add(-time.Minute), AuthenticatedUntil: now.Add(time.Hour),
		SecurityVersion: 1,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/auth/2fa/totp/setup", nil))

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	require.Equal(t, 1, service.setupCalls)
	require.Equal(t, userID, service.userID)
	require.Equal(t, sessionID, service.sessionID)
	require.Contains(t, response.Body.String(), `"qr_data_url":"data:image/png;base64,AA=="`)
	require.Contains(t, response.Body.String(), `"setup_key":"JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"`)
}

type twoFactorHTTPServiceStub struct {
	ports.TwoFactorService
	setupResponse *dto.TOTPSetupResponse
	setupCalls    int
	userID        uuid.UUID
	sessionID     uuid.UUID
}

func (stub *twoFactorHTTPServiceStub) SetupTOTP(
	_ context.Context,
	userID, sessionID uuid.UUID,
) (*dto.TOTPSetupResponse, error) {
	stub.setupCalls++
	stub.userID, stub.sessionID = userID, sessionID
	return stub.setupResponse, nil
}
