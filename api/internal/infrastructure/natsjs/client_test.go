package natsjs

import (
	"errors"
	"testing"
	"time"

	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
)

func TestConnectionOptionsAcceptConfiguredTokenTLSAndRetryPolicy(t *testing.T) {
	config := configuration.NATS{
		URLs: []string{"tls://nats-a:4222", "tls://nats-b:4222"},
		Name: "judge-worker", Token: "secret", TLS: true,
		RootCAFile: "/etc/nats/ca.pem", ClientCertFile: "/etc/nats/client.pem",
		ClientKeyFile: "/etc/nats/client-key.pem", ConnectTimeout: 5 * time.Second,
		ReconnectWait: 2 * time.Second, MaxReconnects: -1,
	}
	options, err := connectionOptions(config)
	if err != nil {
		t.Fatalf("connectionOptions() error = %v", err)
	}
	if len(options) != 4 {
		t.Fatalf("NATS options = %d, want token, TLS, CA, and client certificate options", len(options))
	}
}

func TestConnectionOptionsRejectConflictingOrIncompleteSecuritySettings(t *testing.T) {
	valid := configuration.NATS{
		URLs: []string{"nats://localhost:4222"}, Name: "api",
	}
	cases := []configuration.NATS{
		func() configuration.NATS {
			value := valid
			value.Token, value.Credentials = "token", "/run/secrets/nats.creds"
			return value
		}(),
		func() configuration.NATS {
			value := valid
			value.ClientCertFile = "/etc/nats/client.pem"
			value.TLS = true
			return value
		}(),
		func() configuration.NATS {
			value := valid
			value.RootCAFile = "/etc/nats/ca.pem"
			return value
		}(),
		func() configuration.NATS {
			value := valid
			value.URLs = []string{"http://localhost:4222"}
			return value
		}(),
	}
	for index, config := range cases {
		if _, err := connectionOptions(config); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("connectionOptions(case %d) error = %v, want ErrInvalidConfig", index, err)
		}
	}
}
