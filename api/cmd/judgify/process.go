package main

import (
	"context"
	"errors"

	"github.com/huynhanx03/judgify/internal/infrastructure"
	"github.com/huynhanx03/judgify/internal/infrastructure/bootstrap"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
)

func newOperatorProcess(ctx context.Context) (*bootstrap.Process, error) {
	config, err := configuration.Load(
		ctx,
		configuration.ProfileOperator,
		configuration.OSFileSecretSource{},
	)
	if err != nil {
		return nil, err
	}
	return infrastructure.NewProcess(config, "cli")
}

func shutdownOperatorProcess(ctx context.Context, process *bootstrap.Process) error {
	processContext, cancelProcess := context.WithTimeout(
		context.WithoutCancel(ctx),
		infrastructure.DefaultShutdownTimeout,
	)
	processErr := process.Shutdown(processContext)
	cancelProcess()

	loggerContext, cancelLogger := context.WithTimeout(context.Background(), infrastructure.DefaultShutdownTimeout)
	defer cancelLogger()
	return errors.Join(processErr, process.Logger.Shutdown(loggerContext))
}
