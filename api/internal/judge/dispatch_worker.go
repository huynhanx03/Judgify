package judge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	commonjson "github.com/huynhanx03/go-common/pkg/encoding/json"
	"github.com/huynhanx03/go-common/pkg/mq/consumer"
	commonjs "github.com/huynhanx03/go-common/pkg/mq/jetstream"
	"github.com/huynhanx03/judgify/internal/platform/correlation"
	logger "github.com/huynhanx03/judgify/internal/platform/logging"
	"github.com/huynhanx03/judgify/internal/ports"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
	entity "github.com/huynhanx03/judgify/internal/submission/domain"
	submissionservice "github.com/huynhanx03/judgify/internal/submission/usecase"
)

const maximumRunDispatchBytes = 4 << 10
const minimumDispatchRetryDelay = 250 * time.Millisecond

var (
	ErrInvalidRunDispatch = errors.New("judge dispatch: invalid message")
	errRunDispatchPending = errors.New("judge dispatch: execution remains pending")
)

type RunDispatchJetStream interface {
	Publish(context.Context, string, consumer.Message) (commonjs.PublishAck, error)
	Consume(
		context.Context,
		commonjs.ConsumerConfig,
		consumer.Handler,
		consumer.DeadLetterHandler,
		...consumer.Middleware,
	) (*commonjs.Consumer, error)
}

type runDispatchRuntime struct {
	client         RunDispatchJetStream
	config         commonjs.ConsumerConfig
	parkingSubject string
	cancel         context.CancelFunc

	mu     sync.Mutex
	active map[uuid.UUID]struct{}
}

func NewJetStreamDurableWorker(
	jobs *submissionservice.JobService,
	scheduler *FairScheduler,
	executor DurableLeaseExecutor,
	config DurableWorkerConfig,
	logger *zap.Logger,
	client RunDispatchJetStream,
	consumerConfig commonjs.ConsumerConfig,
	parkingSubject string,
) (*DurableWorker, error) {
	if client == nil || consumerConfig.Validate() != nil || parkingSubject == "" {
		return nil, ErrDurableWorkerInvalid
	}
	worker, err := NewDurableWorker(jobs, scheduler, executor, config, logger)
	if err != nil {
		return nil, err
	}
	worker.dispatch = &runDispatchRuntime{
		client: client, config: consumerConfig, parkingSubject: parkingSubject,
		active: make(map[uuid.UUID]struct{}, consumerConfig.Workers),
	}
	return worker, nil
}

func (worker *DurableWorker) startDispatchConsumer(ctx context.Context) (*commonjs.Consumer, error) {
	consumerCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	config := worker.dispatch.config
	config.ErrorHandler = func(err error) {
		if err != nil && consumerCtx.Err() == nil {
			logger.FromContext(consumerCtx).Warn("judge JetStream consumer error", zap.Error(err))
		}
	}
	instance, err := worker.dispatch.client.Consume(
		consumerCtx,
		config,
		worker.handleDispatch,
		worker.parkInvalidDispatch,
		consumer.Recovery,
	)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("start judge dispatch consumer: %w", err)
	}
	worker.dispatch.cancel = cancel
	return instance, nil
}

func (worker *DurableWorker) handleDispatch(
	ctx context.Context,
	message consumer.Message,
) (consumer.Outcome, error) {
	ctx = correlation.EnsureContext(consumer.MessageContext(ctx, message))
	var dispatch submissioncontract.RunDispatchRequestedV1
	if err := commonjson.UnmarshalStrictLimit(message.Value, &dispatch, maximumRunDispatchBytes); err != nil {
		return consumer.DeadLetter, errors.Join(ErrInvalidRunDispatch, err)
	}
	if !validRunDispatch(dispatch) {
		return consumer.DeadLetter, ErrInvalidRunDispatch
	}
	if dispatch.CID != "" {
		ctx = correlation.WithContext(ctx, dispatch.CID)
	}
	if !worker.beginDispatch(dispatch.RunID) {
		return consumer.Retry, errRunDispatchPending
	}
	defer worker.endDispatch(dispatch.RunID)

	claimed, err := worker.jobs.ClaimDispatchAndSchedule(ctx, dispatch.RunID)
	if err != nil {
		return worker.retryDispatch(err, worker.dispatch.config.RetryDelay)
	}
	if claimed == 0 {
		return worker.dispatchDisposition(ctx, dispatch.RunID)
	}
	if !worker.waitDispatch(ctx, dispatch.RunID) {
		return consumer.Retry, ctx.Err()
	}
	return worker.dispatchDisposition(ctx, dispatch.RunID)
}

func validRunDispatch(dispatch submissioncontract.RunDispatchRequestedV1) bool {
	return dispatch.SubmissionID != uuid.Nil && dispatch.RunNumber > 0 &&
		dispatch.RunID != uuid.Nil &&
		(dispatch.Lane == "contest" || dispatch.Lane == "regular" || dispatch.Lane == "maintenance") &&
		dispatch.QueuedAt != "" && strings.TrimSpace(dispatch.CID) == dispatch.CID
}

func (worker *DurableWorker) dispatchDisposition(
	ctx context.Context,
	runID uuid.UUID,
) (consumer.Outcome, error) {
	state, availableAt, err := worker.jobs.DispatchStatus(ctx, runID)
	if err != nil {
		if errors.Is(err, ports.ErrClaimDenied) {
			return consumer.DeadLetter, errors.Join(ErrInvalidRunDispatch, err)
		}
		return consumer.Retry, err
	}
	switch state {
	case entity.DispatchDone, entity.DispatchCancelled, entity.DispatchDead:
		return consumer.Success, nil
	case entity.DispatchReady, entity.DispatchRetryWait, entity.DispatchLeased:
		if delay := time.Until(availableAt); !availableAt.IsZero() && delay > 0 {
			return worker.retryDispatch(errRunDispatchPending, delay)
		}
		return worker.retryDispatch(errRunDispatchPending, worker.dispatch.config.RetryDelay)
	default:
		return consumer.DeadLetter, ErrInvalidRunDispatch
	}
}

func (worker *DurableWorker) retryDispatch(err error, delay time.Duration) (consumer.Outcome, error) {
	if delay < minimumDispatchRetryDelay {
		delay = minimumDispatchRetryDelay
	}
	return consumer.Retry, consumer.RetryIn(err, delay)
}

func (worker *DurableWorker) beginDispatch(runID uuid.UUID) bool {
	worker.dispatch.mu.Lock()
	defer worker.dispatch.mu.Unlock()
	if _, exists := worker.dispatch.active[runID]; exists {
		return false
	}
	worker.dispatch.active[runID] = struct{}{}
	return true
}

func (worker *DurableWorker) endDispatch(runID uuid.UUID) {
	worker.dispatch.mu.Lock()
	delete(worker.dispatch.active, runID)
	worker.dispatch.mu.Unlock()
}

func (worker *DurableWorker) waitDispatch(ctx context.Context, runID uuid.UUID) bool {
	for {
		state, _, err := worker.jobs.DispatchStatus(ctx, runID)
		if err == nil && state != entity.DispatchLeased {
			return true
		}
		timer := time.NewTimer(worker.config.LeaseHeartbeatInterval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return false
		case <-timer.C:
		}
	}
}

func (worker *DurableWorker) parkInvalidDispatch(
	ctx context.Context,
	message consumer.Message,
	cause error,
) error {
	if message.ID == "" || cause == nil {
		return ErrInvalidRunDispatch
	}
	digest := sha256.Sum256([]byte("judgify/judge-dispatch/parking/v1\x00" + message.ID))
	parked := consumer.Message{
		ID: hex.EncodeToString(digest[:]), Topic: worker.dispatch.parkingSubject,
		Value:   message.Value,
		Headers: []consumer.Header{{Key: "dead-letter-original-id", Value: []byte(message.ID)}},
	}
	for _, header := range message.Headers {
		if strings.EqualFold(header.Key, logger.RequestIDHeader) ||
			strings.EqualFold(header.Key, "go-common.correlation-id") {
			parked.Headers = append(parked.Headers, header)
		}
	}
	if _, err := worker.dispatch.client.Publish(ctx, worker.dispatch.parkingSubject, parked); err != nil {
		return fmt.Errorf("publish invalid judge dispatch to parking stream: %w", err)
	}
	logger.FromContext(ctx).Error(
		"invalid judge dispatch parked",
		zap.String("message_id", message.ID), zap.String("failure_type", fmt.Sprintf("%T", cause)),
	)
	return nil
}
