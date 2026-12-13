package observability

import (
	"context"
	"errors"

	commonmetrics "github.com/huynhanx03/go-common/pkg/common/observability"
	commonjs "github.com/huynhanx03/go-common/pkg/mq/jetstream"
)

type JetStreamConsumerStatsSource interface {
	ConsumerStats(context.Context, string, string) (commonjs.ConsumerStats, error)
}

type JetStreamStreamStatsSource interface {
	StreamStats(context.Context, string) (commonjs.StreamStats, error)
}

type JetStreamConsumer struct {
	Name    string
	Stream  string
	Durable string
}

type JetStreamStream struct {
	Name   string
	Stream string
}

type jetStreamConsumerCollector struct {
	metrics   *Metrics
	source    JetStreamConsumerStatsSource
	consumers []JetStreamConsumer
}

func (metrics *Metrics) RegisterJetStreamConsumerCollector(
	source JetStreamConsumerStatsSource,
	consumers ...JetStreamConsumer,
) error {
	if metrics == nil || source == nil || len(consumers) == 0 || len(consumers) > 2 {
		return ErrInvalidMetrics
	}
	seen := make(map[string]struct{}, len(consumers))
	for _, consumer := range consumers {
		if consumer.Stream == "" || consumer.Durable == "" ||
			(consumer.Name != "judge_dispatch" && consumer.Name != "solve_reward") {
			return ErrInvalidMetrics
		}
		if _, duplicate := seen[consumer.Name]; duplicate {
			return ErrInvalidMetrics
		}
		seen[consumer.Name] = struct{}{}
	}
	return metrics.RegisterCollector("jetstream-consumers", &jetStreamConsumerCollector{
		metrics: metrics, source: source, consumers: append([]JetStreamConsumer(nil), consumers...),
	})
}

func (collector *jetStreamConsumerCollector) Collect(ctx context.Context) error {
	if collector == nil || collector.metrics == nil || collector.source == nil || ctx == nil {
		return ErrInvalidMetrics
	}
	var failures []error
	for _, consumer := range collector.consumers {
		stats, err := collector.source.ConsumerStats(ctx, consumer.Stream, consumer.Durable)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		labels := func(state string) commonmetrics.Labels {
			return commonmetrics.Labels{"consumer": consumer.Name, "state": state}
		}
		failures = appendMetricError(failures, collector.metrics.Set(
			ctx, MetricJetStreamConsumerMessages, float64(stats.Pending), labels("pending"),
		))
		failures = appendMetricError(failures, collector.metrics.Set(
			ctx, MetricJetStreamConsumerMessages, float64(stats.AckPending), labels("ack_pending"),
		))
		failures = appendMetricError(failures, collector.metrics.Set(
			ctx, MetricJetStreamConsumerMessages, float64(stats.Redelivered), labels("redelivered"),
		))
	}
	return errors.Join(failures...)
}

type jetStreamStreamCollector struct {
	metrics *Metrics
	source  JetStreamStreamStatsSource
	stream  JetStreamStream
}

func (metrics *Metrics) RegisterJetStreamStreamCollector(
	source JetStreamStreamStatsSource,
	stream JetStreamStream,
) error {
	if metrics == nil || source == nil || stream.Name != "parking" || stream.Stream == "" {
		return ErrInvalidMetrics
	}
	return metrics.RegisterCollector("jetstream-streams", &jetStreamStreamCollector{
		metrics: metrics, source: source, stream: stream,
	})
}

func (collector *jetStreamStreamCollector) Collect(ctx context.Context) error {
	if collector == nil || collector.metrics == nil || collector.source == nil || ctx == nil {
		return ErrInvalidMetrics
	}
	stats, err := collector.source.StreamStats(ctx, collector.stream.Stream)
	if err != nil {
		return err
	}
	labels := func(kind string) commonmetrics.Labels {
		return commonmetrics.Labels{"stream": collector.stream.Name, "kind": kind}
	}
	return errors.Join(
		collector.metrics.Set(ctx, MetricJetStreamStreamStats, float64(stats.Messages), labels("messages")),
		collector.metrics.Set(ctx, MetricJetStreamStreamStats, float64(stats.Bytes), labels("bytes")),
		collector.metrics.Set(ctx, MetricJetStreamStreamStats, float64(stats.Consumers), labels("consumers")),
	)
}
