package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/huynhanx03/go-common/pkg/common/lifecycle"

	"github.com/huynhanx03/judgify/internal/infrastructure/bootstrap"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	"github.com/huynhanx03/judgify/internal/infrastructure/logging"
	"github.com/huynhanx03/judgify/internal/platform/correlation"
)

type Role string

const (
	RoleAPI         Role = "api"
	RoleJudgeWorker Role = "judge-worker"
	RoleAll         Role = "all"
	maxComponents        = 64

	defaultShutdownTimeout          = 30 * time.Second
	defaultComponentShutdownTimeout = 15 * time.Second
)

var (
	ErrInvalidRole   = errors.New("runtime: invalid role")
	ErrAllDisabled   = errors.New("runtime: all role is disabled outside development")
	ErrNoBuilder     = errors.New("runtime: role builder is not configured")
	ErrNoComponents  = errors.New("runtime: long-running role has no components")
	ErrInvalidConfig = errors.New("runtime: invalid configuration")
)

// Builders contains inert role composition functions. Each command supplies
// only its own builder, keeping API and worker binaries independent.
type Builders struct {
	API         bootstrap.Builder
	JudgeWorker bootstrap.Builder
	All         bootstrap.Builder
}

// RunConfig contains the loaded service configuration and role builders.
type RunConfig struct {
	Application              configuration.Config
	ShutdownTimeout          time.Duration
	ComponentShutdownTimeout time.Duration
	Builders                 Builders
}

// NewConfig applies the shared graceful-shutdown budgets.
func NewConfig(application configuration.Config, builders Builders) RunConfig {
	return RunConfig{
		Application:              application,
		ShutdownTimeout:          defaultShutdownTimeout,
		ComponentShutdownTimeout: defaultComponentShutdownTimeout,
		Builders:                 builders,
	}
}

// NewProcess initializes the process logger and resource owner from an
// already-loaded configuration. Finite operator commands use the same path.
func NewProcess(config configuration.Config, processRole string) (*bootstrap.Process, error) {
	logger, err := logging.New(config, processRole)
	if err != nil {
		return nil, err
	}
	process, err := bootstrap.New(config, logger)
	if err != nil {
		return nil, errors.Join(err, logger.Sync())
	}
	return process, nil
}

// ParseRole validates the externally selected process role.
func ParseRole(value string) (Role, error) {
	role := Role(strings.TrimSpace(value))
	if !role.valid() {
		return "", fmt.Errorf("%w: %q", ErrInvalidRole, value)
	}
	return role, nil
}

// Run initializes one process, composes the selected role, and owns its
// graceful lifecycle and resource cleanup.
func Run(ctx context.Context, role Role, config RunConfig) (resultErr error) {
	if !role.valid() {
		return fmt.Errorf("%w: %q", ErrInvalidRole, role)
	}
	if ctx == nil || config.ComponentShutdownTimeout < 0 {
		return ErrInvalidConfig
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if role == RoleAll && !allowsAllRole(string(config.Application.Server.Mode)) {
		return ErrAllDisabled
	}
	if config.ShutdownTimeout == 0 {
		config.ShutdownTimeout = defaultShutdownTimeout
	}
	if config.ComponentShutdownTimeout == 0 {
		config.ComponentShutdownTimeout = defaultComponentShutdownTimeout
	}
	if config.ShutdownTimeout < 0 {
		return ErrInvalidConfig
	}
	builder := config.Builders.forRole(role)
	if builder == nil {
		return fmt.Errorf("%w: %s", ErrNoBuilder, role)
	}

	processRole := string(role)
	if role == RoleJudgeWorker {
		processRole = "worker"
	}
	process, err := NewProcess(config.Application, processRole)
	if err != nil {
		return err
	}
	defer func() {
		resultErr = errors.Join(resultErr, process.Close(), process.Sync())
	}()
	logger := process.Logger

	ctx = correlation.EnsureContext(ctx)
	runner, err := lifecycle.New(logger, lifecycle.Options{
		ShutdownTimeout: config.ShutdownTimeout,
		MaxComponents:   maxComponents,
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	components, err := process.Builder(builder)(ctx)
	if err != nil {
		return fmt.Errorf("compose %s role: %w", role, err)
	}
	if len(components) == 0 {
		return fmt.Errorf("%w: %s", ErrNoComponents, role)
	}
	for index, component := range components {
		if err := runner.Add(component, lifecycle.ComponentOptions{
			Required:        true,
			ShutdownTimeout: config.ComponentShutdownTimeout,
		}); err != nil {
			cleanupErr := runner.Shutdown(context.WithoutCancel(ctx))
			for pending := len(components) - 1; pending >= index; pending-- {
				if components[pending] != nil {
					cleanupErr = errors.Join(cleanupErr, components[pending].Shutdown(context.WithoutCancel(ctx)))
				}
			}
			return errors.Join(fmt.Errorf("register %s component: %w", role, err), cleanupErr)
		}
	}
	if err := runner.Run(ctx); err != nil {
		return fmt.Errorf("run %s role: %w", role, err)
	}
	return nil
}

func allowsAllRole(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "dev", "development", "local", "test":
		return true
	default:
		return false
	}
}

func (role Role) valid() bool {
	switch role {
	case RoleAPI, RoleJudgeWorker, RoleAll:
		return true
	default:
		return false
	}
}

func (builders Builders) forRole(role Role) bootstrap.Builder {
	switch role {
	case RoleAPI:
		return builders.API
	case RoleJudgeWorker:
		return builders.JudgeWorker
	case RoleAll:
		return builders.All
	default:
		return nil
	}
}
