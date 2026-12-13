package judge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	commonjson "github.com/huynhanx03/go-common/pkg/encoding/json"
	"github.com/huynhanx03/go-common/pkg/mq/consumer"
	commoninbox "github.com/huynhanx03/go-common/pkg/mq/inbox"
	commonjs "github.com/huynhanx03/go-common/pkg/mq/jetstream"
	"github.com/huynhanx03/judgify/internal/platform/correlation"
	logger "github.com/huynhanx03/judgify/internal/platform/logging"
	"github.com/huynhanx03/judgify/internal/ports"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	"github.com/huynhanx03/judgify/internal/tenantctx"
)

const maximumSolveRewardEventBytes = 256 << 10

const (
	solveRewardInboxName      = "solve-reward-projector"
	solveRewardInboxRetention = 30 * 24 * time.Hour
)

var ErrSolveRewardReconciliationIncomplete = errors.New(
	"solve reward worker: reconciliation budget exhausted",
)

type SolveRewardJetStream interface {
	Check(context.Context) error
	Publish(context.Context, string, consumer.Message) (commonjs.PublishAck, error)
	Consume(
		context.Context,
		commonjs.ConsumerConfig,
		consumer.Handler,
		consumer.DeadLetterHandler,
		...consumer.Middleware,
	) (*commonjs.Consumer, error)
}

type SolveRewardWorkerOptions struct {
	ReconcileInterval   time.Duration
	ReconcileBatch      int
	MaxReconcileBatches int
}

type solveRewardInboxPruner interface {
	PruneSolveRewardInbox(context.Context, string, time.Time, int) (int64, error)
}

// SolveRewardWorker applies durable event deliveries and reconciles the same
// projection from PostgreSQL history. JetStream only owns event delivery.
type SolveRewardWorker struct {
	client         SolveRewardJetStream
	consumer       *commonjs.Consumer
	consumerCfg    commonjs.ConsumerConfig
	parkingSubject string
	projector      ports.SolveRewardProjector
	inbox          *commoninbox.Processor
	inboxPruner    solveRewardInboxPruner
	logger         *zap.Logger
	options        SolveRewardWorkerOptions

	mu       sync.Mutex
	started  bool
	live     bool
	stopped  bool
	runCtx   context.Context
	cancel   context.CancelFunc
	stopOnce sync.Once
	doneOnce sync.Once
	workers  sync.WaitGroup
	done     chan struct{}
}

func NewSolveRewardWorker(
	client SolveRewardJetStream,
	consumerConfig commonjs.ConsumerConfig,
	parkingSubject string,
	projector ports.SolveRewardProjector,
	inboxStore commoninbox.Store,
	logger *zap.Logger,
	options SolveRewardWorkerOptions,
) (*SolveRewardWorker, error) {
	if client == nil || consumerConfig.Validate() != nil ||
		parkingSubject == "" || isNilSolveRewardProjector(projector) || inboxStore == nil || logger == nil ||
		options.ReconcileInterval <= 0 || options.ReconcileInterval > 24*time.Hour ||
		options.ReconcileBatch <= 0 || options.ReconcileBatch > 4096 ||
		options.MaxReconcileBatches <= 0 || options.MaxReconcileBatches > 1024 {
		return nil, errors.New("solve reward worker: invalid dependencies")
	}
	inboxProcessor, err := commoninbox.New(inboxStore, solveRewardInboxName)
	if err != nil {
		return nil, fmt.Errorf("configure solve reward inbox: %w", err)
	}
	inboxPruner, ok := inboxStore.(solveRewardInboxPruner)
	if !ok {
		return nil, errors.New("solve reward worker: inbox store does not support receipt retention")
	}
	if consumerConfig.OrderingKey == nil {
		consumerConfig.OrderingKey = solveRewardOrderingKey
	}
	return &SolveRewardWorker{
		client: client, consumerCfg: consumerConfig, parkingSubject: parkingSubject,
		projector: projector, inbox: inboxProcessor, inboxPruner: inboxPruner, logger: logger,
		options: options, done: make(chan struct{}),
	}, nil
}

func (worker *SolveRewardWorker) Start(ctx context.Context) error {
	if worker == nil || ctx == nil {
		return errors.New("solve reward worker: invalid start")
	}
	worker.mu.Lock()
	if worker.started || worker.stopped {
		worker.mu.Unlock()
		return errors.New("solve reward worker: already started")
	}
	runCtx, cancel := context.WithCancel(logger.WithContext(ctx, worker.logger))
	worker.started, worker.runCtx, worker.cancel = true, runCtx, cancel
	worker.mu.Unlock()

	processed, err := reconcileSolveRewards(runCtx, worker.projector, worker.options)
	if err != nil {
		cancel()
		worker.mu.Lock()
		worker.stopped = true
		worker.mu.Unlock()
		worker.finish()
		return fmt.Errorf("startup solve reward reconciliation: %w", err)
	}
	logger.FromContext(runCtx).Info(
		"startup solve reward reconciliation converged",
		zap.Int("event_count", processed),
	)

	worker.mu.Lock()
	stopped := worker.stopped || runCtx.Err() != nil
	worker.mu.Unlock()
	if stopped {
		cancel()
		worker.finish()
		return errors.Join(errors.New("solve reward worker: stopped during startup"), runCtx.Err())
	}

	consumerConfig := worker.consumerCfg
	consumerConfig.ErrorHandler = func(err error) {
		if err != nil && runCtx.Err() == nil {
			logger.FromContext(runCtx).Warn("solve reward JetStream consumer error", zap.Error(err))
		}
	}
	instance, err := worker.client.Consume(
		runCtx,
		consumerConfig,
		consumer.Chain(worker.handle, worker.inbox.Middleware()),
		worker.deadLetter,
		consumer.Recovery,
	)
	if err != nil {
		cancel()
		worker.mu.Lock()
		worker.stopped = true
		worker.mu.Unlock()
		worker.finish()
		return fmt.Errorf("start solve reward JetStream consumer: %w", err)
	}

	worker.mu.Lock()
	if worker.stopped || runCtx.Err() != nil {
		worker.mu.Unlock()
		_ = instance.Shutdown(context.Background())
		cancel()
		worker.finish()
		return errors.Join(errors.New("solve reward worker: stopped during startup"), runCtx.Err())
	}
	worker.consumer, worker.live = instance, true
	worker.mu.Unlock()

	worker.workers.Add(1)
	go worker.runReconciliationLoop(runCtx)
	go func() {
		worker.workers.Wait()
		worker.finish()
	}()
	return nil
}

func solveRewardOrderingKey(message consumer.Message) string {
	var event submissioncontract.ProblemSolveStatusChangedV1
	if commonjson.UnmarshalStrictLimit(message.Value, &event, maximumSolveRewardEventBytes) != nil {
		return message.ID
	}
	return event.SolveID.String()
}

func (worker *SolveRewardWorker) handle(
	ctx context.Context,
	message consumer.Message,
) (consumer.Outcome, error) {
	ctx = correlation.EnsureContext(consumer.MessageContext(ctx, message))
	var event submissioncontract.ProblemSolveStatusChangedV1
	if err := commonjson.UnmarshalStrictLimit(message.Value, &event, maximumSolveRewardEventBytes); err != nil {
		logger.FromContext(ctx).Error(
			"invalid solve reward payload",
			zap.Error(err), zap.String("message_id", message.ID),
			zap.Int("payload_bytes", len(message.Value)),
		)
		return consumer.DeadLetter, err
	}
	if event.CorrelationID != "" {
		ctx = correlation.WithContext(ctx, event.CorrelationID)
	}
	if err := worker.apply(ctx, event); err != nil {
		if ports.IsPermanentSolveReward(err) {
			return consumer.DeadLetter, err
		}
		return consumer.Retry, err
	}
	return consumer.Success, nil
}

func (worker *SolveRewardWorker) deadLetter(
	ctx context.Context,
	message consumer.Message,
	cause error,
) error {
	if ctx == nil || message.ID == "" || cause == nil {
		return errors.New("solve reward dead letter: invalid message")
	}
	digest := sha256.Sum256([]byte("judgify/solve-reward/parking/v1\x00" + message.ID))
	parked := consumer.Message{
		ID: hex.EncodeToString(digest[:]), Topic: worker.parkingSubject,
		Key: message.Key, Value: message.Value,
		Headers: []consumer.Header{{Key: "dead-letter-original-id", Value: []byte(message.ID)}},
	}
	for _, header := range message.Headers {
		if strings.EqualFold(header.Key, logger.RequestIDHeader) ||
			strings.EqualFold(header.Key, "go-common.correlation-id") {
			parked.Headers = append(parked.Headers, consumer.Header{Key: header.Key, Value: header.Value})
		}
	}
	if _, err := worker.client.Publish(ctx, worker.parkingSubject, parked); err != nil {
		return fmt.Errorf("publish solve reward to parking stream: %w", err)
	}
	logger.FromContext(ctx).Warn(
		"solve reward delivery parked",
		zap.String("message_id", message.ID),
		zap.String("failure_type", fmt.Sprintf("%T", cause)),
	)
	return nil
}

func (worker *SolveRewardWorker) runReconciliationLoop(ctx context.Context) {
	defer worker.workers.Done()
	ticker := time.NewTicker(worker.options.ReconcileInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			worker.reconcile(ctx)
		}
	}
}

func (worker *SolveRewardWorker) reconcile(ctx context.Context) {
	total, err := reconcileSolveRewards(ctx, worker.projector, worker.options)
	if err != nil {
		fields := []zap.Field{zap.Error(err), zap.Int("processed_count", total)}
		if ports.IsPermanentSolveReward(err) {
			logger.FromContext(ctx).Error("solve reward reconciliation rejected corrupt evidence", fields...)
		} else if ctx.Err() == nil {
			logger.FromContext(ctx).Warn("solve reward reconciliation failed", fields...)
		}
		return
	}
	if total > 0 {
		logger.FromContext(ctx).Info("solve reward reconciliation applied", zap.Int("event_count", total))
	} else {
		logger.FromContext(ctx).Debug("solve reward reconciliation found no applicable events")
	}
	worker.pruneInbox(ctx)
}

func (worker *SolveRewardWorker) pruneInbox(ctx context.Context) {
	deleted, err := worker.inboxPruner.PruneSolveRewardInbox(
		ctx, solveRewardInboxName, time.Now().UTC().Add(-solveRewardInboxRetention),
		worker.options.ReconcileBatch,
	)
	if err != nil {
		if ctx.Err() == nil {
			logger.FromContext(ctx).Warn("solve reward inbox retention failed", zap.Error(err))
		}
		return
	}
	if deleted > 0 {
		logger.FromContext(ctx).Info("solve reward inbox receipts pruned", zap.Int64("receipt_count", deleted))
	}
}

func reconcileSolveRewards(
	ctx context.Context,
	projector ports.SolveRewardProjector,
	options SolveRewardWorkerOptions,
) (int, error) {
	if ctx == nil || isNilSolveRewardProjector(projector) ||
		options.ReconcileBatch <= 0 || options.MaxReconcileBatches <= 0 {
		return 0, errors.New("solve reward worker: invalid reconciliation")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	total := 0
	for batch := 0; batch < options.MaxReconcileBatches; batch++ {
		processed, err := projector.ReconcileSolveRewards(ctx, options.ReconcileBatch)
		if err != nil {
			return total, err
		}
		if processed < 0 || processed > options.ReconcileBatch {
			return total, errors.New("solve reward worker: projector violated reconciliation contract")
		}
		total += processed
		if processed < options.ReconcileBatch {
			return total, nil
		}
	}
	return total, ErrSolveRewardReconciliationIncomplete
}

func isNilSolveRewardProjector(projector ports.SolveRewardProjector) bool {
	if projector == nil {
		return true
	}
	value := reflect.ValueOf(projector)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map,
		reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func (worker *SolveRewardWorker) apply(
	ctx context.Context,
	event submissioncontract.ProblemSolveStatusChangedV1,
) error {
	if event.CorrelationID != "" {
		ctx = correlation.WithContext(ctx, event.CorrelationID)
	}
	ctx = correlation.EnsureContext(ctx)
	scope, scopeErr := tenantctx.Tenant(event.TenantID)
	if scopeErr != nil {
		return ports.PermanentSolveReward(scopeErr)
	}
	ctx = tenantctx.WithContext(ctx, scope)
	ctx = logger.WithFields(ctx,
		logger.String("event_id", event.EventID.String()),
		logger.String("solve_id", event.SolveID.String()),
		logger.String("event_id", event.EventID.String()),
	)
	result, err := worker.projector.ApplySolveChange(ctx, event)
	if err != nil {
		fields := []zap.Field{
			zap.Error(err), zap.Int64("aggregate_version", event.To.Version),
			zap.Bool("permanent", ports.IsPermanentSolveReward(err)),
		}
		logger.FromContext(ctx).Error("solve reward projection failed", fields...)
		return err
	}
	fields := []zap.Field{
		zap.String("outcome", string(result.Outcome)),
		zap.Bool("change_applied", result.ChangeApplied),
		zap.Int64("aggregate_version", event.To.Version),
		zap.Int64("experience_delta", result.TotalExperienceDelta),
		zap.Int("element_delta_count", result.ElementDeltaCount),
	}
	if result.Outcome == ports.SolveRewardGapDeferred {
		logger.FromContext(ctx).Warn("solve reward change deferred for reconciliation", fields...)
	} else {
		logger.FromContext(ctx).Debug("solve reward change processed", fields...)
	}
	return nil
}

func (worker *SolveRewardWorker) Shutdown(ctx context.Context) error {
	if worker == nil || ctx == nil {
		return errors.New("solve reward worker: invalid shutdown")
	}
	worker.stopOnce.Do(func() {
		worker.mu.Lock()
		worker.stopped = true
		worker.mu.Unlock()
	})
	worker.mu.Lock()
	instance, cancel, started := worker.consumer, worker.cancel, worker.started
	worker.mu.Unlock()
	var shutdownErr error
	if instance != nil {
		shutdownErr = instance.Shutdown(ctx)
	}
	if cancel != nil {
		cancel()
	}
	if !started || instance == nil && !worker.live {
		worker.finish()
	}
	select {
	case <-worker.done:
		return shutdownErr
	case <-ctx.Done():
		return errors.Join(shutdownErr, ctx.Err())
	}
}

func (worker *SolveRewardWorker) Check(ctx context.Context) error {
	if worker == nil || ctx == nil {
		return errors.New("solve reward worker: unavailable")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	worker.mu.Lock()
	started, live, stopped, runCtx, instance :=
		worker.started, worker.live, worker.stopped, worker.runCtx, worker.consumer
	worker.mu.Unlock()
	if !started || !live || stopped || runCtx == nil || runCtx.Err() != nil || instance == nil {
		return errors.New("solve reward worker: unavailable")
	}
	return worker.client.Check(ctx)
}

func (worker *SolveRewardWorker) finish() {
	worker.doneOnce.Do(func() { close(worker.done) })
}
