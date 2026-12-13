package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/huynhanx03/go-common/pkg/common/lifecycle"
	commonlogger "github.com/huynhanx03/go-common/pkg/logger"

	"github.com/huynhanx03/judgify/internal/infrastructure/bootstrap"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	"github.com/huynhanx03/judgify/internal/infrastructure/logging"
	"github.com/huynhanx03/judgify/internal/platform/correlation"
)

type Role string

// DefaultShutdownTimeout bounds process service drain and resource cleanup.
const DefaultShutdownTimeout = 30 * time.Second

const (
	RoleAPI          Role = "api"
	RoleJudgeWorker  Role = "judge-worker"
	RoleAll          Role = "all"
	maxRegistrations      = 64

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
		ShutdownTimeout:          DefaultShutdownTimeout,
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
		return nil, errors.Join(err, shutdownLogger(logger, DefaultShutdownTimeout))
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
		config.ShutdownTimeout = DefaultShutdownTimeout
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
		resultErr = errors.Join(resultErr, shutdownLogger(process.Logger, config.ShutdownTimeout))
	}()
	logger := process.Logger

	ctx = correlation.EnsureContext(ctx)
	runner, err := lifecycle.New(logger, lifecycle.Options{
		ShutdownTimeout:  config.ShutdownTimeout,
		MaxRegistrations: maxRegistrations,
	})
	if err != nil {
		return errors.Join(fmt.Errorf("%w: %w", ErrInvalidConfig, err), shutdownProcess(ctx, process, config.ShutdownTimeout))
	}
	var unregisteredShutdownErr error
	var processShutdownErr error
	components, err := process.Builder(builder)(ctx)
	if err != nil {
		return fmt.Errorf("compose %s role: %w", role, err)
	}
	cleanups := process.Cleanups()
	// Cleanup registrations follow dependency construction. The process cleanup
	// is registered last, so reverse shutdown drains cache and Ent before tracing.
	for index, cleanup := range cleanups {
		cleanup := cleanup
		if err := runner.AddCleanup(cleanup.Name, func(ctx context.Context) error {
			if unregisteredShutdownErr != nil {
				return unregisteredShutdownErr
			}
			if processShutdownErr != nil {
				return fmt.Errorf("skip %s cleanup after process resource shutdown failure: %w", cleanup.Name, processShutdownErr)
			}
			return cleanup.Shutdown(ctx)
		}); err != nil {
			cleanupContext, cleanupCancel := context.WithTimeout(
				context.WithoutCancel(ctx),
				config.ShutdownTimeout,
			)
			processShutdownErr = process.Shutdown(cleanupContext)
			cleanupErr := processShutdownErr
			if processShutdownErr == nil {
				for pending := len(cleanups) - 1; pending >= index; pending-- {
					if shutdownErr := cleanups[pending].Shutdown(cleanupContext); shutdownErr != nil {
						cleanupErr = errors.Join(cleanupErr, fmt.Errorf("shutdown unregistered resource %q: %w", cleanups[pending].Name, shutdownErr))
					}
				}
			}
			cleanupErr = errors.Join(cleanupErr, runner.Shutdown(cleanupContext))
			cleanupCancel()
			return errors.Join(fmt.Errorf("register %s resource cleanup: %w", role, err), cleanupErr)
		}
	}
	if err := runner.AddCleanup(bootstrap.ProcessCleanupName, func(ctx context.Context) error {
		if unregisteredShutdownErr != nil {
			return unregisteredShutdownErr
		}
		processShutdownErr = process.Shutdown(ctx)
		return processShutdownErr
	}); err != nil {
		cleanupContext, cleanupCancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			config.ShutdownTimeout,
		)
		processShutdownErr = process.Shutdown(cleanupContext)
		cleanupErr := errors.Join(processShutdownErr, runner.Shutdown(cleanupContext))
		cleanupCancel()
		return errors.Join(fmt.Errorf("register process cleanup: %w", err), cleanupErr)
	}
	if len(components) == 0 {
		return errors.Join(fmt.Errorf("%w: %s", ErrNoComponents, role), runner.Shutdown(context.WithoutCancel(ctx)))
	}
	for index, component := range components {
		if err := runner.Add(component, lifecycle.ComponentOptions{
			Required:        true,
			ShutdownTimeout: config.ComponentShutdownTimeout,
		}); err != nil {
			cleanupContext, cleanupCancel := context.WithTimeout(
				context.WithoutCancel(ctx),
				config.ShutdownTimeout,
			)
			var cleanupErr error
			for pending := len(components) - 1; pending >= index; pending-- {
				if components[pending] != nil {
					componentContext, componentCancel := context.WithTimeout(
						cleanupContext,
						config.ComponentShutdownTimeout,
					)
					shutdownErr := components[pending].Shutdown(componentContext)
					if shutdownErr != nil {
						cleanupErr = errors.Join(cleanupErr, fmt.Errorf("shutdown unregistered component %d: %w", pending, shutdownErr))
					}
					componentCancel()
				}
			}
			unregisteredShutdownErr = cleanupErr
			cleanupErr = errors.Join(cleanupErr, runner.Shutdown(cleanupContext))
			cleanupCancel()
			return errors.Join(fmt.Errorf("register %s component: %w", role, err), cleanupErr)
		}
	}
	if err := runner.Run(ctx); err != nil {
		return fmt.Errorf("run %s role: %w", role, err)
	}
	return nil
}

func shutdownProcess(ctx context.Context, process *bootstrap.Process, timeout time.Duration) error {
	shutdownContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	return process.Shutdown(shutdownContext)
}

func shutdownLogger(log *commonlogger.Logger, timeout time.Duration) error {
	shutdownContext, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return log.Shutdown(shutdownContext)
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
