package server

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	commonhealth "github.com/huynhanx03/go-common/pkg/common/health"
	commonhandler "github.com/huynhanx03/go-common/pkg/common/http/handler"
	"github.com/huynhanx03/go-common/pkg/common/http/middlewares"
	i18ngin "github.com/huynhanx03/go-common/pkg/i18n/gin"
	commonlogger "github.com/huynhanx03/go-common/pkg/logger"
	"github.com/huynhanx03/go-common/pkg/security/authentication"

	debuglevel "github.com/huynhanx03/judgify/internal/application/workflow/debuglevel"
	contestHttp "github.com/huynhanx03/judgify/internal/contest/adapters/driver/http"
	cultivationHttp "github.com/huynhanx03/judgify/internal/cultivation/adapters/driver/http"
	identityHttp "github.com/huynhanx03/judgify/internal/identity/adapters/driver/http"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	judgeOperations "github.com/huynhanx03/judgify/internal/judge/operations"
	"github.com/huynhanx03/judgify/internal/localization"
	materialHttp "github.com/huynhanx03/judgify/internal/material/adapters/driver/http"
	notificationHttp "github.com/huynhanx03/judgify/internal/notification/adapters/driver/http"
	audithttp "github.com/huynhanx03/judgify/internal/platform/audit/adapters/driver/http"
	authmiddleware "github.com/huynhanx03/judgify/internal/platform/authmiddleware"
	"github.com/huynhanx03/judgify/internal/platform/observability"
	observabilityhttp "github.com/huynhanx03/judgify/internal/platform/observability/adapters/driver/http"
	operationhttp "github.com/huynhanx03/judgify/internal/platform/operation/adapters/driver/http"
	problemHttp "github.com/huynhanx03/judgify/internal/problem/adapters/driver/http"
	realtimeHttp "github.com/huynhanx03/judgify/internal/realtime/adapters/driver/http"
	submissionHttp "github.com/huynhanx03/judgify/internal/submission/adapters/driver/http"
	"github.com/huynhanx03/judgify/internal/tenant/domain"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

// RouterGroup contains all handlers and authorization checker.
type RouterGroup struct {
	AuditHandler                *audithttp.Handler
	IdentityHandler             *identityHttp.IdentityHandler
	JudgeHandler                *judgeOperations.HTTPHandler
	ProblemHandler              *problemHttp.ProblemHandlerGroup
	CultivationHandler          *cultivationHttp.CultivationHandlerGroup
	SubmissionHandler           *submissionHttp.SubmissionHandlerGroup
	ContestHandler              *contestHttp.ContestHandlerGroup
	MaterialHandler             *materialHttp.MaterialHandlerGroup
	NotificationHandler         *notificationHttp.Handler
	NotificationCampaignHandler *notificationHttp.CampaignHandler
	OperationHandler            *operationhttp.Handler
	RealtimeHandler             *realtimeHttp.HandlerGroup
	DebugLevelHandler           *debuglevel.HTTPHandler
	I18nHandler                 *i18ngin.Handler
	AuthzChecker                *authmiddleware.AuthorizationChecker
	AccessVerifier              authentication.Verifier
	TenantScope                 gin.HandlerFunc
	OptionalTenantScope         gin.HandlerFunc
	TenantTransaction           gin.HandlerFunc
	OptionalTenantTransaction   gin.HandlerFunc
	CommunityTransaction        gin.HandlerFunc
}

// NewRouterGroup creates a new RouterGroup.
func NewRouterGroup(
	auditHandler *audithttp.Handler,
	identityHandler *identityHttp.IdentityHandler,
	judgeHandler *judgeOperations.HTTPHandler,
	problemHandler *problemHttp.ProblemHandlerGroup,
	cultivationHandler *cultivationHttp.CultivationHandlerGroup,
	submissionHandler *submissionHttp.SubmissionHandlerGroup,
	contestHandler *contestHttp.ContestHandlerGroup,
	materialHandler *materialHttp.MaterialHandlerGroup,
	notificationHandler *notificationHttp.Handler,
	notificationCampaignHandler *notificationHttp.CampaignHandler,
	operationHandler *operationhttp.Handler,
	realtimeHandler *realtimeHttp.HandlerGroup,
	debugLevelHandler *debuglevel.HTTPHandler,
	authzChecker *authmiddleware.AuthorizationChecker,
	accessVerifier authentication.Verifier,
	tenantScope gin.HandlerFunc,
	optionalTenantScope gin.HandlerFunc,
	tenantTransaction gin.HandlerFunc,
	optionalTenantTransaction gin.HandlerFunc,
	communityTransaction gin.HandlerFunc,
) *RouterGroup {
	return &RouterGroup{
		AuditHandler:                auditHandler,
		IdentityHandler:             identityHandler,
		JudgeHandler:                judgeHandler,
		ProblemHandler:              problemHandler,
		CultivationHandler:          cultivationHandler,
		SubmissionHandler:           submissionHandler,
		ContestHandler:              contestHandler,
		MaterialHandler:             materialHandler,
		NotificationHandler:         notificationHandler,
		NotificationCampaignHandler: notificationCampaignHandler,
		OperationHandler:            operationHandler,
		RealtimeHandler:             realtimeHandler,
		DebugLevelHandler:           debugLevelHandler,
		AuthzChecker:                authzChecker,
		AccessVerifier:              accessVerifier,
		TenantScope:                 tenantScope,
		OptionalTenantScope:         optionalTenantScope,
		TenantTransaction:           tenantTransaction,
		OptionalTenantTransaction:   optionalTenantTransaction,
		CommunityTransaction:        communityTransaction,
	}
}

// registerRoutes registers all routes.
func (rg *RouterGroup) registerRoutes(
	r *gin.Engine,
	serverConfig configuration.Server,
	authenticationConfig configuration.Authentication,
) error {
	publicAuthRateLimit, err := buildRateLimitPolicy(serverConfig, 10)
	if err != nil {
		return fmt.Errorf("http router: configure public authentication rate limit: %w", err)
	}
	publicAuthLimiter, err := middlewares.NewRateLimit(publicAuthRateLimit)
	if err != nil {
		return fmt.Errorf("http router: initialize public authentication rate limit: %w", err)
	}
	publicAuth, publicContent := publicRouteBoundaries(
		r,
		publicAuthLimiter,
		rg.AccessVerifier,
		rg.IdentityHandler.BrowserSession.Access.Name,
		authenticationConfig.MaximumCredentialBytes,
	)
	if rg.CommunityTransaction != nil {
		publicContent.Use(rg.CommunityTransaction)
	}
	identityPublicAuth := componentGroup(publicAuth, "identity")
	rg.IdentityHandler.RegisterPublic(identityPublicAuth)
	// Refresh is an opaque, single-use HttpOnly cookie flow. It deliberately
	// never passes through JWT bearer authentication.
	rg.IdentityHandler.RegisterRefresh(identityPublicAuth)

	// Public content remains readable anonymously, but a presented access token
	// is verified so personalized projections (for example is_solved and
	// is_registered) are computed from the canonical live principal. Invalid
	// credentials fail closed instead of being silently downgraded to anonymous.
	rg.IdentityHandler.RegisterPublicContent(componentGroup(publicContent, "identity"))
	rg.ProblemHandler.RegisterPublic(componentGroup(publicContent, "problem"))
	rg.CultivationHandler.RegisterPublic(componentGroup(publicContent, "cultivation"))
	rg.ContestHandler.RegisterPublic(componentGroup(publicContent, "contest"))
	rg.MaterialHandler.RegisterPublic(componentGroup(publicContent, "material"))
	rg.SubmissionHandler.RegisterPublic(componentGroup(publicContent, "submission"))

	protectedCSRF, err := rg.IdentityHandler.ProtectedCSRFMiddleware()
	if err != nil {
		return fmt.Errorf("http router: configure protected CSRF: %w", err)
	}
	protected := r.Group("/")
	protected.Use(
		authmiddleware.AuthenticationWithVerifier(
			rg.AccessVerifier,
			authmiddleware.WithCredentialSources(authmiddleware.CredentialBearer, authmiddleware.CredentialCookie),
			authmiddleware.WithCredentialCookie(rg.IdentityHandler.BrowserSession.Access.Name),
			authmiddleware.WithMaxCredentialBytes(authenticationConfig.MaximumCredentialBytes),
		),
		protectedCSRF,
	)
	if rg.OptionalTenantScope != nil {
		protected.Use(rg.OptionalTenantScope)
	}
	if rg.OptionalTenantTransaction != nil {
		protected.Use(rg.OptionalTenantTransaction)
	}
	if rg.TenantScope == nil {
		return fmt.Errorf("http router: tenant scope middleware is required")
	}
	tenantProtected := protected.Group("/")
	tenantProtected.Use(rg.TenantScope)
	if rg.TenantTransaction == nil {
		return fmt.Errorf("http router: tenant transaction middleware is required")
	}
	tenantProtected.Use(rg.TenantTransaction)
	{
		tenantProtected.POST(
			"/realtime/tickets",
			requestComponent("realtime"),
			realtimeHttp.NoStore,
			commonhandler.WrapNoReq(rg.RealtimeHandler.IssueTicket),
		)
		rg.IdentityHandler.RegisterProtected(componentGroup(protected, "identity"), rg.AuthzChecker)
		rg.JudgeHandler.RegisterProtected(componentGroup(protected, "judge"), rg.AuthzChecker)
		rg.AuditHandler.RegisterProtected(componentGroup(protected, "audit"), rg.AuthzChecker)
		rg.ProblemHandler.RegisterProtected(componentGroup(tenantProtected, "problem"), rg.AuthzChecker)
		rg.CultivationHandler.RegisterProtected(componentGroup(tenantProtected, "cultivation"), rg.AuthzChecker)
		rg.SubmissionHandler.RegisterProtected(componentGroup(tenantProtected, "submission"), rg.AuthzChecker)
		rg.ContestHandler.RegisterProtected(componentGroup(tenantProtected, "contest"), rg.AuthzChecker)
		rg.MaterialHandler.RegisterProtected(componentGroup(tenantProtected, "material"), rg.AuthzChecker)
		rg.NotificationHandler.RegisterProtected(componentGroup(tenantProtected, "notification"))
		rg.NotificationCampaignHandler.RegisterProtected(
			componentGroup(tenantProtected, "notification"),
			rg.AuthzChecker,
		)
		rg.OperationHandler.RegisterProtected(componentGroup(protected, "operation"), rg.AuthzChecker)
		rg.DebugLevelHandler.RegisterProtected(componentGroup(protected, "operation"), rg.AuthzChecker)
		if rg.I18nHandler != nil {
			rg.I18nHandler.RegisterRoutes(componentGroup(protected, "i18n"))
		}
	}
	return nil
}

func componentGroup(parent *gin.RouterGroup, component string) *gin.RouterGroup {
	group := parent.Group("/")
	group.Use(requestComponent(component))
	return group
}

func requestComponent(component string) gin.HandlerFunc {
	return func(request *gin.Context) {
		ctx := commonlogger.WithComponent(request.Request.Context(), component)
		request.Request = request.Request.WithContext(ctx)
		request.Next()
	}
}

func buildRateLimitPolicy(config configuration.Server, divisor int) (middlewares.RateLimitConfig, error) {
	if divisor <= 0 {
		return middlewares.RateLimitConfig{}, fmt.Errorf("invalid rate-limit divisor")
	}
	policy := middlewares.RateLimitConfig{
		Limit:          dividePositiveCeil(config.RateLimit.Limit, divisor),
		Burst:          dividePositiveCeil(config.RateLimit.Burst, divisor),
		Window:         time.Duration(config.RateLimit.Window) * time.Second,
		TrustedProxies: append([]string(nil), config.TrustedProxies...),
	}
	if _, err := middlewares.NewRateLimiter(policy); err != nil {
		return middlewares.RateLimitConfig{}, err
	}
	return policy, nil
}

func dividePositiveCeil(value, divisor int) int {
	quotient := value / divisor
	if value%divisor != 0 {
		quotient++
	}
	return quotient
}

func publicRouteBoundaries(
	router *gin.Engine,
	authenticationPolicy gin.HandlerFunc,
	verifier authentication.Verifier,
	accessCookieName string,
	maximumCredentialBytes int,
) (*gin.RouterGroup, *gin.RouterGroup) {
	publicAuthentication := router.Group("/")
	publicAuthentication.Use(authenticationPolicy)
	publicContent := publicContentWithOptionalIdentity(router.Group("/"), verifier, accessCookieName, maximumCredentialBytes)
	return publicAuthentication, publicContent
}

func publicContentWithOptionalIdentity(
	parent *gin.RouterGroup,
	verifier authentication.Verifier,
	accessCookieName string,
	maximumCredentialBytes int,
) *gin.RouterGroup {
	group := parent.Group("/")
	group.Use(authmiddleware.OptionalAuthenticationWithVerifier(
		verifier,
		authmiddleware.WithCredentialSources(authmiddleware.CredentialBearer, authmiddleware.CredentialCookie),
		authmiddleware.WithCredentialCookie(accessCookieName),
		authmiddleware.WithMaxCredentialBytes(maximumCredentialBytes),
	))
	communityScope, _ := tenantctx.Tenant(domain.CommunityID)
	group.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(tenantctx.WithContext(c.Request.Context(), communityScope))
		c.Next()
	})
	return group
}

// Ping health check endpoint.
func Ping(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "OK",
		"message": "Judgify service running!",
	})
}

func registerHealthRoutes(router *gin.Engine, registry *commonhealth.Registry) {
	handler := gin.WrapH(commonhealth.HTTPHandler(registry))
	router.GET("/live", handler)
	router.GET("/ready", handler)
}

const defaultRequestTimeout = 30 * time.Second

func installRequestPolicy(router *gin.Engine, config configuration.Server) error {
	if router == nil {
		return fmt.Errorf("http router: nil engine")
	}
	bodyLimit := config.MaxRequestBodyBytes
	if bodyLimit <= 0 {
		bodyLimit = middlewares.DefaultBodyLimit
	}
	requestTimeout := time.Duration(config.RequestTimeoutSeconds) * time.Second
	if requestTimeout <= 0 {
		requestTimeout = defaultRequestTimeout
	}
	deadline, err := middlewares.RequestDeadline(requestTimeout)
	if err != nil {
		return fmt.Errorf("http router: configure request deadline: %w", err)
	}
	router.Use(middlewares.BodyLimit(bodyLimit), deadline)
	return nil
}

// NewEngine creates and configures the Gin engine.
func NewEngine(
	routerGroup *RouterGroup,
	healthRegistry *commonhealth.Registry,
	metrics *observability.Metrics,
	serverConfig configuration.Server,
	authenticationConfig configuration.Authentication,
	logger *commonlogger.Logger,
) (*gin.Engine, error) {
	if routerGroup == nil || routerGroup.AccessVerifier == nil || routerGroup.RealtimeHandler == nil ||
		routerGroup.NotificationHandler == nil ||
		routerGroup.NotificationCampaignHandler == nil ||
		routerGroup.OperationHandler == nil ||
		routerGroup.DebugLevelHandler == nil ||
		routerGroup.JudgeHandler == nil ||
		routerGroup.AuditHandler == nil || healthRegistry == nil ||
		metrics == nil || logger == nil {
		return nil, fmt.Errorf("http router: invalid dependencies")
	}
	switch strings.ToLower(strings.TrimSpace(string(serverConfig.Mode))) {
	case "dev", "development", "test":
		gin.SetMode(gin.DebugMode)
	default:
		gin.SetMode(gin.ReleaseMode)
	}
	localeMiddleware, err := i18ngin.NewLocaleMiddleware(i18ngin.LocaleConfig{
		DefaultLocale: localization.DefaultLocale,
		SupportedLocales: []string{
			localization.DefaultLocale,
			"en",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("http router: configure locale middleware: %w", err)
	}

	r := gin.New()
	if err := r.SetTrustedProxies(append([]string(nil), serverConfig.TrustedProxies...)); err != nil {
		return nil, fmt.Errorf("http router: configure trusted proxies: %w", err)
	}
	// Envoy owns public completion logs. Direct development traffic gets its
	// completion log here; both paths still receive a contextual logger.
	gatewayMode := os.Getenv("JUDGIFY_GATEWAY_IDENTITY_MODE")
	r.Use(GatewayIdentity(gatewayMode))
	r.Use(otelgin.Middleware("judgify-api"))
	r.Use(observabilityhttp.Middleware(metrics, "api"))
	r.Use(middlewares.RequestID())
	r.Use(requestContextLogger(logger))
	if !strings.EqualFold(strings.TrimSpace(gatewayMode), GatewayIdentityEnvoy) {
		r.Use(middlewares.RequestLogger(logger))
	}
	r.Use(localeMiddleware)
	// Metrics wraps recovery so a recovered panic is still accounted as a 5xx.
	r.Use(middlewares.RecoveryMiddleware(logger))
	cors, err := middlewares.CORS(middlewares.CORSOptions{
		AllowedOrigins:   append([]string(nil), authenticationConfig.BrowserOrigins...),
		AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowedHeaders:   []string{"Accept-Language", "Authorization", "Content-Type", "Idempotency-Key", "If-Match", "X-Tenant-ID", identityHttp.CSRFHeaderName},
		ExposedHeaders:   []string{"ETag", "Idempotency-Replayed", "Location", "Retry-After", commonlogger.RequestIDHeader},
		AllowCredentials: true,
		MaxAge:           10 * time.Minute,
	})
	if err != nil {
		return nil, fmt.Errorf("http router: configure CORS: %w", err)
	}
	r.Use(cors)

	r.GET("/ping", Ping)
	registerHealthRoutes(r, healthRegistry)
	// WebSocket owns its own per-IP/per-principal admission, backpressure and
	// origin checks. Register it before request circuit/rate middleware so a
	// long-lived upgraded connection cannot distort ordinary HTTP resilience.
	r.GET("/ws", requestComponent("realtime"), routerGroup.RealtimeHandler.WebSocket)
	if err := installRequestPolicy(r, serverConfig); err != nil {
		return nil, err
	}

	rateLimitPolicy, err := buildRateLimitPolicy(serverConfig, 1)
	if err != nil {
		return nil, fmt.Errorf("http router: configure rate limit: %w", err)
	}
	rateLimiter, err := middlewares.NewRateLimit(rateLimitPolicy)
	if err != nil {
		return nil, fmt.Errorf("http router: initialize rate limit: %w", err)
	}
	r.Use(rateLimiter)

	// Register routes
	if err := routerGroup.registerRoutes(r, serverConfig, authenticationConfig); err != nil {
		return nil, err
	}

	return r, nil
}
