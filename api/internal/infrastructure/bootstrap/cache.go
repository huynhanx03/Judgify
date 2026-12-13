package bootstrap

import (
	"context"
	"fmt"

	"github.com/huynhanx03/go-common/pkg/common/cache"
	"github.com/huynhanx03/go-common/pkg/common/cache/ristretto"
)

// OpenCache creates or returns the process-local two-layer cache.
func (process *Process) OpenCache() (*cache.Cache, error) {
	if process == nil {
		return nil, ErrInvalidProcess
	}
	process.mu.Lock()
	defer process.mu.Unlock()
	if process.closed {
		return nil, ErrInvalidProcess
	}
	if process.cache != nil {
		return process.cache, nil
	}

	l1, err := ristretto.New[string, any](
		ristretto.WithMaxCost(10_000),
		ristretto.WithNumCounters(100_000),
	)
	if err != nil {
		return nil, fmt.Errorf("open L1 cache: %w", err)
	}
	shared, err := cache.New(cache.Config{L1: l1, Logger: process.Logger})
	if err != nil {
		_ = l1.Shutdown(context.Background())
		return nil, fmt.Errorf("open shared cache: %w", err)
	}
	process.cache = shared
	return shared, nil
}
