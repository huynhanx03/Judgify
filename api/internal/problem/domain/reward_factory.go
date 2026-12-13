package domain

import (
	"bytes"
	"sort"

	"github.com/google/uuid"

	problemcontract "github.com/huynhanx03/judgify/internal/problem/contract"
)

type RewardFacts struct {
	Difficulty DifficultyRewardFact
	Tags       []TaxonomyFact
	Elements   []TaxonomyFact
}

type DifficultyRewardFact struct {
	ID             uuid.UUID
	Version        int64
	Name           string
	Level          int
	Description    string
	BaseExperience int64
}

type TaxonomyFact struct {
	ID          uuid.UUID
	Version     int64
	Name        string
	Code        string
	Description string
}

func BuildRewardSnapshot(facts RewardFacts) (RewardSnapshot, error) {
	if facts.Difficulty.ID == uuid.Nil ||
		facts.Difficulty.Version < 1 ||
		facts.Difficulty.Version > problemcontract.MaximumDifficultyVersion ||
		!validTaxonomyText(facts.Difficulty.Name, 50, false) ||
		facts.Difficulty.Level < 1 ||
		!validTaxonomyText(facts.Difficulty.Description, 255, true) ||
		facts.Difficulty.BaseExperience < 0 ||
		facts.Difficulty.BaseExperience > problemcontract.MaximumBaseExperience {
		return RewardSnapshot{}, invalidVersionField("difficulty", "invalid_fact")
	}
	if len(facts.Tags) > problemcontract.MaximumTags {
		return RewardSnapshot{}, invalidVersionField("tag_snapshot", "too_many_items")
	}
	if len(facts.Elements) > problemcontract.MaximumElements {
		return RewardSnapshot{}, invalidVersionField("element_snapshot", "too_many_items")
	}

	tags, err := canonicalTaxonomyFacts(facts.Tags, "tag_snapshot")
	if err != nil {
		return RewardSnapshot{}, err
	}
	elements, err := canonicalTaxonomyFacts(facts.Elements, "element_snapshot")
	if err != nil {
		return RewardSnapshot{}, err
	}

	snapshot := RewardSnapshot{
		DifficultyID:          facts.Difficulty.ID,
		DifficultyVersion:     facts.Difficulty.Version,
		DifficultyName:        facts.Difficulty.Name,
		DifficultyLevel:       facts.Difficulty.Level,
		DifficultyDescription: facts.Difficulty.Description,
		BaseExperience:        facts.Difficulty.BaseExperience,
		Tags:                  TagSnapshot{Items: make([]TagSnapshotItem, len(tags))},
	}
	for index, fact := range tags {
		snapshot.Tags.Items[index] = TagSnapshotItem{
			TagID:      fact.ID,
			TagVersion: fact.Version,
			Name:       fact.Name,
		}
	}
	if len(elements) > 0 {
		base := problemcontract.MaximumRewardWeightBasisPoints / len(elements)
		remainder := problemcontract.MaximumRewardWeightBasisPoints % len(elements)
		snapshot.Elements = &ElementSnapshot{Items: make([]ElementSnapshotItem, len(elements))}
		for index, fact := range elements {
			weight := base
			if index < remainder {
				weight++
			}
			snapshot.Elements.Items[index] = ElementSnapshotItem{
				ElementID:         fact.ID,
				ElementVersion:    fact.Version,
				Name:              fact.Name,
				Code:              fact.Code,
				Description:       fact.Description,
				WeightBasisPoints: weight,
			}
		}
	}

	checksum, err := snapshot.ComputeChecksum()
	if err != nil {
		return RewardSnapshot{}, err
	}
	snapshot.Checksum = checksum
	if err := snapshot.Validate(); err != nil {
		return RewardSnapshot{}, err
	}
	return snapshot, nil
}

func canonicalTaxonomyFacts(
	facts []TaxonomyFact,
	field string,
) ([]TaxonomyFact, error) {
	result := append([]TaxonomyFact(nil), facts...)
	sort.Slice(result, func(first, second int) bool {
		return bytes.Compare(result[first].ID[:], result[second].ID[:]) < 0
	})
	for index, fact := range result {
		if fact.ID == uuid.Nil || fact.Version < 1 ||
			fact.Version > problemcontract.MaximumTaxonomyVersion ||
			!validTaxonomyText(fact.Name, 50, false) ||
			!validTaxonomyText(fact.Code, 20, true) ||
			!validTaxonomyText(fact.Description, 255, true) {
			return nil, invalidVersionField(field, "invalid_fact")
		}
		if index > 0 && result[index-1].ID == fact.ID {
			return nil, invalidVersionField(field, "duplicate_fact")
		}
	}
	return result, nil
}
