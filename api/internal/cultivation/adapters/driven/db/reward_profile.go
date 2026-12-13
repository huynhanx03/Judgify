package db

import (
	"context"
	"crypto/sha256"
	stdsql "database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	commonjson "github.com/huynhanx03/go-common/pkg/encoding/json"

	entity "github.com/huynhanx03/judgify/internal/cultivation/domain"
	dbent "github.com/huynhanx03/judgify/internal/ent"
	platformtx "github.com/huynhanx03/judgify/internal/platform/transaction"
	"github.com/huynhanx03/judgify/internal/ports"
)

const maximumRewardProfileTraits = 4

type rewardProfileExecutor interface {
	ExecContext(context.Context, string, ...any) (stdsql.Result, error)
	QueryContext(context.Context, string, ...any) (*stdsql.Rows, error)
}

// RewardProfileRepository reads the account's four onboarding traits and
// resolves their current effects. The assignment itself is stored only in
// user_traits; reward history is captured in the progression ledger.
type RewardProfileRepository struct {
	client *dbent.EntClient
	newID  func() (uuid.UUID, error)
}

func NewRewardProfileRepository(client *dbent.EntClient) (*RewardProfileRepository, error) {
	if client == nil || client.Client() == nil {
		return nil, entity.ErrInvalidRewardProfile
	}
	return &RewardProfileRepository{client: client, newID: uuid.NewV7}, nil
}

var _ ports.RewardProfileRepository = (*RewardProfileRepository)(nil)

func (repository *RewardProfileRepository) Current(
	ctx context.Context,
	userID uuid.UUID,
) (entity.UserRewardProfile, error) {
	if repository == nil || repository.client == nil || ctx == nil || userID == uuid.Nil {
		return entity.UserRewardProfile{}, entity.ErrInvalidRewardProfile
	}
	return loadEffectiveRewardProfile(ctx, repository.executor(ctx), userID, time.Time{})
}

func (repository *RewardProfileRepository) EffectiveAt(
	ctx context.Context,
	userID uuid.UUID,
	at time.Time,
) (entity.UserRewardProfile, error) {
	if repository == nil || repository.client == nil || ctx == nil || userID == uuid.Nil || at.IsZero() {
		return entity.UserRewardProfile{}, entity.ErrInvalidRewardProfile
	}
	return loadEffectiveRewardProfile(ctx, repository.executor(ctx), userID, at.UTC())
}

func (repository *RewardProfileRepository) ProvisionOnboarding(
	ctx context.Context,
	userID uuid.UUID,
	offer entity.TraitOffer,
	selection entity.RewardProfileSelection,
) (entity.UserRewardProfile, error) {
	if repository == nil || repository.client == nil || repository.newID == nil ||
		ctx == nil || userID == uuid.Nil || !offer.Valid() {
		return entity.UserRewardProfile{}, entity.ErrInvalidRewardProfile
	}
	selection, err := entity.NormalizeRewardProfileSelection(selection)
	if err != nil || selection.RootTraitID != offer.Root.ID {
		return entity.UserRewardProfile{}, entity.ErrInvalidRewardProfile
	}
	traits, err := rewardProfileTraitsFromOffer(offer, selection)
	if err != nil {
		return entity.UserRewardProfile{}, err
	}
	if _, err := platformtx.Client(ctx, nil); err != nil {
		return entity.UserRewardProfile{}, err
	}
	executor := repository.executor(ctx)
	var existing int
	if err := querySingleRow(ctx, executor,
		`SELECT COUNT(*) FROM user_traits WHERE user_id = $1 AND deleted_at IS NULL`, userID,
	).Scan(&existing); err != nil {
		return entity.UserRewardProfile{}, fmt.Errorf("read onboarding trait assignment: %w", err)
	}
	if existing != 0 {
		return entity.UserRewardProfile{}, entity.ErrRewardProfileConflict
	}
	effectiveAt, err := rewardTimelineNow(ctx, executor)
	if err != nil {
		return entity.UserRewardProfile{}, fmt.Errorf("read onboarding trait time: %w", err)
	}
	for _, assignment := range traits {
		id, idErr := repository.newID()
		if idErr != nil || id == uuid.Nil {
			return entity.UserRewardProfile{}, entity.ErrInvalidRewardProfile
		}
		if _, err := executor.ExecContext(ctx, `
			INSERT INTO user_traits (id, created_at, updated_at, user_id, trait_id)
			VALUES ($1,$2,$2,$3,$4)`, id, effectiveAt, userID, assignment.TraitID,
		); err != nil {
			return entity.UserRewardProfile{}, fmt.Errorf("store onboarding trait: %w", err)
		}
	}
	return newRewardProfileSnapshot(userID, effectiveAt, traits)
}

func (repository *RewardProfileRepository) executor(ctx context.Context) rewardProfileExecutor {
	return repository.client.DB(ctx).UserTrait
}

func loadEffectiveRewardProfile(
	ctx context.Context,
	executor rewardProfileExecutor,
	userID uuid.UUID,
	at time.Time,
) (entity.UserRewardProfile, error) {
	if ctx == nil || executor == nil || userID == uuid.Nil {
		return entity.UserRewardProfile{}, entity.ErrInvalidRewardProfile
	}
	statement := `
		SELECT assignment.trait_id, trait.code, trait.type, trait.name, trait.description,
			rarity.code, rarity.name, assignment.created_at,
		effect.id, effect.trait_id, effect.revision, effect.schema_version, effect.effect,
			effect.target_element_ids, effect.checksum, effect.effective_at
		FROM user_traits AS assignment
		JOIN traits AS trait ON trait.id = assignment.trait_id AND trait.deleted_at IS NULL
		JOIN rarities AS rarity ON rarity.id = trait.rarity_id AND rarity.deleted_at IS NULL
		JOIN LATERAL (
			SELECT revision.id, revision.trait_id, revision.revision,
				revision.schema_version, revision.effect, revision.target_element_ids,
				revision.checksum, revision.effective_at
			FROM trait_effect_revisions AS revision
			WHERE revision.trait_id = trait.id`
	arguments := []any{userID}
	if !at.IsZero() {
		statement += ` AND revision.effective_at <= $2`
		arguments = append(arguments, at.UTC())
	}
	statement += `
			ORDER BY revision.effective_at DESC, revision.revision DESC, revision.id DESC
			LIMIT 1
		) AS effect ON TRUE
		WHERE assignment.user_id = $1 AND assignment.deleted_at IS NULL
		ORDER BY CASE trait.type WHEN 'root_bone' THEN 0 ELSE 1 END, assignment.trait_id
		LIMIT $` + fmt.Sprint(len(arguments)+1)
	arguments = append(arguments, maximumRewardProfileTraits+1)
	rows, err := executor.QueryContext(ctx, statement, arguments...)
	if err != nil {
		return entity.UserRewardProfile{}, fmt.Errorf("load user traits and effects: %w", err)
	}
	defer func() { _ = rows.Close() }()
	traits := make([]entity.RewardProfileTrait, 0, maximumRewardProfileTraits)
	effectiveAt := time.Time{}
	for rows.Next() {
		var assignment entity.RewardProfileTrait
		var assignedAt time.Time
		var effect entity.TraitEffectRevision
		var schemaVersion int
		var effectDocument, targetDocument, checksum []byte
		if err := rows.Scan(
			&assignment.TraitID, &assignment.TraitCode, &assignment.TraitType,
			&assignment.TraitName, &assignment.Description, &assignment.RarityCode,
			&assignment.RarityName, &assignedAt, &effect.ID, &effect.TraitID,
			&effect.Revision, &schemaVersion, &effectDocument, &targetDocument,
			&checksum, &effect.EffectiveAt,
		); err != nil {
			return entity.UserRewardProfile{}, err
		}
		if err := decodeRewardProfileEffect(
			&effect, schemaVersion, effectDocument, targetDocument, checksum,
		); err != nil || effect.TraitID != assignment.TraitID {
			return entity.UserRewardProfile{}, entity.ErrInvalidRewardProfile
		}
		assignment.EffectRevision = effect
		if assignedAt.After(effectiveAt) {
			effectiveAt = assignedAt.UTC()
		}
		traits = append(traits, assignment)
	}
	if err := rows.Err(); err != nil {
		return entity.UserRewardProfile{}, err
	}
	if len(traits) != maximumRewardProfileTraits || effectiveAt.IsZero() {
		return entity.UserRewardProfile{}, entity.ErrRewardProfileNotFound
	}
	traits, err = orderRewardProfileTraits(traits)
	if err != nil {
		return entity.UserRewardProfile{}, err
	}
	return newRewardProfileSnapshot(userID, effectiveAt, traits)
}

func newRewardProfileSnapshot(
	userID uuid.UUID,
	effectiveAt time.Time,
	traits []entity.RewardProfileTrait,
) (entity.UserRewardProfile, error) {
	return entity.NewUserRewardProfile(userID, effectiveAt, traits)
}

func orderRewardProfileTraits(
	traits []entity.RewardProfileTrait,
) ([]entity.RewardProfileTrait, error) {
	var root entity.RewardProfileTrait
	talents := make([]entity.RewardProfileTrait, 0, 3)
	for _, trait := range traits {
		switch trait.TraitType {
		case entity.TraitTypeRootBone:
			if root.TraitID != uuid.Nil {
				return nil, entity.ErrInvalidRewardProfile
			}
			root = trait
			root.Slot = entity.RewardProfileSlotRootBone
			root.SlotOrder = 0
		case entity.TraitTypeTalent:
			trait.Slot = entity.RewardProfileSlotTalent
			talents = append(talents, trait)
		default:
			return nil, entity.ErrInvalidRewardProfile
		}
	}
	if root.TraitID == uuid.Nil || len(talents) != 3 {
		return nil, entity.ErrInvalidRewardProfile
	}
	for index := range talents {
		talents[index].SlotOrder = index
	}
	return append([]entity.RewardProfileTrait{root}, talents...), nil
}

func decodeRewardProfileEffect(
	effect *entity.TraitEffectRevision,
	schemaVersion int,
	effectDocument []byte,
	targetDocument []byte,
	checksum []byte,
) error {
	if effect == nil || schemaVersion != entity.TraitEffectSchemaVersion || len(checksum) != sha256.Size ||
		len(effectDocument) == 0 || len(effectDocument) > entity.MaximumTraitEffectBytes ||
		len(targetDocument) == 0 || len(targetDocument) > entity.MaximumTraitEffectBytes {
		return entity.ErrInvalidTraitEffect
	}
	if err := commonjson.UnmarshalStrictLimit(effectDocument, &effect.Effect, entity.MaximumTraitEffectBytes); err != nil {
		return entity.ErrInvalidTraitEffect
	}
	if err := commonjson.UnmarshalStrictLimit(targetDocument, &effect.TargetElementIDs, entity.MaximumTraitEffectBytes); err != nil {
		return entity.ErrInvalidTraitEffect
	}
	copy(effect.Checksum[:], checksum)
	effect.EffectiveAt = effect.EffectiveAt.UTC()
	if !effect.Valid() {
		return entity.ErrInvalidTraitEffect
	}
	return nil
}

func rewardProfileTraitsFromOffer(
	offer entity.TraitOffer,
	selection entity.RewardProfileSelection,
) ([]entity.RewardProfileTrait, error) {
	if !offer.Valid() || selection.RootTraitID != offer.Root.ID {
		return nil, entity.ErrInvalidRewardProfile
	}
	byID := make(map[uuid.UUID]entity.CatalogTrait, len(offer.Talents))
	for _, talent := range offer.Talents {
		byID[talent.ID] = talent
	}
	traits := []entity.RewardProfileTrait{{
		TraitID: offer.Root.ID, TraitCode: offer.Root.Code, TraitType: offer.Root.Type,
		TraitName: offer.Root.Name, Description: offer.Root.Description,
		RarityCode: offer.Root.RarityCode, RarityName: offer.Root.RarityName,
		Slot: entity.RewardProfileSlotRootBone, EffectRevision: offer.Root.EffectRevision,
	}}
	seen := map[uuid.UUID]struct{}{offer.Root.ID: {}}
	for index, id := range selection.TalentTraitIDs {
		talent, found := byID[id]
		if !found || talent.Type != entity.TraitTypeTalent {
			return nil, entity.ErrInvalidRewardProfile
		}
		if _, duplicate := seen[id]; duplicate {
			return nil, entity.ErrInvalidRewardProfile
		}
		seen[id] = struct{}{}
		traits = append(traits, entity.RewardProfileTrait{
			TraitID: id, TraitCode: talent.Code, TraitType: talent.Type,
			TraitName: talent.Name, Description: talent.Description,
			RarityCode: talent.RarityCode, RarityName: talent.RarityName,
			Slot: entity.RewardProfileSlotTalent, SlotOrder: index,
			EffectRevision: talent.EffectRevision,
		})
	}
	return traits, nil
}
