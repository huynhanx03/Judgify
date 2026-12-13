// Package bootstrap owns process-local resources shared by runtime components.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strings"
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

// ProcessCleanupName reserves the process-owned cache and database cleanup entry.
const ProcessCleanupName = "process"

const (
	failedCompositionCleanupTimeout = 10 * time.Second
	maxDatabaseObservers            = 8
)

// Builder creates role-specific lifecycle components without starting them.
type Builder func(context.Context, *Process) ([]lifecycle.Component, error)

// ResourceCleanup is a named process resource shutdown registered during
// composition and run by the lifecycle runner after services have drained.
type ResourceCleanup struct {
	Name     string
	Shutdown lifecycle.Cleanup
}

// Process owns resources used by one API or worker process.
type Process struct {
	Config configuration.Config
	Logger *commonlogger.Logger

	mu                sync.RWMutex
	shutdownMu        sync.Mutex
	database          *internalent.EntClient
	cache             *cache.Cache
	cleanups          []ResourceCleanup
	keysLoaded        bool
	closed            bool
	composing         bool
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
		ctx = commonlogger.WithLogger(ctx, process.Logger)
		return process.Compose(ctx, bound...)
	}
}

// Compose builds the runnable components for one process role.
func (process *Process) Compose(ctx context.Context, builders ...Builder) (components []lifecycle.Component, resultErr error) {
	if process == nil || ctx == nil || len(builders) == 0 {
		return nil, ErrInvalidProcess
	}
	process.mu.Lock()
	if process.closed || process.composing || process.composed {
		process.mu.Unlock()
		return nil, ErrInvalidProcess
	}
	process.composing = true
	process.mu.Unlock()
	defer func() {
		process.mu.Lock()
		process.composing = false
		process.composed = resultErr == nil
		process.mu.Unlock()
	}()

	components = make([]lifecycle.Component, 0, len(builders)+2)
	for _, builder := range builders {
		if builder == nil {
			return nil, process.failBuild(ctx, ErrInvalidProcess, components)
		}
		built, err := builder(ctx, process)
		components = append(components, built...)
		if err != nil {
			return nil, process.failBuild(ctx, err, components)
		}
		if len(built) == 0 {
			return nil, process.failBuild(ctx, ErrInvalidProcess, components)
		}
	}
	return process.bindLifecycleContexts(components), nil
}

// RegisterCleanup adds a process resource to the cleanup phase. Builders may
// call it while Compose is assembling the process graph.
func (process *Process) RegisterCleanup(name string, shutdown lifecycle.Cleanup) error {
	if process == nil || strings.TrimSpace(name) == "" || strings.TrimSpace(name) != name || name == ProcessCleanupName || shutdown == nil {
		return ErrInvalidProcess
	}
	process.mu.Lock()
	defer process.mu.Unlock()
	if process.closed || !process.composing {
		return ErrInvalidProcess
	}
	for _, cleanup := range process.cleanups {
		if cleanup.Name == name {
			return ErrInvalidProcess
		}
	}
	process.cleanups = append(process.cleanups, ResourceCleanup{Name: name, Shutdown: shutdown})
	return nil
}

// Cleanups returns the named resources registered during composition.
func (process *Process) Cleanups() []ResourceCleanup {
	process.mu.RLock()
	defer process.mu.RUnlock()
	return append([]ResourceCleanup(nil), process.cleanups...)
}

func (process *Process) bindLifecycleContexts(components []lifecycle.Component) []lifecycle.Component {
	bound := make([]lifecycle.Component, len(components))
	for index, component := range components {
		if component != nil {
			bound[index] = contextualComponent{component: component, logger: process.Logger}
		}
	}
	return bound
}

// Shutdown stops resource creation, drains cache refreshes and closes cache
// tiers, then releases Ent. Runnable components must drain before this method;
// dependent observability resources are cleaned up afterward.
func (process *Process) Shutdown(ctx context.Context) error {
	if ctx == nil {
		return ErrInvalidProcess
	}
	process.shutdownMu.Lock()
	defer process.shutdownMu.Unlock()

	process.mu.Lock()
	process.closed = true
	localCache := process.cache
	database := process.database
	process.mu.Unlock()

	if localCache != nil {
		if err := localCache.Shutdown(ctx); err != nil {
			return fmt.Errorf("shutdown cache: %w", err)
		}
	}
	if database != nil {
		if err := database.Shutdown(ctx); err != nil {
			return fmt.Errorf("shutdown database: %w", err)
		}
	}
	process.mu.Lock()
	process.cache = nil
	process.database = nil
	process.mu.Unlock()
	return nil
}

func (process *Process) failBuild(ctx context.Context, cause error, components []lifecycle.Component) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failedCompositionCleanupTimeout)
	defer cancel()
	failures := []error{cause}
	var shutdownFailures []error
	for index := len(components) - 1; index >= 0; index-- {
		component := components[index]
		if component == nil {
			continue
		}
		if err := component.Shutdown(cleanupCtx); err != nil {
			shutdownErr := fmt.Errorf("cleanup %s: %w", component.Name(), err)
			failures = append(failures, shutdownErr)
			shutdownFailures = append(shutdownFailures, shutdownErr)
		}
	}
	if len(shutdownFailures) == 0 {
		processErr := process.Shutdown(cleanupCtx)
		failures = append(failures, processErr)
		if processErr != nil {
			return errors.Join(failures...)
		}
		cleanups := process.Cleanups()
		for index := len(cleanups) - 1; index >= 0; index-- {
			cleanup := cleanups[index]
			if err := cleanup.Shutdown(cleanupCtx); err != nil {
				failures = append(failures, fmt.Errorf("cleanup %s: %w", cleanup.Name, err))
			}
		}
	} else {
		process.mu.Lock()
		process.closed = true
		process.mu.Unlock()
	}
	return errors.Join(failures...)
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
