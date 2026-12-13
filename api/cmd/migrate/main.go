// Command migrate is the production operator-only schema migration entrypoint.
// It embeds the immutable Atlas chain and never composes API, worker, cache, or
// Ent application resources.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"

	migration "github.com/huynhanx03/judgify/internal/ent/migrate"
	"github.com/huynhanx03/judgify/internal/infrastructure"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	"github.com/huynhanx03/judgify/internal/infrastructure/logging"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	if len(os.Args) > 1 {
		code := runCommand(ctx, os.Args[1:], os.Stdout, os.Stderr)
		stop()
		os.Exit(code)
	}
	err := run(ctx)
	stop()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "judgify migrate: %v\n", err)
		os.Exit(1)
	}
}

func runCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "Usage: migrate [schema|inventory]")
		return 2
	}

	switch args[0] {
	case "schema":
		if len(args) != 1 {
			_, _ = fmt.Fprintln(stderr, "Usage: migrate schema")
			return 2
		}
		if err := writeAtlasSchema(ctx, stdout); err != nil {
			_, _ = fmt.Fprintf(stderr, "migrate schema: %v\n", err)
			return 1
		}
		return 0
	case "inventory":
		return inventoryCommand(ctx, args[1:], nil, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "migrate: unknown command %q\n", args[0])
		_, _ = fmt.Fprintln(stderr, "Usage: migrate [schema|inventory]")
		return 2
	}
}

func run(ctx context.Context) (resultErr error) {
	config, err := configuration.Load(
		ctx,
		configuration.ProfileMigrate,
		configuration.OSFileSecretSource{},
	)
	if err != nil {
		return err
	}
	logger, err := logging.New(config, "migrate")
	if err != nil {
		return err
	}
	defer func() {
		shutdownContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), infrastructure.DefaultShutdownTimeout)
		defer cancel()
		resultErr = errors.Join(resultErr, logger.Shutdown(shutdownContext))
	}()
	runner, err := migration.New(zap.New(logger.Core()), migration.Options{
		ApplyTimeoutSeconds:   config.Migration.ApplyTimeoutSeconds,
		LockTimeoutSeconds:    config.Migration.LockTimeoutSeconds,
		ConnectTimeoutSeconds: config.Migration.ConnectTimeoutSeconds,
	})
	if err != nil {
		return fmt.Errorf("configure migration runner: %w", err)
	}
	if err := runner.Apply(ctx, config.Database); err != nil {
		return fmt.Errorf("apply checked-in migrations: %w", err)
	}
	return nil
}
