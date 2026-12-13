package bootstrap

import (
	"context"
	"fmt"

	pkgEnt "github.com/huynhanx03/go-common/pkg/database/ent"
	"github.com/huynhanx03/judgify/internal/authctx"
	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/ent/generate"
	commonlogger "github.com/huynhanx03/judgify/internal/platform/logging"
)

// OpenDatabase creates or returns the process Ent client.
func (process *Process) OpenDatabase() (*internalent.EntClient, error) {
	if process == nil || process.Logger == nil {
		return nil, ErrInvalidProcess
	}
	process.mu.Lock()
	defer process.mu.Unlock()
	if process.closed {
		return nil, ErrInvalidProcess
	}
	if process.database != nil {
		return process.database, nil
	}

	baseDriver, err := pkgEnt.NewDriver(process.Config.Database)
	if err != nil {
		return nil, fmt.Errorf("open database driver: %w", err)
	}
	driver := pkgEnt.WrapObservedLogging(process.Logger, baseDriver, 0, process.observeDatabase)
	client := generate.NewClient(generate.Driver(driver))
	pkgEnt.RegisterErrorPredicates(pkgEnt.ErrorPredicates{
		IsNotFound:        generate.IsNotFound,
		IsValidationError: generate.IsValidationError,
		IsConstraintError: generate.IsConstraintError,
		IsNotLoaded:       generate.IsNotLoaded,
		IsNotSingular:     generate.IsNotSingular,
	})
	pkgEnt.SetActorResolver(func(ctx context.Context) (string, bool) {
		actorID, ok := authctx.UserID(ctx)
		if !ok {
			return "", false
		}
		return actorID.String(), true
	})
	process.database = internalent.WrapClientWithDriver(client, driver, commonlogger.Zap(process.Logger))
	process.Logger.Named("database").Info(context.Background(), "database connected")
	return process.database, nil
}

// RegisterDatabaseObserver installs a bounded metadata observer. It is safe to
// register before or after opening the client; no SQL text or arguments leave
// the driver boundary.
func (process *Process) RegisterDatabaseObserver(observer pkgEnt.StatementObserver) error {
	if process == nil || observer == nil {
		return ErrInvalidProcess
	}
	process.mu.Lock()
	defer process.mu.Unlock()
	if process.closed || len(process.databaseObservers) >= maxDatabaseObservers {
		return ErrInvalidProcess
	}
	process.databaseObservers = append(process.databaseObservers, observer)
	return nil
}

func (process *Process) observeDatabase(ctx context.Context, observation pkgEnt.StatementObservation) {
	if process == nil {
		return
	}
	process.mu.RLock()
	observers := append([]pkgEnt.StatementObserver(nil), process.databaseObservers...)
	process.mu.RUnlock()
	for _, observer := range observers {
		callDatabaseObserver(observer, ctx, observation)
	}
}

func callDatabaseObserver(observer pkgEnt.StatementObserver, ctx context.Context, observation pkgEnt.StatementObservation) {
	defer func() { _ = recover() }()
	observer(ctx, observation)
}
