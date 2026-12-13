package worker

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	commonconsumer "github.com/huynhanx03/go-common/pkg/mq/consumer"
	commonjs "github.com/huynhanx03/go-common/pkg/mq/jetstream"
	"go.uber.org/zap"

	"github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	"github.com/huynhanx03/judgify/internal/infrastructure/natsjs"
	submissioncontract "github.com/huynhanx03/judgify/internal/submission/contract"
)

func TestRewardDeliveryRelayRoutesSolveAndRunDispatchInSourceOrder(t *testing.T) {
	config := validRewardOutboxConfig()
	options := rewardDeliveryRelayOptions(config)
	want := []string{
		submissioncontract.EventProblemSolveStatusChangedV1,
		submissioncontract.EventRunDispatchRequestedV1,
	}
	if !slices.Equal(options.Destinations, want) {
		t.Fatalf("relay destinations = %v, want %v", options.Destinations, want)
	}
	if options.Concurrency != 1 || options.ClaimLimit != 1 {
		t.Fatalf(
			"reward relay ordering policy = concurrency %d, claim %d; want 1, 1",
			options.Concurrency,
			options.ClaimLimit,
		)
	}
	if options.MaxAttempts != config.MaxAttempts ||
		options.MaxMessageBytes != config.MaxMessageBytes {
		t.Fatalf("reward relay did not preserve bounded outbox policy: %+v", options)
	}
}

func TestRewardDeliveryCompositionIsInertUntilRun(t *testing.T) {
	natsConfig := configuration.NATS{
		Events: configuration.NATSConsumer{
			Stream: "JUDGIFY_EVENTS", Subject: natsjs.EventSubject(submissioncontract.EventProblemSolveStatusChangedV1), Durable: "solve-reward-projector",
			Workers: 2, QueueCapacity: 4, BatchSize: 2, MaxBytes: 1 << 20,
			FetchWait: time.Second, AckWait: time.Minute,
			RetryDelay: time.Second, ProgressInterval: 10 * time.Second,
		},
		Parking: configuration.NATSParking{Stream: "JUDGIFY_PARKING", Subject: "judgify.parking.events"},
	}
	database := ent.WrapClient(generate.NewClient(), zap.NewNop())
	runtime, err := newRewardDelivery(
		natsConfig,
		validRewardOutboxConfig(),
		database,
		new(fakeSolveRewardJetStream),
		zap.NewNop(),
	)
	if err != nil {
		t.Fatalf("newRewardDelivery() error = %v", err)
	}
	if runtime.started || runtime.relay != nil || runtime.worker != nil {
		t.Fatal("reward delivery initialized runtime components before Run")
	}
	if err := runtime.Check(context.Background()); !errors.Is(
		err,
		ErrRewardDeliveryUnavailable,
	) {
		t.Fatalf("Check() before Run = %v, want unavailable", err)
	}
	if err := runtime.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() before Run error = %v", err)
	}
}

type fakeSolveRewardJetStream struct{}

func (*fakeSolveRewardJetStream) Check(context.Context) error { return nil }

func (*fakeSolveRewardJetStream) Publish(
	context.Context,
	string,
	commonconsumer.Message,
) (commonjs.PublishAck, error) {
	return commonjs.PublishAck{}, nil
}

func (*fakeSolveRewardJetStream) Consume(
	context.Context,
	commonjs.ConsumerConfig,
	commonconsumer.Handler,
	commonconsumer.DeadLetterHandler,
	...commonconsumer.Middleware,
) (*commonjs.Consumer, error) {
	return nil, errors.New("unexpected consume")
}

func validRewardOutboxConfig() configuration.Outbox {
	return configuration.Outbox{
		Name:                "integration-outbox",
		OwnerPrefix:         "judgify-test",
		Concurrency:         4,
		ClaimLimit:          4,
		MaxMessageBytes:     256 << 10,
		MaxAttempts:         20,
		LeaseDuration:       30 * time.Second,
		PublishTimeout:      5 * time.Second,
		StoreTimeout:        3 * time.Second,
		FinalizeTimeout:     3 * time.Second,
		PollInterval:        250 * time.Millisecond,
		RetryInitial:        250 * time.Millisecond,
		RetryMaximum:        30 * time.Second,
		RetryMultiplier:     2,
		ReconcileInterval:   30 * time.Second,
		ReconcileBatch:      256,
		MaxReconcileBatches: 32,
	}
}
