package natsjs

import (
	"errors"
	"net/url"
	"strings"

	commonjs "github.com/huynhanx03/go-common/pkg/mq/jetstream"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	"github.com/nats-io/nats.go"
)

var ErrInvalidConfig = errors.New("NATS infrastructure: invalid configuration")

func NewClient(config configuration.NATS) (*commonjs.Client, error) {
	options, err := connectionOptions(config)
	if err != nil {
		return nil, err
	}
	return commonjs.NewClient(commonjs.Config{
		URLs: config.URLs, Name: config.Name,
		ConnectTimeout: config.ConnectTimeout,
		ReconnectWait:  config.ReconnectWait,
		MaxReconnects:  config.MaxReconnects,
		Options:        options,
	})
}

func PullConfig(config configuration.NATSConsumer) commonjs.ConsumerConfig {
	return commonjs.ConsumerConfig{
		Stream: config.Stream, Durable: config.Durable,
		Workers: config.Workers, QueueCapacity: config.QueueCapacity,
		BatchSize: config.BatchSize, MaxBytes: config.MaxBytes,
		FetchWait: config.FetchWait, BatchWait: config.BatchWait, RetryDelay: config.RetryDelay,
		ProgressInterval: config.ProgressInterval,
	}
}

func connectionOptions(config configuration.NATS) ([]nats.Option, error) {
	if len(config.URLs) == 0 || strings.TrimSpace(config.Name) != config.Name || config.Name == "" ||
		config.ConnectTimeout < 0 || config.ReconnectWait < 0 || config.MaxReconnects < -1 ||
		config.Token != "" && config.Credentials != "" ||
		(config.ClientCertFile == "") != (config.ClientKeyFile == "") ||
		(config.RootCAFile != "" || config.ClientCertFile != "" || config.ClientKeyFile != "") && !config.TLS {
		return nil, ErrInvalidConfig
	}
	for _, rawURL := range config.URLs {
		parsed, err := url.Parse(rawURL)
		if err != nil || parsed.Host == "" || parsed.Scheme != "nats" && parsed.Scheme != "tls" {
			return nil, ErrInvalidConfig
		}
	}
	options := make([]nats.Option, 0, 4)
	if config.Token != "" {
		options = append(options, nats.Token(config.Token))
	}
	if config.Credentials != "" {
		options = append(options, nats.UserCredentials(config.Credentials))
	}
	if config.TLS {
		options = append(options, nats.Secure())
	}
	if config.RootCAFile != "" {
		options = append(options, nats.RootCAs(config.RootCAFile))
	}
	if config.ClientCertFile != "" {
		options = append(options, nats.ClientCert(config.ClientCertFile, config.ClientKeyFile))
	}
	return options, nil
}
