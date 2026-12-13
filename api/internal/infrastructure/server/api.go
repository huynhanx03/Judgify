package server

import (
	"context"
	"errors"
	"fmt"

	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	grpcserver "github.com/huynhanx03/go-common/pkg/common/grpc/server"
	"github.com/huynhanx03/go-common/pkg/common/lifecycle"
	commonworkflow "github.com/huynhanx03/go-common/pkg/workflow/temporal"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	temporalclient "go.temporal.io/sdk/client"
	"go.uber.org/zap"
	"google.golang.org/grpc"

	envoyauthz "github.com/huynhanx03/judgify/internal/infrastructure/authz"
	"github.com/huynhanx03/judgify/internal/infrastructure/bootstrap"
	"github.com/huynhanx03/judgify/internal/infrastructure/composition"
	"github.com/huynhanx03/judgify/internal/infrastructure/eventdelivery"
	"github.com/huynhanx03/judgify/internal/platform/observability"
	"github.com/huynhanx03/judgify/internal/platform/processhealth"
	"github.com/huynhanx03/judgify/internal/platform/tracing"
	tenantdomain "github.com/huynhanx03/judgify/internal/tenant/domain"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

// BuildAPI composes API-only dependencies. It never constructs NATS, Docker,
// a judge worker, or starts any component.
func BuildAPI(ctx context.Context, process *bootstrap.Process) (components []lifecycle.Component, buildErr error) {
	if ctx == nil || process == nil {
		return nil, fmt.Errorf("compose API: invalid dependencies")
	}
	if process.Config.Temporal.Address == "" {
		return nil, fmt.Errorf("compose API: Temporal address is required")
	}
	owned := make([]lifecycle.Component, 0, 18)
	defer func() {
		if buildErr != nil {
			components = owned
		}
	}()
	if err := process.LoadKeys(); err != nil {
		return nil, err
	}
	communityScope, err := tenantctx.Tenant(tenantdomain.CommunityID)
	if err != nil {
		return nil, fmt.Errorf("compose API Community tenant scope: %w", err)
	}
	ctx = tenantctx.WithContext(ctx, communityScope)
	metrics, err := observability.New(observability.Config{
		Role:        "api",
		Environment: string(process.Config.Server.Mode),
		Version:     process.Config.Observability.Version,
	})
	if err != nil {
		return nil, fmt.Errorf("compose API metrics: %w", err)
	}
	if err := process.RegisterDatabaseObserver(metrics.ObserveDatabase); err != nil {
		return nil, fmt.Errorf("compose API database metrics: %w", err)
	}
	traceProvider, err := tracing.NewWithConfig(ctx, tracing.Config{
		ServiceName: "judgify-api", ServiceNamespace: "judgify",
		ServiceVersion: process.Config.Observability.Version,
		Environment:    string(process.Config.Server.Mode), ProcessRole: "api",
		Endpoint: process.Config.Observability.TraceEndpoint,
	})
	if err != nil {
		return nil, fmt.Errorf("compose API tracing: %w", err)
	}
	if err := process.RegisterCleanup("api-tracing", traceProvider.Shutdown); err != nil {
		return nil, fmt.Errorf("register API tracing cleanup: %w", errors.Join(err, traceProvider.Shutdown(ctx)))
	}
	database, err := process.OpenDatabase()
	if err != nil {
		return nil, err
	}
	driver, ok := database.DialectDriver()
	if !ok {
		return nil, fmt.Errorf("compose API database metrics: SQL driver unavailable")
	}
	pool, err := observability.SQLPool(driver)
	if err != nil {
		return nil, fmt.Errorf("compose API database metrics: %w", err)
	}
	if err := metrics.RegisterDatabasePool(pool); err != nil {
		return nil, fmt.Errorf("compose API database pool metrics: %w", err)
	}
	localCache, err := process.OpenCache()
	if err != nil {
		return nil, err
	}
	container, err := composition.SetupDependencies(ctx, composition.Dependencies{
		Database: database,
		Cache:    localCache,
		Config:   process.Config,
		Logger:   process.Logger,
	})
	if err != nil {
		return nil, fmt.Errorf("compose API domains: %w", err)
	}
	owned = append(owned,
		container.Realtime.TicketStore,
		container.Realtime.HubLifecycle,
		container.Realtime.AuthorizationTailer,
		container.Identity.SecurityEmailDispatcher,
		container.Identity.ReceiptJanitor,
		container.Identity.AuthorizationRuntime,
		container.Identity.SessionAuthenticator,
	)
	if err := process.RegisterCleanup("debug-window", container.DebugWindow.Shutdown); err != nil {
		return nil, fmt.Errorf("register API debug window cleanup: %w", errors.Join(err, container.DebugWindow.Shutdown(ctx)))
	}
	if err := container.Cultivation.TraitOfferService.RefreshCatalog(ctx); err != nil {
		return nil, fmt.Errorf("compose onboarding trait catalog: %w", err)
	}
	scheduler, err := NewScheduler(
		container.Problem.ProblemRepo,
		zap.New(process.Logger.Core()).Named("stats-scheduler"),
	)
	if err != nil {
		return nil, err
	}
	owned = append(owned, scheduler)
	var temporalSDK temporalclient.Client
	if process.Config.Temporal.Address != "" {
		temporal, dialErr := commonworkflow.Dial(
			ctx,
			process.Logger,
			process.Config.Temporal,
			commonworkflow.WithTracing(traceProvider.TracerProvider()),
		)
		if dialErr != nil {
			return nil, fmt.Errorf("connect API Temporal client: %w", dialErr)
		}
		if cleanupErr := process.RegisterCleanup("api-temporal", temporal.Shutdown); cleanupErr != nil {
			return nil, errors.Join(
				fmt.Errorf("register API Temporal cleanup: %w", cleanupErr),
				temporal.Shutdown(context.WithoutCancel(ctx)),
			)
		}
		temporalSDK = temporal.SDK()
	}
	eventDelivery, err := eventdelivery.New(
		container,
		database,
		process.Config.Outbox,
		process.Logger,
		temporalSDK,
	)
	if err != nil {
		return nil, err
	}
	owned = append(owned, eventDelivery)
	authorization, ok := container.Identity.AuthorizationRuntime.(observability.AuthorizationRevisionSource)
	if !ok {
		return nil, fmt.Errorf("compose API authorization metrics: runtime unavailable")
	}
	if err := metrics.RegisterDurableAPICollectors(pool, container.OperationKinds); err != nil {
		return nil, fmt.Errorf("compose API durable metrics: %w", err)
	}
	if err := metrics.RegisterAuthorizationCollector(authorization); err != nil {
		return nil, fmt.Errorf("compose API authorization metrics: %w", err)
	}
	if err := metrics.RegisterReplayCollector(eventDelivery); err != nil {
		return nil, fmt.Errorf("compose API replay metrics: %w", err)
	}
	if err := metrics.RegisterWebSocketCollector(container.Realtime.Hub); err != nil {
		return nil, fmt.Errorf("compose API websocket metrics: %w", err)
	}
	healthRegistry, healthControl, err := NewObservedAPIHealthRegistry(APIHealthDependencies{
		Database:                    process.DatabaseHealthChecker(),
		EventDelivery:               eventDelivery,
		Authorization:               container.Identity.AuthorizationHealth,
		RealtimeHub:                 container.Realtime.HubHealth,
		RealtimeAuthorizationTailer: container.Realtime.AuthorizationTailerHealth,
		SecurityEmail:               container.Identity.SecurityEmailHealth,
		ReceiptJanitor:              container.Identity.ReceiptJanitor,
		DebugWindow:                 container.DebugWindow,
	}, metrics)
	if err != nil {
		return nil, fmt.Errorf("compose API health: %w", err)
	}
	owned = append(owned, healthControl)
	probeServer, err := processhealth.NewProbeServer(
		process.Config.Observability.APIProbeAddress,
		healthRegistry,
		metrics.Handler(),
	)
	if err != nil {
		return nil, fmt.Errorf("compose API private probes: %w", err)
	}
	owned = append(owned, probeServer)
	server, err := NewHTTPServer(
		container,
		healthRegistry,
		metrics,
		process.Config.Server,
		process.Config.Authentication,
		process.Logger,
	)
	if err != nil {
		return nil, err
	}
	owned = append(owned, server)
	authzTLS, err := envoyauthz.LoadServerMTLS(
		process.Config.Observability.EnvoyAuthzCertificatePath,
		process.Config.Observability.EnvoyAuthzPrivateKeyPath,
		process.Config.Observability.EnvoyAuthzClientCAPath,
	)
	if err != nil {
		return nil, fmt.Errorf("compose API envoy ext authz TLS: %w", err)
	}
	authzServer, err := grpcserver.New(grpcserver.Config{
		Name:         "envoy-ext-authz-grpc-server",
		Address:      process.Config.Observability.EnvoyAuthzAddress,
		TLS:          authzTLS,
		Logger:       process.Logger,
		StatsHandler: otelgrpc.NewServerHandler(),
	}, func(server *grpc.Server) {
		authv3.RegisterAuthorizationServer(server, envoyauthz.NewCheckServer(
			envoyauthz.DefaultPolicies(),
			container.Identity.SessionAuthenticator,
			container.Identity.AuthorizationService,
			container.Identity.IdentityHandler.BrowserSession.Access.Name,
		))
	})
	if err != nil {
		return nil, fmt.Errorf("compose API envoy ext authz: %w", err)
	}
	owned = append(owned, authzServer)
	return orderedAPIComponents(
		scheduler,
		healthControl,
		container.Realtime.TicketStore,
		container.Realtime.HubLifecycle,
		container.Realtime.AuthorizationTailer,
		eventDelivery,
		container.Identity.SecurityEmailDispatcher,
		container.Identity.ReceiptJanitor,
		container.Identity.AuthorizationRuntime,
		container.Identity.SessionAuthenticator,
		probeServer,
		authzServer,
		server,
	), nil
}

// orderedAPIComponents expresses admission dependencies directly. The shared
// lifecycle shuts components down in reverse registration order, so the HTTP
// server stops accepting requests before the session touch writer drains.
func orderedAPIComponents(
	scheduler lifecycle.Component,
	healthControl lifecycle.Component,
	realtimeTickets lifecycle.Component,
	realtimeHub lifecycle.Component,
	realtimeAuthorizationTailer lifecycle.Component,
	eventDelivery lifecycle.Component,
	securityEmail lifecycle.Component,
	receiptJanitor lifecycle.Component,
	authorizationRuntime lifecycle.Component,
	sessionAuthenticator lifecycle.Component,
	probeServer lifecycle.Component,
	authzServer lifecycle.Component,
	server lifecycle.Component,
) []lifecycle.Component {
	return []lifecycle.Component{
		scheduler,
		healthControl,
		realtimeTickets,
		realtimeHub,
		realtimeAuthorizationTailer,
		eventDelivery,
		securityEmail,
		receiptJanitor,
		authorizationRuntime,
		sessionAuthenticator,
		probeServer,
		authzServer,
		server,
	}
}
