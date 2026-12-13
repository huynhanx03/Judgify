package domain

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

const (
	RewardProfileSlotRootBone   = "root_bone"
	RewardProfileSlotTalent     = "talent"
	rewardProfileChecksumDomain = "judgify.cultivation.user-reward-profile.v2"
)

var (
	ErrInvalidRewardProfile  = errors.New("cultivation: invalid reward profile")
	ErrRewardProfileConflict = errors.New("cultivation: reward profile conflict")
	ErrRewardProfileNotFound = errors.New("cultivation: reward profile not found")
)

type RewardProfileSelection struct {
	RootTraitID    uuid.UUID   `json:"root_trait_id"`
	TalentTraitIDs []uuid.UUID `json:"talent_trait_ids"`
}

// RewardProfileTrait is the assigned trait plus the effect version used to
// calculate a reward. The ledger stores this snapshot with each grant.
type RewardProfileTrait struct {
	TraitID        uuid.UUID           `json:"trait_id"`
	TraitCode      string              `json:"trait_code"`
	TraitType      string              `json:"trait_type"`
	TraitName      string              `json:"trait_name"`
	Description    string              `json:"description,omitempty"`
	RarityCode     string              `json:"rarity_code"`
	RarityName     string              `json:"rarity_name"`
	Slot           string              `json:"slot"`
	SlotOrder      int                 `json:"slot_order"`
	EffectRevision TraitEffectRevision `json:"effect_revision"`
}

// UserRewardProfile is an in-memory view of the user's fixed onboarding
// traits. It is not a persisted revision; immutable reward history lives in
// progression ledger provenance.
type UserRewardProfile struct {
	UserID             uuid.UUID
	AssignmentChecksum [sha256.Size]byte
	EffectiveAt        time.Time
	Traits             []RewardProfileTrait
}

func NormalizeRewardProfileSelection(value RewardProfileSelection) (RewardProfileSelection, error) {
	normalized := RewardProfileSelection{
		RootTraitID:    value.RootTraitID,
		TalentTraitIDs: append([]uuid.UUID(nil), value.TalentTraitIDs...),
	}
	if normalized.RootTraitID == uuid.Nil || len(normalized.TalentTraitIDs) != 3 {
		return RewardProfileSelection{}, ErrInvalidRewardProfile
	}
	seen := map[uuid.UUID]struct{}{normalized.RootTraitID: {}}
	for _, id := range normalized.TalentTraitIDs {
		if id == uuid.Nil {
			return RewardProfileSelection{}, ErrInvalidRewardProfile
		}
		if _, duplicate := seen[id]; duplicate {
			return RewardProfileSelection{}, ErrInvalidRewardProfile
		}
		seen[id] = struct{}{}
	}
	return normalized, nil
}

func NewUserRewardProfile(
	userID uuid.UUID,
	effectiveAt time.Time,
	traits []RewardProfileTrait,
) (UserRewardProfile, error) {
	profile := UserRewardProfile{
		UserID:      userID,
		EffectiveAt: effectiveAt.UTC(),
		Traits:      append([]RewardProfileTrait(nil), traits...),
	}
	checksum, err := profile.CalculateChecksum()
	if err != nil {
		return UserRewardProfile{}, err
	}
	profile.AssignmentChecksum = checksum
	if !profile.Valid() {
		return UserRewardProfile{}, ErrInvalidRewardProfile
	}
	return profile, nil
}

func (profile UserRewardProfile) Valid() bool {
	if !profile.validShape() || profile.AssignmentChecksum == ([sha256.Size]byte{}) {
		return false
	}
	checksum, err := profile.CalculateChecksum()
	return err == nil && subtle.ConstantTimeCompare(checksum[:], profile.AssignmentChecksum[:]) == 1
}

func (profile UserRewardProfile) validShape() bool {
	if profile.UserID == uuid.Nil || profile.EffectiveAt.IsZero() || len(profile.Traits) != 4 {
		return false
	}
	seen := make(map[uuid.UUID]struct{}, len(profile.Traits))
	rootCount := 0
	talentOrders := make([]int, 0, 3)
	for _, trait := range profile.Traits {
		if trait.TraitID == uuid.Nil || trait.EffectRevision.TraitID != trait.TraitID ||
			!trait.EffectRevision.Valid() || trait.EffectRevision.EffectiveAt.After(profile.EffectiveAt) {
			return false
		}
		if _, duplicate := seen[trait.TraitID]; duplicate {
			return false
		}
		seen[trait.TraitID] = struct{}{}
		switch trait.Slot {
		case RewardProfileSlotRootBone:
			if trait.TraitType != TraitTypeRootBone || trait.SlotOrder != 0 {
				return false
			}
			rootCount++
		case RewardProfileSlotTalent:
			if trait.TraitType != TraitTypeTalent || trait.SlotOrder < 0 || trait.SlotOrder > 2 {
				return false
			}
			talentOrders = append(talentOrders, trait.SlotOrder)
		default:
			return false
		}
	}
	slices.Sort(talentOrders)
	return rootCount == 1 && slices.Equal(talentOrders, []int{0, 1, 2})
}

func (profile UserRewardProfile) CalculateChecksum() ([sha256.Size]byte, error) {
	if !profile.validShape() {
		return [sha256.Size]byte{}, ErrInvalidRewardProfile
	}
	type assignment struct {
		TraitID          uuid.UUID `json:"trait_id"`
		TraitType        string    `json:"trait_type"`
		Slot             string    `json:"slot"`
		SlotOrder        int       `json:"slot_order"`
		EffectRevisionID uuid.UUID `json:"effect_revision_id"`
		EffectRevision   int64     `json:"effect_revision"`
		EffectChecksum   string    `json:"effect_checksum"`
	}
	assignments := make([]assignment, len(profile.Traits))
	for index, trait := range profile.Traits {
		assignments[index] = assignment{
			TraitID: trait.TraitID, TraitType: trait.TraitType, Slot: trait.Slot,
			SlotOrder: trait.SlotOrder, EffectRevisionID: trait.EffectRevision.ID,
			EffectRevision: trait.EffectRevision.Revision,
			EffectChecksum: checksumHex(trait.EffectRevision.Checksum),
		}
	}
	slices.SortFunc(assignments, func(left, right assignment) int {
		if left.Slot != right.Slot {
			if left.Slot == RewardProfileSlotRootBone {
				return -1
			}
			return 1
		}
		return left.SlotOrder - right.SlotOrder
	})
	document := struct {
		Domain      string       `json:"domain"`
		UserID      uuid.UUID    `json:"user_id"`
		EffectiveAt time.Time    `json:"effective_at"`
		Assignments []assignment `json:"assignments"`
	}{
		Domain: rewardProfileChecksumDomain, UserID: profile.UserID,
		EffectiveAt: profile.EffectiveAt.UTC(), Assignments: assignments,
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		return [sha256.Size]byte{}, ErrInvalidRewardProfile
	}
	return sha256.Sum256(encoded), nil
}
