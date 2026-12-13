package server

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type namedAPIComponent string

func (component namedAPIComponent) Name() string         { return string(component) }
func (namedAPIComponent) Run(context.Context) error      { return nil }
func (namedAPIComponent) Shutdown(context.Context) error { return nil }

func TestAPIComponentOrderStopsHTTPBeforeSessionWriter(t *testing.T) {
	components := orderedAPIComponents(
		namedAPIComponent("scheduler"),
		namedAPIComponent("process-liveness"),
		namedAPIComponent("realtime-tickets"),
		namedAPIComponent("realtime-websocket-hub"),
		namedAPIComponent("realtime-authorization-tailer"),
		namedAPIComponent("event-delivery"),
		namedAPIComponent("security-email-dispatcher"),
		namedAPIComponent("receipt-janitor"),
		namedAPIComponent("authorization"),
		namedAPIComponent("session-authenticator"),
		namedAPIComponent("private-probe-server"),
		namedAPIComponent("envoy-ext-authz-grpc-server"),
		namedAPIComponent("http-server"),
	)
	require.Len(t, components, 13)
	require.Equal(t, "process-liveness", components[1].Name())
	require.Equal(t, "http-server", components[len(components)-1].Name())

	shutdownOrder := make([]string, 0, len(components))
	for index := len(components) - 1; index >= 0; index-- {
		shutdownOrder = append(shutdownOrder, components[index].Name())
	}
	require.Equal(t, []string{
		"http-server",
		"envoy-ext-authz-grpc-server",
		"private-probe-server",
		"session-authenticator",
		"authorization",
		"receipt-janitor",
		"security-email-dispatcher",
		"event-delivery",
		"realtime-authorization-tailer",
		"realtime-websocket-hub",
		"realtime-tickets",
		"process-liveness",
		"scheduler",
	}, shutdownOrder)
}
