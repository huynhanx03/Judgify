// Package bootstrap owns process-local resources shared by runtime components.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/huynhanx03/go-common/pkg/common/cache"
	"github.com/huynhanx03/go-common/pkg/common/lifecycle"
	pkgEnt "github.com/huynhanx03/go-common/pkg/database/ent"

	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/infrastructure/configuration"
	commonlogger "github.com/huynhanx03/judgify/internal/platform/logging"
)

var ErrInvalidProcess = errors.New("bootstrap: invalid process")

const (
	failedCompositionCleanupTimeout = 10 * time.Second
	maxDatabaseObservers            = 8
)

// Builder creates role-specific lifecycle components without starting them.
type Builder func(context.Context, *Process) ([]lifecycle.Component, error)

// Process owns resources used by one API or worker process.
type Process struct {
	Config configuration.Config
	Logger *commonlogger.Logger

	mu                sync.RWMutex
	database          *internalent.EntClient
	cache             *cache.Cache
	keysLoaded        bool
	closed            bool
	composed          bool
	databaseObservers []pkgEnt.StatementObserver
}

// New creates a resource owner from already-loaded configuration and a root
// logger. File loading and logger construction stay with the infrastructure
// entrypoint, so bootstrap has no hidden environment or filesystem behavior.
func New(config configuration.Config, logger *commonlogger.Logger) (*Process, error) {
	if logger == nil {
		return nil, ErrInvalidProcess
	}
	return &Process{Config: config, Logger: logger}, nil
}

// Builder binds role builders to this resource owner.
func (process *Process) Builder(builders ...Builder) func(context.Context) ([]lifecycle.Component, error) {
	bound := append([]Builder(nil), builders...)
	return func(ctx context.Context) ([]lifecycle.Component, error) {
		if ctx != nil && process != nil && process.Logger != nil {
			ctx = commonlogger.WithLogger(ctx, process.Logger)
		}
		return process.Compose(ctx, bound...)
	}
}

// Compose builds role components, then adds process resource owners first so
// lifecycle shutdown drains components before closing cache and database.
func (process *Process) Compose(ctx context.Context, builders ...Builder) ([]lifecycle.Component, error) {
	if process == nil || ctx == nil || len(builders) == 0 {
		return nil, ErrInvalidProcess
	}
	components := make([]lifecycle.Component, 0, len(builders)+2)
	for _, builder := range builders {
		if builder == nil {
			return nil, process.failBuild(ctx, ErrInvalidProcess, components)
		}
		built, err := builder(ctx, process)
		if err != nil {
			return nil, process.failBuild(ctx, err, components)
		}
		if len(built) == 0 {
			return nil, process.failBuild(ctx, ErrInvalidProcess, components)
		}
		components = append(components, built...)
	}
	resources, err := process.resourceComponents()
	if err != nil {
		return nil, process.failBuild(ctx, err, components)
	}
	return process.bindLifecycleContexts(append(resources, components...)), nil
}

func (process *Process) bindLifecycleContexts(components []lifecycle.Component) []lifecycle.Component {
	if process == nil || process.Logger == nil {
		return components
	}
	bound := make([]lifecycle.Component, len(components))
	for index, component := range components {
		if component != nil {
			bound[index] = contextualComponent{component: component, logger: process.Logger}
		}
	}
	return bound
}

// Close releases process resources in reverse dependency order. It is safe to
// call after lifecycle shutdown and after a failed composition.
func (process *Process) Close() error {
	if process == nil {
		return nil
	}
	process.mu.Lock()
	if process.closed {
		process.mu.Unlock()
		return nil
	}
	process.closed = true
	localCache := process.cache
	database := process.database
	process.cache = nil
	process.database = nil
	process.mu.Unlock()

	if localCache != nil {
		localCache.Close()
	}
	if database != nil {
		return database.Close()
	}
	return nil
}

// Sync flushes the process logger after resources have been closed.
func (process *Process) Sync() error {
	if process == nil || process.Logger == nil {
		return nil
	}
	return process.Logger.Sync()
}

func (process *Process) resourceComponents() ([]lifecycle.Component, error) {
	process.mu.Lock()
	defer process.mu.Unlock()
	if process.closed || process.composed {
		return nil, ErrInvalidProcess
	}
	process.composed = true
	components := make([]lifecycle.Component, 0, 2)
	if process.database != nil {
		components = append(components, &resourceComponent{
			name: "database",
			close: func() error {
				process.mu.Lock()
				database := process.database
				process.database = nil
				process.mu.Unlock()
				if database == nil {
					return nil
				}
				return database.Close()
			},
		})
	}
	if process.cache != nil {
		components = append(components, &resourceComponent{
			name: "local-cache",
			close: func() error {
				process.mu.Lock()
				localCache := process.cache
				process.cache = nil
				process.mu.Unlock()
				if localCache != nil {
					localCache.Close()
				}
				return nil
			},
		})
	}
	return components, nil
}

func (process *Process) failBuild(ctx context.Context, cause error, components []lifecycle.Component) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failedCompositionCleanupTimeout)
	defer cancel()
	failures := []error{cause}
	for index := len(components) - 1; index >= 0; index-- {
		component := components[index]
		if component == nil {
			continue
		}
		if err := component.Shutdown(cleanupCtx); err != nil {
			failures = append(failures, fmt.Errorf("cleanup %s: %w", component.Name(), err))
		}
	}
	return errors.Join(append(failures, process.Close())...)
}

type resourceComponent struct {
	name      string
	close     func() error
	closeOnce sync.Once
	closeErr  error
}

func (component *resourceComponent) Name() string { return component.name }

func (*resourceComponent) Run(ctx context.Context) error {
	if ctx == nil {
		return ErrInvalidProcess
	}
	<-ctx.Done()
	return nil
}

func (component *resourceComponent) Shutdown(context.Context) error {
	component.closeOnce.Do(func() { component.closeErr = component.close() })
	return component.closeErr
}

type contextualComponent struct {
	component lifecycle.Component
	logger    *commonlogger.Logger
}

func (component contextualComponent) Name() string { return component.component.Name() }

func (component contextualComponent) Run(ctx context.Context) error {
	return component.component.Run(component.withLogger(ctx))
}

func (component contextualComponent) Shutdown(ctx context.Context) error {
	return component.component.Shutdown(component.withLogger(ctx))
}

func (component contextualComponent) withLogger(ctx context.Context) context.Context {
	if ctx == nil || component.logger == nil {
		return ctx
	}
	return commonlogger.WithLogger(ctx, component.logger)
}
