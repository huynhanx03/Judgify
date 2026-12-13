// Command judge-worker is the production worker-only entrypoint. Its import
// graph contains the queue consumer and sandbox runtime, not the HTTP router.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/huynhanx03/judgify/internal/infrastructure"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	workerInfrastructure "github.com/huynhanx03/judgify/internal/infrastructure/worker"
)

func main() {
	if len(os.Args) != 1 {
		_, _ = fmt.Fprintln(os.Stderr, "Usage: judge-worker")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "judgify judge-worker: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	application, err := configuration.Load(
		ctx,
		configuration.ProfileJudgeWorker,
		configuration.OSFileSecretSource{},
	)
	if err != nil {
		return err
	}
	config := infrastructure.NewConfig(application, infrastructure.Builders{
		JudgeWorker: workerInfrastructure.Build,
	})
	return infrastructure.Run(ctx, infrastructure.RoleJudgeWorker, config)
}
