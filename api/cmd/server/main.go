// Command server is the production API-only entrypoint. It shares the runtime
// lifecycle implementation without importing the worker graph.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/huynhanx03/judgify/internal/infrastructure"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	"github.com/huynhanx03/judgify/internal/infrastructure/server"
)

func main() {
	if len(os.Args) != 1 {
		_, _ = fmt.Fprintln(os.Stderr, "Usage: server")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "judgify api: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	application, err := configuration.Load(
		ctx,
		configuration.ProfileAPI,
		configuration.OSFileSecretSource{},
	)
	if err != nil {
		return err
	}
	config := infrastructure.NewConfig(application, infrastructure.Builders{
		API: server.BuildAPI,
	})
	return infrastructure.Run(ctx, infrastructure.RoleAPI, config)
}
