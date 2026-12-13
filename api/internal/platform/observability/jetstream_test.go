package observability

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	commonjs "github.com/huynhanx03/go-common/pkg/mq/jetstream"
)

type jetStreamStatsSource struct {
	values map[string]commonjs.ConsumerStats
	err    error
}

func (source jetStreamStatsSource) ConsumerStats(
	_ context.Context,
	_, durable string,
) (commonjs.ConsumerStats, error) {
	if source.err != nil {
		return commonjs.ConsumerStats{}, source.err
	}
	return source.values[durable], nil
}

func TestJetStreamCollectorExportsBoundedBacklogAndRedelivery(t *testing.T) {
	metrics := newTestMetrics(t)
	source := jetStreamStatsSource{values: map[string]commonjs.ConsumerStats{
		"judge-executor":         {Pending: 12, AckPending: 3, Redelivered: 2},
		"solve-reward-projector": {Pending: 4, AckPending: 1, Redelivered: 0},
	}}
	if err := metrics.RegisterJetStreamConsumerCollector(source,
		JetStreamConsumer{Name: "judge_dispatch", Stream: "JUDGIFY_JOBS", Durable: "judge-executor"},
		JetStreamConsumer{Name: "solve_reward", Stream: "JUDGIFY_EVENTS", Durable: "solve-reward-projector"},
	); err != nil {
		t.Fatalf("RegisterJetStreamConsumerCollector() error = %v", err)
	}
	if err := metrics.collectors[0].collector.Collect(context.Background()); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	metrics.collectors = nil

	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := response.Body.String()
	for _, sample := range []string{
		`judgify_jetstream_consumer_messages{consumer="judge_dispatch",state="pending"} 12`,
		`judgify_jetstream_consumer_messages{consumer="judge_dispatch",state="ack_pending"} 3`,
		`judgify_jetstream_consumer_messages{consumer="judge_dispatch",state="redelivered"} 2`,
		`judgify_jetstream_consumer_messages{consumer="solve_reward",state="pending"} 4`,
	} {
		if !strings.Contains(body, sample) {
			t.Fatalf("missing %q in metrics body", sample)
		}
	}
}

func TestJetStreamCollectorKeepsFailedBrokerSnapshotVisible(t *testing.T) {
	metrics := newTestMetrics(t)
	want := errors.New("broker unavailable")
	collector := &jetStreamConsumerCollector{
		metrics: metrics,
		source:  jetStreamStatsSource{err: want},
		consumers: []JetStreamConsumer{{
			Name: "judge_dispatch", Stream: "JUDGIFY_JOBS", Durable: "judge-executor",
		}},
	}
	if err := collector.Collect(context.Background()); !errors.Is(err, want) {
		t.Fatalf("Collect() error = %v, want broker error", err)
	}
}
