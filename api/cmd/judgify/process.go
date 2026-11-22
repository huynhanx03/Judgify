package main

import (
	"context"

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
