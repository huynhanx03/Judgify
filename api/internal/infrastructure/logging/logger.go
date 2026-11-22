// Package logging creates Judgify process loggers without acquiring any
// application resource. Keeping this boundary resource-free lets finite
// operator commands share the exact production logger policy without pulling
// API, worker, cache, or Ent graphs into their binaries.
package logging

import (
	"fmt"

	commonlogger "github.com/huynhanx03/go-common/pkg/logger"

	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
)

// New constructs the process root logger from application configuration.
func New(config configuration.Config, processRole string) (*commonlogger.Logger, error) {
	initialized, err := commonlogger.NewLogger(commonlogger.LoggerConfig{
		Mode:             config.Server.Mode,
		Level:            config.Logger.LogLevel,
		Service:          "judgify-api",
		ServiceNamespace: "judgify",
		ProcessRole:      processRole,
		Env:              config.Server.Mode,
		Version:          config.Observability.Version,
		Output:           commonlogger.Output(config.Logger.Output),
		OTLPEndpoint:     config.Logger.OTLPEndpoint,
		Filename:         config.Logger.FileLogName,
		MaxSize:          config.Logger.MaxSize,
		MaxBackups:       config.Logger.MaxBackups,
		MaxAge:           config.Logger.MaxAge,
		Compress:         config.Logger.Compress,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize logger: %w", err)
	}
	// A root component keeps bootstrap and compatibility call sites compliant
	// with the same structured schema as explicitly named child loggers.
	return initialized.Named("application"), nil
}
