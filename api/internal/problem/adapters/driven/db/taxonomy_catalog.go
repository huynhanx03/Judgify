package db

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"unicode/utf8"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/huynhanx03/judgify/internal/ent/generate"
	"github.com/huynhanx03/judgify/internal/ent/generate/difficulty"
	"github.com/huynhanx03/judgify/internal/ent/generate/tag"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
	entity "github.com/huynhanx03/judgify/internal/problem/domain"
)

var ErrInvalidTaxonomyCatalog = errors.New("problem taxonomy catalog: invalid dependency or facts")

// TaxonomyCatalog snapshots current taxonomy facts into the owning Problem.
// It uses the caller's transaction so validation and the saved Problem state
// observe the same taxonomy values.
type TaxonomyCatalog struct {
	client *generate.Client
}

func NewTaxonomyCatalog(client *generate.Client) (*TaxonomyCatalog, error) {
	if client == nil {
		return nil, ErrInvalidTaxonomyCatalog
	}
	return &TaxonomyCatalog{client: client}, nil
}

var _ ports.TaxonomyCatalog = (*TaxonomyCatalog)(nil)

func (catalog *TaxonomyCatalog) ResolveRewardFacts(
	ctx context.Context,
	intent ports.RewardIntent,
) (entity.RewardFacts, error) {
	if catalog == nil || catalog.client == nil || ctx == nil || intent.DifficultyID == uuid.Nil {
		return entity.RewardFacts{}, ErrInvalidTaxonomyCatalog
	}
	if err := ctx.Err(); err != nil {
		return entity.RewardFacts{}, err
	}
	tagIDs, err := canonicalUUIDs(intent.TagIDs, problemcontract.MaximumTags)
	if err != nil {
		return entity.RewardFacts{}, err
	}
	client, err := platformtx.Client(ctx, nil)
	if err != nil {
		return entity.RewardFacts{}, err
	}

	difficultyRecord, err := client.Difficulty.Query().
		Where(difficulty.ID(intent.DifficultyID), difficulty.DeletedAtIsNil()).
		Modify(func(selector *entsql.Selector) { selector.ForUpdate() }).
		Only(ctx)
	if err != nil {
		return entity.RewardFacts{}, catalogReadError(err)
	}
	if difficultyRecord.ID != intent.DifficultyID ||
		difficultyRecord.Version < 1 ||
		difficultyRecord.Version > problemcontract.MaximumDifficultyVersion ||
		difficultyRecord.ExpReward < 0 ||
		difficultyRecord.ExpReward > problemcontract.MaximumBaseExperience {
		return entity.RewardFacts{}, ErrInvalidTaxonomyCatalog
	}

	tagRecords, err := resolveActiveTags(ctx, client, tagIDs)
	if err != nil {
		return entity.RewardFacts{}, err
	}
	tagFacts := make([]entity.TaxonomyFact, len(tagRecords))
	elementByID := make(map[uuid.UUID]entity.TaxonomyFact)
	for index, record := range tagRecords {
		if !validTagRecord(record, tagIDs[index]) {
			return entity.RewardFacts{}, ErrInvalidTaxonomyCatalog
		}
		tagFacts[index] = entity.TaxonomyFact{
			ID: record.ID, Version: record.Version, Name: record.Name,
		}
		for _, current := range record.Edges.Elements {
			if !validElementRecord(current) {
				return entity.RewardFacts{}, ErrInvalidTaxonomyCatalog
			}
			fact := entity.TaxonomyFact{
				ID: current.ID, Version: current.Version, Name: current.Name,
				Code: current.Code, Description: current.Description,
			}
			if previous, exists := elementByID[fact.ID]; exists && previous != fact {
				return entity.RewardFacts{}, ErrInvalidTaxonomyCatalog
			}
			elementByID[fact.ID] = fact
		}
	}
	elementFacts := make([]entity.TaxonomyFact, 0, len(elementByID))
	for _, fact := range elementByID {
		elementFacts = append(elementFacts, fact)
	}
	sort.Slice(elementFacts, func(first, second int) bool {
		return bytes.Compare(elementFacts[first].ID[:], elementFacts[second].ID[:]) < 0
	})

	return entity.RewardFacts{
		Difficulty: entity.DifficultyRewardFact{
			ID: difficultyRecord.ID, Version: difficultyRecord.Version,
			Name: difficultyRecord.Name, Level: difficultyRecord.Level,
			Description:    difficultyRecord.Description,
			BaseExperience: difficultyRecord.ExpReward,
		},
		Tags: tagFacts, Elements: elementFacts,
	}, nil
}

func (catalog *TaxonomyCatalog) VerifyRewardSnapshot(
	ctx context.Context,
	snapshot entity.RewardSnapshot,
) error {
	if catalog == nil || catalog.client == nil || ctx == nil {
		return ErrInvalidTaxonomyCatalog
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := snapshot.Validate(); err != nil {
		return errors.Join(ErrInvalidTaxonomyCatalog, err)
	}
	return nil
}

func resolveActiveTags(
	ctx context.Context,
	client *generate.Client,
	ids []uuid.UUID,
) ([]*generate.Tag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	records, err := client.Tag.Query().
		Where(tag.IDIn(ids...), tag.DeletedAtIsNil()).
		WithElements().
		Order(tag.ByID()).
		Modify(func(selector *entsql.Selector) { selector.ForUpdate() }).
		All(ctx)
	if err != nil {
		return nil, catalogReadError(err)
	}
	if len(records) != len(ids) {
		return nil, ErrInvalidTaxonomyCatalog
	}
	for index, record := range records {
		if !validTagRecord(record, ids[index]) {
			return nil, ErrInvalidTaxonomyCatalog
		}
	}
	return records, nil
}

func validTagRecord(record *generate.Tag, expectedID uuid.UUID) bool {
	return record != nil && record.ID == expectedID && record.Version >= 1 &&
		record.Version <= problemcontract.MaximumTaxonomyVersion &&
		validTaxonomyText(record.Name, 50, false)
}

func validElementRecord(record *generate.Element) bool {
	return record != nil && record.ID != uuid.Nil && record.Version >= 1 &&
		record.Version <= problemcontract.MaximumTaxonomyVersion &&
		validTaxonomyText(record.Name, 50, false) &&
		validTaxonomyText(record.Code, 20, false) &&
		validTaxonomyText(record.Description, 255, true)
}

func validTaxonomyText(value string, maximum int, optional bool) bool {
	if value == "" {
		return optional
	}
	return len(value) <= maximum && utf8.ValidString(value)
}

func canonicalUUIDs(ids []uuid.UUID, maximum int) ([]uuid.UUID, error) {
	if len(ids) > maximum {
		return nil, ErrInvalidTaxonomyCatalog
	}
	canonical := append([]uuid.UUID(nil), ids...)
	sort.Slice(canonical, func(first, second int) bool {
		return bytes.Compare(canonical[first][:], canonical[second][:]) < 0
	})
	for index, id := range canonical {
		if id == uuid.Nil || (index > 0 && canonical[index-1] == id) {
			return nil, ErrInvalidTaxonomyCatalog
		}
	}
	return canonical, nil
}

func catalogReadError(err error) error {
	if err == nil {
		return nil
	}
	if generate.IsNotFound(err) {
		return ErrInvalidTaxonomyCatalog
	}
	return fmt.Errorf("read current taxonomy facts: %w", err)
}
