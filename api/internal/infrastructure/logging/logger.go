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
	loggerSettings := config.Logger
	loggerSettings.Environment = config.Server.Mode
	loggerSettings.ProcessRole = processRole
	loggerSettings.Version = config.Observability.Version
	initialized, err := commonlogger.NewLogger(loggerSettings)
	if err != nil {
		return nil, fmt.Errorf("initialize logger: %w", err)
	}

	return initialized.Named("application"), nil
}
