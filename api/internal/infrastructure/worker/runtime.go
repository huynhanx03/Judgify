// Package worker owns the production judge-worker process graph. Product HTTP
// handlers never import this package, Docker, or broker-specific code.
package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"entgo.io/ent/dialect"
	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	sdkworker "go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	"github.com/huynhanx03/go-common/pkg/common/lifecycle"
	commonworkflow "github.com/huynhanx03/go-common/pkg/workflow/temporal"

	contestlifecycle "github.com/huynhanx03/judgify/internal/application/workflow/contestlifecycle"
	dailyranking "github.com/huynhanx03/judgify/internal/application/workflow/dailyranking"
	notificationcampaign "github.com/huynhanx03/judgify/internal/application/workflow/notificationcampaign"
	operationworkflow "github.com/huynhanx03/judgify/internal/application/workflow/operation"
	contestdb "github.com/huynhanx03/judgify/internal/contest/adapters/driven/db"
	contestservice "github.com/huynhanx03/judgify/internal/contest/usecase"
	cultivationdb "github.com/huynhanx03/judgify/internal/cultivation/adapters/driven/db"
	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/infrastructure/bootstrap"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	"github.com/huynhanx03/judgify/internal/infrastructure/natsjs"
	notificationdb "github.com/huynhanx03/judgify/internal/notification/adapters/driven/db"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	"github.com/huynhanx03/judgify/internal/platform/observability"
	platformoperation "github.com/huynhanx03/judgify/internal/platform/operation"
	"github.com/huynhanx03/judgify/internal/platform/processhealth"
	"github.com/huynhanx03/judgify/internal/platform/tracing"
	problemstorage "github.com/huynhanx03/judgify/internal/problem/adapters/driven/storage"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	"github.com/huynhanx03/judgify/internal/problem/testpackage"
	submissionentity "github.com/huynhanx03/judgify/internal/submission/domain"
	"github.com/huynhanx03/judgify/pkg/judging"
	"go.uber.org/zap"
)

var ErrInvalidWorker = errors.New("worker runtime: invalid configuration")

// Build composes the worker runtime and its private process-health surface. It
// opens only the shared database; all returned components remain inert until
// the process lifecycle starts them.
func Build(ctx context.Context, process *bootstrap.Process) (components []lifecycle.Component, buildErr error) {
	if ctx == nil || process == nil {
		return nil, ErrInvalidWorker
	}
	if process.Config.Temporal.Address == "" {
		return nil, fmt.Errorf("%w: Temporal address is required", ErrInvalidWorker)
	}
	owned := make([]lifecycle.Component, 0, 4)
	defer func() {
		if buildErr != nil {
			components = owned
		}
	}()
	traceProvider, err := tracing.NewWithConfig(ctx, tracing.Config{
		ServiceName: "judgify-api", ServiceNamespace: "judgify",
		ServiceVersion: process.Config.Observability.Version,
		Environment:    string(process.Config.Server.Mode), ProcessRole: "worker",
		Endpoint: process.Config.Observability.TraceEndpoint,
	})
	if err != nil {
		return nil, fmt.Errorf("compose worker tracing: %w", err)
	}
	if err := process.RegisterCleanup("worker-tracing", traceProvider.Shutdown); err != nil {
		return nil, fmt.Errorf("register worker tracing cleanup: %w", errors.Join(err, traceProvider.Shutdown(ctx)))
	}
	metrics, err := observability.New(observability.Config{
		Role:        string(processhealth.RoleWorker),
		Environment: string(process.Config.Server.Mode),
		Version:     process.Config.Observability.Version,
	})
	if err != nil {
		return nil, fmt.Errorf("compose worker metrics: %w", err)
	}
	if err := process.RegisterDatabaseObserver(metrics.ObserveDatabase); err != nil {
		return nil, fmt.Errorf("compose worker database metrics: %w", err)
	}
	messageBus, err := natsjs.NewClient(process.Config.NATS)
	if err != nil {
		return nil, fmt.Errorf("compose worker JetStream client: %w", err)
	}
	if err := process.RegisterCleanup("worker-jetstream", messageBus.Shutdown); err != nil {
		return nil, fmt.Errorf("register worker JetStream cleanup: %w", err)
	}
	if err := metrics.RegisterJetStreamConsumerCollector(messageBus,
		observability.JetStreamConsumer{
			Name: "judge_dispatch", Stream: process.Config.NATS.Jobs.Stream,
			Durable: process.Config.NATS.Jobs.Durable,
		},
		observability.JetStreamConsumer{
			Name: "solve_reward", Stream: process.Config.NATS.Events.Stream,
			Durable: process.Config.NATS.Events.Durable,
		},
	); err != nil {
		return nil, fmt.Errorf("compose JetStream consumer metrics: %w", err)
	}
	if err := metrics.RegisterJetStreamStreamCollector(messageBus, observability.JetStreamStream{
		Name: "parking", Stream: process.Config.NATS.Parking.Stream,
	}); err != nil {
		return nil, fmt.Errorf("compose JetStream stream metrics: %w", err)
	}
	database, err := process.OpenDatabase()
	if err != nil {
		return nil, err
	}
	driver, ok := database.DialectDriver()
	if !ok || driver.Dialect() != dialect.Postgres {
		return nil, fmt.Errorf("%w: worker SQL driver unavailable", ErrInvalidWorker)
	}
	pool, err := observability.SQLPool(driver)
	if err != nil {
		return nil, fmt.Errorf("%w: worker SQL pool unavailable", ErrInvalidWorker)
	}
	if err := metrics.RegisterDatabasePool(pool); err != nil {
		return nil, fmt.Errorf("compose worker database pool metrics: %w", err)
	}
	if err := metrics.RegisterJudgeDispatchCollector(pool); err != nil {
		return nil, fmt.Errorf("compose worker judge dispatch metrics: %w", err)
	}
	if err := metrics.RegisterSolveRewardDeliveryCollectors(pool); err != nil {
		return nil, fmt.Errorf("compose solve reward durable metrics: %w", err)
	}
	runtime, err := newProductionRuntime(
		process.Config.Judge,
		database,
		zap.New(process.Logger.Core()).Named("judge-worker").With(zap.String("component", "judge")),
		metrics,
	)
	if err != nil {
		return nil, err
	}
	packageStore, err := problemstorage.NewS3(process.Config.ObjectStorage)
	if err != nil {
		return nil, fmt.Errorf("compose judge test package storage: %w", err)
	}
	packageCache, err := testpackage.NewCache(
		packageStore,
		process.Config.ObjectStorage.CacheDirectory,
		process.Config.ObjectStorage.CacheMaximumBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("compose judge test package cache: %w", err)
	}
	runtime.packages = packageCache
	runtime.natsConfig = process.Config.NATS
	runtime.natsClient = messageBus
	owned = append(owned, runtime)
	if err := metrics.RegisterWorkerRuntimeCollector(runtime); err != nil {
		return nil, fmt.Errorf("compose worker runtime metrics: %w", err)
	}
	rewardDelivery, err := newRewardDelivery(
		process.Config.NATS,
		process.Config.Outbox,
		database,
		messageBus,
		zap.New(process.Logger.Core()).Named("solve-reward-delivery").With(zap.String("component", "cultivation")),
	)
	if err != nil {
		return nil, fmt.Errorf("compose solve reward delivery: %w", err)
	}
	owned = append(owned, rewardDelivery)
	var dailyRankingWorker lifecycle.Component
	var notificationCampaignWorker lifecycle.Component
	var operationWorker lifecycle.Component
	var contestLifecycleWorker lifecycle.Component
	if process.Config.Temporal.Address != "" {
		temporalClient, dialErr := commonworkflow.Dial(
			ctx,
			process.Logger,
			process.Config.Temporal,
			commonworkflow.WithTracing(traceProvider.TracerProvider()),
		)
		if dialErr != nil {
			return nil, fmt.Errorf("connect worker Temporal client: %w", dialErr)
		}
		if cleanupErr := process.RegisterCleanup("worker-temporal", temporalClient.Shutdown); cleanupErr != nil {
			return nil, errors.Join(
				fmt.Errorf("register worker Temporal cleanup: %w", cleanupErr),
				temporalClient.Shutdown(context.WithoutCancel(ctx)),
			)
		}
		dailyRankingWorker, err = buildDailyRankingWorker(ctx, process, database, temporalClient)
		if err != nil {
			return nil, err
		}
		owned = append(owned, dailyRankingWorker)
		notificationCampaignWorker, err = buildNotificationCampaignWorker(process, database, temporalClient)
		if err != nil {
			return nil, err
		}
		owned = append(owned, notificationCampaignWorker)
		operationWorker, err = buildOperationWorker(process, database, temporalClient)
		if err != nil {
			return nil, err
		}
		owned = append(owned, operationWorker)
		contestLifecycleWorker, err = buildContestLifecycleWorker(process, database, temporalClient)
		if err != nil {
			return nil, err
		}
		owned = append(owned, contestLifecycleWorker)
	}
	readiness, _, err := NewWorkerReadinessDependencies(
		runtime.readiness,
		pool,
		process.DatabaseHealthChecker(),
		rewardDelivery,
	)
	if err != nil {
		return nil, fmt.Errorf("compose worker readiness: %w", err)
	}
	healthDependencies, err := WorkerHealthDependencies(readiness)
	if err != nil {
		return nil, fmt.Errorf("compose worker health dependencies: %w", err)
	}
	healthRegistry, healthControl, err := processhealth.New(
		processhealth.RoleWorker,
		healthDependencies,
		metrics,
	)
	if err != nil {
		return nil, fmt.Errorf("compose worker health: %w", err)
	}
	owned = append(owned, healthControl)
	probeServer, err := processhealth.NewProbeServer(
		process.Config.Observability.WorkerProbeAddress,
		healthRegistry,
		metrics.Handler(),
	)
	if err != nil {
		return nil, fmt.Errorf("compose worker private probes: %w", err)
	}
	probe := workerProbeServer{next: probeServer}
	owned = append(owned, probe)
	// Reverse shutdown stops probes, drains active judge jobs, then stops the
	// reward relay. The process cleanup closes JetStream after all consumers.
	components = []lifecycle.Component{
		healthControl,
		rewardDelivery,
		runtime,
		probe,
	}
	if dailyRankingWorker != nil {
		components = append(components, dailyRankingWorker)
	}
	if notificationCampaignWorker != nil {
		components = append(components, notificationCampaignWorker)
	}
	if operationWorker != nil {
		components = append(components, operationWorker)
	}
	if contestLifecycleWorker != nil {
		components = append(components, contestLifecycleWorker)
	}
	return components, nil
}

func buildNotificationCampaignWorker(
	process *bootstrap.Process,
	database *internalent.EntClient,
	client *commonworkflow.Client,
) (lifecycle.Component, error) {
	var err error
	workerConfig := process.Config.TemporalWorker
	workerConfig.Name = "notification-campaign"
	workerConfig.TaskQueue = notificationcampaign.TaskQueue
	worker, err := commonworkflow.NewWorker(client, workerConfig, sdkworker.Options{})
	if err != nil {
		return nil, fmt.Errorf("compose notification campaign Temporal worker: %w", err)
	}
	repository, err := notificationdb.NewCampaignRepository(database)
	if err != nil {
		return nil, fmt.Errorf("compose notification campaign repository: %w", err)
	}
	transactions := database.UnitOfWork()
	notificationcampaign.Register(worker.SDK(), notificationcampaign.Activities{
		Repository: repository, Transactions: transactions,
	})
	return worker, nil
}

func buildDailyRankingWorker(
	ctx context.Context,
	process *bootstrap.Process,
	database *internalent.EntClient,
	client *commonworkflow.Client,
) (lifecycle.Component, error) {
	var err error
	repository, err := cultivationdb.NewDailyRankingRepository(database)
	if err != nil {
		return nil, fmt.Errorf("compose daily ranking repository: %w", err)
	}
	workerConfig := process.Config.TemporalWorker
	if workerConfig.Name == "" {
		workerConfig.Name = "daily-ranking"
	}
	if workerConfig.TaskQueue == "" {
		workerConfig.TaskQueue = dailyranking.TaskQueue
	}
	worker, err := commonworkflow.NewWorker(client, workerConfig, sdkworker.Options{})
	if err != nil {
		return nil, fmt.Errorf("compose daily ranking Temporal worker: %w", err)
	}
	worker.SDK().RegisterWorkflowWithOptions(
		dailyranking.DailyRankingWorkflow,
		workflow.RegisterOptions{Name: dailyranking.WorkflowName},
	)
	worker.SDK().RegisterActivityWithOptions(
		dailyranking.Activities{Repository: repository}.Publish,
		activity.RegisterOptions{Name: dailyranking.ActivityName},
	)
	if err := ensureDailyRankingSchedule(ctx, client.SDK(), workerConfig.TaskQueue); err != nil {
		return nil, err
	}
	if err := startDailyRankingBootstrap(ctx, client.SDK(), workerConfig.TaskQueue); err != nil {
		return nil, err
	}
	return worker, nil
}

func buildOperationWorker(
	process *bootstrap.Process,
	database *internalent.EntClient,
	client *commonworkflow.Client,
) (lifecycle.Component, error) {
	workerConfig := process.Config.TemporalWorker
	workerConfig.Name = "operations"
	workerConfig.TaskQueue = operationworkflow.TaskQueue
	worker, err := commonworkflow.NewWorker(client, workerConfig, sdkworker.Options{})
	if err != nil {
		return nil, fmt.Errorf("compose operation Temporal worker: %w", err)
	}

	components, err := platformoperation.NewComponents(database, eventing.NewOutbox())
	if err != nil {
		return nil, fmt.Errorf("compose operation control plane: %w", err)
	}
	registry := platformoperation.NewRegistry()
	ledger := contestdb.NewRatingLedgerRepository(database)
	rerating, err := contestservice.NewRatingReratingWorkflow(
		contestservice.RatingReratingDependencies{
			Repository: ledger, Operations: components.Repository,
			Starter: components.Starter, Transactions: components.Transactions,
			Outbox: eventing.NewOutbox(),
		},
		contestservice.RatingReratingConfig{},
	)
	if err != nil {
		return nil, fmt.Errorf("compose rating rerating operation: %w", err)
	}
	if err := rerating.Register(registry); err != nil {
		return nil, fmt.Errorf("register rating rerating operation: %w", err)
	}
	config := process.Config.Operation
	processor, err := platformoperation.NewRunner(
		components.Repository,
		components.Transactions,
		registry,
		platformoperation.RunnerOptions{
			Owner:         fmt.Sprintf("%s.%s", config.OwnerPrefix, uuid.NewString()),
			LeaseDuration: config.LeaseDuration, BatchTimeout: config.BatchTimeout,
			RetryBaseDelay: config.RetryInitial, RetryMaximumDelay: config.RetryMaximum,
			MaximumAttempts: config.MaximumAttempts,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("compose operation processor: %w", err)
	}
	operationworkflow.Register(worker.SDK(), operationworkflow.Activities{
		Repository: components.Repository,
		Processor:  processor,
	})
	return worker, nil
}

func buildContestLifecycleWorker(
	process *bootstrap.Process,
	database *internalent.EntClient,
	client *commonworkflow.Client,
) (lifecycle.Component, error) {
	workerConfig := process.Config.TemporalWorker
	workerConfig.Name = "contest-lifecycle"
	workerConfig.TaskQueue = contestlifecycle.TaskQueue
	worker, err := commonworkflow.NewWorker(client, workerConfig, sdkworker.Options{})
	if err != nil {
		return nil, fmt.Errorf("compose contest lifecycle Temporal worker: %w", err)
	}

	contestRepository := contestdb.NewContestRepository(database)
	lifecycleRepository, err := contestdb.NewLifecycleRepository(database)
	if err != nil {
		return nil, fmt.Errorf("compose contest lifecycle repository: %w", err)
	}
	lifecycleService, err := contestservice.NewLifecycleCommandService(
		contestservice.LifecycleCommandDependencies{
			Transactions: database.UnitOfWork(),
			Repository:   lifecycleRepository,
			Audit:        audit.NewRepository(),
			Outbox:       eventing.NewOutbox(),
		},
	)
	if err != nil {
		return nil, fmt.Errorf("compose contest lifecycle service: %w", err)
	}
	ledger := contestdb.NewRatingLedgerRepository(database)
	ratingService := contestservice.NewRatingService(
		ledger,
		internalent.NewTxManager(database),
		eventing.NewOutbox(),
	)
	contestlifecycle.Register(worker.SDK(), contestlifecycle.Activities{
		Contests:  contestRepository,
		Lifecycle: lifecycleService,
		Ratings:   ratingService,
	})
	return worker, nil
}

// workerProbeServer gives the worker listener a role-specific lifecycle name.
// This keeps the development-only all role from colliding with the API's
// private probe component while preserving the shared server implementation.
type workerProbeServer struct {
	next *processhealth.ProbeServer
}

func (workerProbeServer) Name() string { return "judge-worker-private-health-server" }

func (server workerProbeServer) Run(ctx context.Context) error {
	if server.next == nil {
		return ErrInvalidWorker
	}
	return server.next.Run(ctx)
}

func (server workerProbeServer) Shutdown(ctx context.Context) error {
	if server.next == nil {
		return ErrInvalidWorker
	}
	return server.next.Shutdown(ctx)
}

// The authoring API and database accept exactly these canonical maxima. A
// smaller worker value would reject valid persisted problems; a larger value
// would make enforcement depend on process-local configuration.
func validateJudgeContentLimits(config configuration.Judge) error {
	if config.MaximumTestInputBytes != judging.MaximumTestInputBytes ||
		config.MaximumOutputBytes != problemcontract.MaximumOutputLimitBytes {
		return fmt.Errorf(
			"%w: content byte limits input=%d output=%d, want input=%d output=%d",
			ErrInvalidWorker,
			config.MaximumTestInputBytes,
			config.MaximumOutputBytes,
			judging.MaximumTestInputBytes,
			problemcontract.MaximumOutputLimitBytes,
		)
	}
	return nil
}

func normalizeJudgeConfig(config configuration.Judge) configuration.Judge {
	// Contestant code never receives network access. An omitted value remains
	// fail-closed instead of becoming SSRF or exfiltration capability.
	config.NetworkDisabled = true
	if config.ContainerMemoryMb <= 0 {
		config.ContainerMemoryMb = problemcontract.MaximumMemoryLimitKilobytes / 1024
	}
	if config.SandboxTmpfsSizeMb <= 0 {
		config.SandboxTmpfsSizeMb = 64
	}
	if config.MaximumTestInputBytes <= 0 {
		config.MaximumTestInputBytes = judging.MaximumTestInputBytes
	}
	if config.MaximumOutputBytes <= 0 {
		config.MaximumOutputBytes = problemcontract.MaximumOutputLimitBytes
	}
	if config.MaximumDiagnosticBytes <= 0 {
		config.MaximumDiagnosticBytes = submissionentity.MaximumJudgeDiagnosticBytes
	}
	if config.WorkerIdentityPrefix == "" {
		config.WorkerIdentityPrefix = "judgify-judge"
	}
	if config.LeaseDuration == 0 {
		config.LeaseDuration = 30 * time.Second
	}
	if config.LeaseHeartbeat == 0 {
		config.LeaseHeartbeat = config.LeaseDuration / 5
	}
	if config.LeaseRetryFloor == 0 {
		config.LeaseRetryFloor = 100 * time.Millisecond
	}
	if config.MaximumAttempts == 0 {
		config.MaximumAttempts = 5
	}
	return config
}
