//go:build integration

package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/huynhanx03/go-common/pkg/testutil/containers"
)

const (
	postgresDatabase       = "judgify_test"
	postgresUsername       = "judgify_test"
	postgresPassword       = "judgify_test"
	postgresStartupTimeout = 3 * time.Minute
	postgresCloseTimeout   = 30 * time.Second
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) (result error) {
	config := containers.PostgresConfig{
		Database: postgresDatabase,
		Username: postgresUsername,
		Password: postgresPassword,
	}
	if image := os.Getenv("JUDGIFY_VERIFY_POSTGRES_IMAGE"); image != "" {
		config.Image = image
	}

	startupCtx, cancel := context.WithTimeout(ctx, postgresStartupTimeout)
	defer cancel()
	postgresServer, err := containers.NewPostgres(startupCtx, config)
	if err != nil {
		return fmt.Errorf("start integration database: %w", err)
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), postgresCloseTimeout)
		defer cleanupCancel()
		if err := postgresServer.Close(cleanupCtx); err != nil {
			result = errors.Join(result, fmt.Errorf("stop integration database: %w", err))
		}
	}()

	connectionString := postgresServer.ConnectionString()
	connection, err := url.Parse(connectionString)
	if err != nil {
		return fmt.Errorf("parse integration database URL: %w", err)
	}
	if connection.Hostname() == "" || connection.Port() == "" {
		return fmt.Errorf("integration database URL has no host or port")
	}

	databaseEnvironment := []string{
		"JUDGIFY_LOG_OUTPUT=stdout",
		"DATABASE_HOST=" + connection.Hostname(),
		"DATABASE_PORT=" + connection.Port(),
		"DATABASE_USERNAME=" + postgresUsername,
		"DATABASE_PASSWORD=" + postgresPassword,
		"DATABASE_DATABASE=" + postgresDatabase,
	}

	if err := runCommand(ctx, databaseEnvironment, "go", "run", "./cmd/migrate"); err != nil {
		return fmt.Errorf("apply integration migrations: %w", err)
	}

	testEnvironment := append(databaseEnvironment, "JUDGIFY_TEST_DATABASE_URL="+connectionString)
	return runCommand(
		ctx,
		testEnvironment,
		"go", "test", "-tags=integration", "-count=1", "-p=1", "-run=Postgres",
		"./internal/problem/adapters/driven/db",
		"./internal/identity/adapters/driven/db",
		"./internal/judge/adapters/driven/db",
		"./internal/cultivation/adapters/driven/db",
	)
}

func runCommand(ctx context.Context, overrides []string, name string, arguments ...string) error {
	command := exec.CommandContext(ctx, name, arguments...)
	command.Env = mergeEnvironment(os.Environ(), overrides)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(arguments, " "), err)
	}
	return nil
}

func mergeEnvironment(current, overrides []string) []string {
	values := make(map[string]string, len(current)+len(overrides))
	for _, item := range current {
		key, value, found := strings.Cut(item, "=")
		if found {
			values[key] = value
		}
	}
	for _, item := range overrides {
		key, value, found := strings.Cut(item, "=")
		if found {
			values[key] = value
		}
	}

	environment := make([]string, 0, len(values))
	for key, value := range values {
		environment = append(environment, key+"="+value)
	}
	return environment
}
