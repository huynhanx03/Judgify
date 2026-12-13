package worker

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/huynhanx03/go-common/pkg/algorithm"
	commonoutbox "github.com/huynhanx03/go-common/pkg/mq/outbox"
	jetstreamoutbox "github.com/huynhanx03/go-common/pkg/mq/outbox/jetstream"
	"github.com/huynhanx03/judgify/internal/cultivation/adapters/driven/db"
	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	"github.com/huynhanx03/judgify/internal/infrastructure/natsjs"
	"github.com/huynhanx03/judgify/internal/judge"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	commonlogger "github.com/huynhanx03/judgify/internal/platform/logging"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
)

var ErrRewardDeliveryUnavailable = errors.New("solve reward delivery: unavailable")

// rewardDelivery relays the PostgreSQL outbox into JetStream and applies the
// solve-reward projection from the durable event stream. The process-wide NATS
// client is borrowed; this component stops its consumers before client shutdown.
type rewardDelivery struct {
	natsConfig   configuration.NATS
	outboxConfig configuration.Outbox
	database     *internalent.EntClient
	client       judge.SolveRewardJetStream
	logger       *zap.Logger

	mu       sync.Mutex
	started  bool
	stopped  bool
	cancel   context.CancelFunc
	done     chan struct{}
	doneOnce sync.Once

	relay     *commonoutbox.Relay
	relayLive bool
	worker    *judge.SolveRewardWorker
}

func newRewardDelivery(
	natsConfig configuration.NATS,
	outboxConfig configuration.Outbox,
	database *internalent.EntClient,
	client judge.SolveRewardJetStream,
	baseLogger *zap.Logger,
) (*rewardDelivery, error) {
	if !validRewardDeliveryConfig(natsConfig, outboxConfig) ||
		database == nil || database.Client() == nil || client == nil || baseLogger == nil {
		return nil, ErrInvalidWorker
	}
	return &rewardDelivery{
		natsConfig: natsConfig, outboxConfig: outboxConfig,
		database: database, client: client, logger: baseLogger, done: make(chan struct{}),
	}, nil
}

func (*rewardDelivery) Name() string { return "solve-reward-delivery" }

func (delivery *rewardDelivery) Run(ctx context.Context) error {
	if delivery == nil || ctx == nil {
		return ErrInvalidWorker
	}
	delivery.mu.Lock()
	if delivery.started || delivery.stopped {
		delivery.mu.Unlock()
		return ErrInvalidWorker
	}
	runCtx, cancel := context.WithCancel(commonlogger.WithContext(ctx, delivery.logger))
	delivery.started, delivery.cancel = true, cancel
	delivery.mu.Unlock()
	defer delivery.finish()
	defer cancel()

	if err := delivery.initialize(runCtx); err != nil {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		return errors.Join(err, delivery.shutdownOwned(cleanupCtx))
	}

	delivery.mu.Lock()
	relay := delivery.relay
	delivery.mu.Unlock()
	if relay == nil {
		return errors.Join(ErrRewardDeliveryUnavailable, delivery.shutdownOwned(context.Background()))
	}
	delivery.mu.Lock()
	delivery.relayLive = true
	delivery.mu.Unlock()
	runErr := relay.Run(runCtx)
	delivery.mu.Lock()
	delivery.relayLive = false
	delivery.mu.Unlock()
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cleanupCancel()
	cleanupErr := delivery.shutdownOwned(cleanupCtx)
	if ctx.Err() != nil || runCtx.Err() != nil {
		return cleanupErr
	}
	if runErr == nil {
		runErr = errors.New("solve reward relay stopped unexpectedly")
	}
	return errors.Join(runErr, cleanupErr)
}

func (delivery *rewardDelivery) initialize(ctx context.Context) error {
	if ctx == nil {
		return ErrInvalidWorker
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	projector, err := db.NewSolveRewardProjector(delivery.database)
	if err != nil {
		return fmt.Errorf("compose solve reward projector: %w", err)
	}
	store, err := eventing.NewStore(delivery.database.Client())
	if err != nil {
		return fmt.Errorf("compose solve reward outbox store: %w", err)
	}
	publisher, err := jetstreamoutbox.NewPublisher(delivery.client, map[string]string{
		submissioncontract.EventProblemSolveStatusChangedV1: natsjs.EventSubject(
			submissioncontract.EventProblemSolveStatusChangedV1,
		),
		submissioncontract.EventRunDispatchRequestedV1: natsjs.JobDispatchSubject(),
	})
	if err != nil {
		return fmt.Errorf("compose solve reward JetStream publisher: %w", err)
	}
	relay, err := commonoutbox.New(
		commonlogger.Wrap(delivery.logger), store, publisher, nil,
		rewardDeliveryRelayOptions(delivery.outboxConfig),
	)
	if err != nil {
		return fmt.Errorf("compose solve reward outbox relay: %w", err)
	}
	worker, err := judge.NewSolveRewardWorker(
		delivery.client,
		natsjs.PullConfig(delivery.natsConfig.Events),
		delivery.natsConfig.Parking.Subject,
		projector,
		projector,
		delivery.logger.Named("consumer"),
		judge.SolveRewardWorkerOptions{
			ReconcileInterval:   delivery.outboxConfig.ReconcileInterval,
			ReconcileBatch:      delivery.outboxConfig.ReconcileBatch,
			MaxReconcileBatches: delivery.outboxConfig.MaxReconcileBatches,
		},
	)
	if err != nil {
		return fmt.Errorf("compose solve reward worker: %w", err)
	}
	delivery.mu.Lock()
	delivery.relay, delivery.worker = relay, worker
	delivery.mu.Unlock()

	// Reconcile first, then bind the durable consumer, then begin publishing the
	// corresponding PostgreSQL outbox events.
	if err := worker.Start(context.WithoutCancel(ctx)); err != nil {
		return err
	}
	return nil
}

func (delivery *rewardDelivery) Shutdown(ctx context.Context) error {
	if delivery == nil || ctx == nil {
		return ErrInvalidWorker
	}
	delivery.mu.Lock()
	started, cancel := delivery.started, delivery.cancel
	delivery.stopped = true
	delivery.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if !started {
		delivery.finish()
		return nil
	}
	shutdownErr := delivery.shutdownOwned(ctx)
	select {
	case <-delivery.done:
		return shutdownErr
	case <-ctx.Done():
		return errors.Join(shutdownErr, ctx.Err())
	}
}

func (delivery *rewardDelivery) shutdownOwned(ctx context.Context) error {
	if delivery == nil || ctx == nil {
		return ErrInvalidWorker
	}
	delivery.mu.Lock()
	relay, worker := delivery.relay, delivery.worker
	delivery.mu.Unlock()
	var failures []error
	if relay != nil {
		failures = append(failures, relay.Shutdown(ctx))
	}
	if worker != nil {
		failures = append(failures, worker.Shutdown(ctx))
	}
	return errors.Join(failures...)
}

func (delivery *rewardDelivery) Check(ctx context.Context) error {
	if delivery == nil || ctx == nil {
		return ErrRewardDeliveryUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	delivery.mu.Lock()
	started, stopped := delivery.started, delivery.stopped
	worker, relayLive := delivery.worker, delivery.relayLive
	delivery.mu.Unlock()
	if !started || stopped || !relayLive || worker == nil {
		return ErrRewardDeliveryUnavailable
	}
	if err := delivery.client.Check(ctx); err != nil {
		return errors.Join(ErrRewardDeliveryUnavailable, err)
	}
	return worker.Check(ctx)
}

func rewardDeliveryRelayOptions(config configuration.Outbox) commonoutbox.Options {
	hostname, err := os.Hostname()
	if err != nil || !safeRewardOwnerToken(hostname, 63) {
		hostname = "unknown-host"
	}
	backoff := algorithm.NewJitterBackoff(algorithm.NewExponentialBackoff(
		config.RetryInitial, config.RetryMaximum, config.RetryMultiplier,
	))
	return commonoutbox.Options{
		Name:        "worker-event-outbox",
		Owner:       fmt.Sprintf("%s:%s:%d:worker-events", config.OwnerPrefix, hostname, os.Getpid()),
		Concurrency: 1, ClaimLimit: 1, MaxMessageBytes: config.MaxMessageBytes,
		Destinations: []string{
			submissioncontract.EventProblemSolveStatusChangedV1,
			submissioncontract.EventRunDispatchRequestedV1,
		},
		MaxAttempts: config.MaxAttempts, LeaseDuration: config.LeaseDuration,
		PublishTimeout: config.PublishTimeout, StoreTimeout: config.StoreTimeout,
		FinalizeTimeout: config.FinalizeTimeout, PollInterval: config.PollInterval,
		Backoff: commonoutbox.BackoffFunc(func(attempt uint32) time.Duration {
			return backoff.Delay(int(attempt))
		}),
	}
}

func validRewardDeliveryConfig(natsConfig configuration.NATS, outbox configuration.Outbox) bool {
	return validNATSConsumerConfig(natsConfig.Events) &&
		natsConfig.Events.Subject == natsjs.EventSubject(submissioncontract.EventProblemSolveStatusChangedV1) &&
		natsConfig.Parking.Stream != "" && natsConfig.Parking.Subject != "" &&
		safeRewardOwnerPrefix(outbox.OwnerPrefix, 128) &&
		outbox.MaxMessageBytes > 0 && outbox.MaxMessageBytes <= 4<<20 &&
		outbox.MaxAttempts > 0 && outbox.MaxAttempts <= 100 &&
		outbox.LeaseDuration > 0 && outbox.PublishTimeout > 0 &&
		outbox.StoreTimeout > 0 && outbox.FinalizeTimeout > 0 &&
		outbox.PublishTimeout < outbox.LeaseDuration &&
		outbox.StoreTimeout < outbox.LeaseDuration &&
		outbox.FinalizeTimeout < outbox.LeaseDuration &&
		outbox.StoreTimeout+outbox.PublishTimeout+outbox.FinalizeTimeout < outbox.LeaseDuration &&
		outbox.PollInterval > 0 && outbox.RetryInitial > 0 &&
		outbox.RetryMaximum >= outbox.RetryInitial && outbox.RetryMultiplier > 1 &&
		!math.IsNaN(outbox.RetryMultiplier) && !math.IsInf(outbox.RetryMultiplier, 0) &&
		outbox.ReconcileInterval > 0 && outbox.ReconcileBatch > 0 &&
		outbox.ReconcileBatch <= 4096 && outbox.MaxReconcileBatches > 0 &&
		outbox.MaxReconcileBatches <= 1024
}

func validNATSConsumerConfig(config configuration.NATSConsumer) bool {
	return config.Stream != "" && config.Subject != "" && config.Durable != "" &&
		config.Workers > 0 && config.QueueCapacity >= config.BatchSize &&
		config.BatchSize > 0 && config.MaxBytes > 0 && config.FetchWait > 0 && config.BatchWait >= 0 &&
		config.AckWait > config.ProgressInterval && config.RetryDelay >= 0 &&
		config.ProgressInterval > 0
}

func safeRewardOwnerPrefix(value string, maximum int) bool {
	if value == "" || len(value) > maximum {
		return false
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == '.' || character == '_' ||
			character == '-' || character == ':' {
			continue
		}
		return false
	}
	return value != "." && value != ".."
}

func safeRewardOwnerToken(value string, maximum int) bool {
	if value == "" || len(value) > maximum {
		return false
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == '.' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return value != "." && value != ".."
}

func (delivery *rewardDelivery) finish() {
	delivery.doneOnce.Do(func() { close(delivery.done) })
}
