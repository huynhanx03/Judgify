package db

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ent/generate"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
)

func TestTaxonomyCatalogRequiresTransactionAndCurrentCatalogIDs(t *testing.T) {
	catalog, err := NewTaxonomyCatalog(nil)
	if catalog != nil || !errors.Is(err, ErrInvalidTaxonomyCatalog) {
		t.Fatalf("NewTaxonomyCatalog(nil) = (%#v, %v), want invalid dependency", catalog, err)
	}

	catalog, err = NewTaxonomyCatalog(generate.NewClient())
	if err != nil {
		t.Fatalf("NewTaxonomyCatalog() error = %v", err)
	}
	if _, err := catalog.ResolveRewardFacts(nil, ports.RewardIntent{}); !errors.Is(err, ErrInvalidTaxonomyCatalog) {
		t.Fatalf("ResolveRewardFacts(nil context) error = %v", err)
	}
	if err := catalog.VerifyRewardSnapshot(nil, entity.RewardSnapshot{}); !errors.Is(err, ErrInvalidTaxonomyCatalog) {
		t.Fatalf("VerifyRewardSnapshot(nil context) error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := catalog.ResolveRewardFacts(ctx, ports.RewardIntent{DifficultyID: uuid.New()}); !errors.Is(err, context.Canceled) {
		t.Fatalf("ResolveRewardFacts(cancelled) error = %v", err)
	}
	if _, err := catalog.ResolveRewardFacts(context.Background(), ports.RewardIntent{DifficultyID: uuid.New()}); !errors.Is(err, platformtx.ErrTransactionRequired) {
		t.Fatalf("ResolveRewardFacts(outside transaction) error = %v", err)
	}

	for name, intent := range map[string]ports.RewardIntent{
		"missing difficulty": {},
		"nil tag":            {DifficultyID: uuid.New(), TagIDs: []uuid.UUID{uuid.Nil}},
		"duplicate tag": func() ports.RewardIntent {
			id := uuid.New()
			return ports.RewardIntent{DifficultyID: uuid.New(), TagIDs: []uuid.UUID{id, id}}
		}(),
	} {
		if _, err := catalog.ResolveRewardFacts(context.Background(), intent); !errors.Is(err, ErrInvalidTaxonomyCatalog) {
			t.Errorf("ResolveRewardFacts(%s) error = %v", name, err)
		}
	}

	var typedNil *TaxonomyCatalog
	if _, err := typedNil.ResolveRewardFacts(context.Background(), ports.RewardIntent{}); !errors.Is(err, ErrInvalidTaxonomyCatalog) {
		t.Fatalf("typed-nil ResolveRewardFacts() error = %v", err)
	}
}
