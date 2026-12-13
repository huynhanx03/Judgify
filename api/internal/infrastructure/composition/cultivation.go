package composition

import (
	"fmt"

	"github.com/huynhanx03/go-common/pkg/common/cache"
	appcache "github.com/huynhanx03/judgify/internal/cache"
	"github.com/huynhanx03/judgify/internal/cultivation/adapters/driven/db"
	"github.com/huynhanx03/judgify/internal/cultivation/adapters/driver/http"
	service "github.com/huynhanx03/judgify/internal/cultivation/usecase"
	internalent "github.com/huynhanx03/judgify/internal/ent"
	"github.com/huynhanx03/judgify/internal/localization"
	"github.com/huynhanx03/judgify/internal/platform/audit"
	"github.com/huynhanx03/judgify/internal/platform/eventing"
	platformmutation "github.com/huynhanx03/judgify/internal/platform/mutation"
	"github.com/huynhanx03/judgify/internal/ports"
)

// CultivationContainer holds the composed Cultivation domain dependencies.
type CultivationContainer struct {
	CultivationHandlerGroup *http.CultivationHandlerGroup
	TraitOfferRepository    ports.TraitOfferRepository
	TraitOfferService       ports.TraitOfferService
	UserTraitRepository     ports.UserTraitRepository
	RewardProfileRepository ports.RewardProfileRepository
	UserStatsRepo           ports.UserStatsRepository
	UserElementExpRepo      ports.UserElementExpRepository
	ElementRepo             ports.ElementRepository
	UserDifficultyStatsRepo ports.UserDifficultyStatsRepository
}

// NewCultivationContainer creates a new CultivationContainer.
func NewCultivationContainer(
	client *internalent.EntClient,
	localCache *cache.Cache,
	offerOptions ports.TraitOfferServiceOptions,
	translators ...localization.SeedTranslator,
) (*CultivationContainer, error) {
	if client == nil || client.Client() == nil || localCache == nil {
		return nil, fmt.Errorf("initialize cultivation domain: database and cache are required")
	}
	// Repositories
	elementRepo := db.NewElementRepository(client)
	traitRepo := db.NewTraitRepository(client)
	traitEffectRepository, err := db.NewTraitEffectRepository(client)
	if err != nil {
		return nil, fmt.Errorf("initialize cultivation trait effect repository: %w", err)
	}
	userTraitRepo := db.NewUserTraitRepository(client)
	userElementExpRepo := db.NewUserElementExpRepository(client)
	levelRepo := db.NewLevelRepository(client)
	rankRepo := db.NewRankRepository(client)
	userStatsRepo := db.NewUserStatsRepository(client)
	rarityRepo := db.NewRarityRepository(client)
	userDiffStatsRepo := db.NewUserDifficultyStatsRepository(client)
	traitOfferRepository, err := db.NewTraitOfferRepository(client)
	if err != nil {
		return nil, err
	}
	transactions := client.UnitOfWork()
	journal := platformmutation.NewAuditJournal(
		transactions,
		audit.NewRepository(),
	)
	productionJournal := platformmutation.NewJournal(
		transactions,
		audit.NewRepository(),
		eventing.NewOutbox(),
	)
	progressionRepository, err := db.NewProgressionRepository(client)
	if err != nil {
		return nil, fmt.Errorf("initialize cultivation progression repository: %w", err)
	}
	rewardRuleRepository, err := db.NewRewardRuleRepository(client)
	if err != nil {
		return nil, fmt.Errorf("initialize cultivation reward rule repository: %w", err)
	}
	rewardProfileRepository, err := db.NewRewardProfileRepository(client)
	if err != nil {
		return nil, fmt.Errorf("initialize cultivation reward profile repository: %w", err)
	}
	dailyRankingRepository, err := db.NewDailyRankingRepository(client)
	if err != nil {
		return nil, fmt.Errorf("initialize daily ranking repository: %w", err)
	}
	traitOfferService, err := service.NewTraitOfferService(
		traitOfferRepository,
		transactions,
		offerOptions,
	)
	if err != nil {
		return nil, err
	}

	// Services
	caches := appcache.New(localCache)
	elementService := service.NewElementService(elementRepo, caches.CultivationElement, journal)
	traitService := service.NewTraitService(
		traitRepo,
		traitOfferService,
		caches.CultivationTrait,
		traitEffectRepository,
		productionJournal,
	)
	userTraitService := service.NewUserTraitService(userTraitRepo)
	levelService := service.NewLevelService(levelRepo, caches.CultivationLevel, journal)
	rankService := service.NewRankService(rankRepo, caches.CultivationRank, journal)
	rarityService := service.NewRarityService(rarityRepo, traitOfferService, caches.CultivationRarity, journal)
	dailyRankingService, err := service.NewDailyRankingService(dailyRankingRepository)
	if err != nil {
		return nil, fmt.Errorf("initialize daily ranking service: %w", err)
	}
	progressionService, err := service.NewProgressionService(
		progressionRepository, productionJournal, service.ProgressionServiceOptions{},
	)
	if err != nil {
		return nil, fmt.Errorf("initialize cultivation progression service: %w", err)
	}
	rewardRuleService, err := service.NewRewardRuleService(rewardRuleRepository, productionJournal)
	if err != nil {
		return nil, fmt.Errorf("initialize cultivation reward rule service: %w", err)
	}
	rewardProfileService, err := service.NewRewardProfileService(rewardProfileRepository)
	if err != nil {
		return nil, fmt.Errorf("initialize cultivation reward profile service: %w", err)
	}
	// Handlers
	handlerGroup := &http.CultivationHandlerGroup{
		ElementHandler:       http.NewElementHandler(elementService, translators...),
		TraitHandler:         http.NewTraitHandler(traitService, translators...),
		UserTraitHandler:     http.NewUserTraitHandler(userTraitService),
		LevelHandler:         http.NewLevelHandler(levelService, translators...),
		RankHandler:          http.NewRankHandler(rankService, translators...),
		RarityHandler:        http.NewRarityHandler(rarityService, translators...),
		DailyRankingHandler:  http.NewDailyRankingHandler(dailyRankingService),
		ProgressionHandler:   http.NewProgressionHandler(progressionService),
		RewardRuleHandler:    http.NewRewardRuleHandler(rewardRuleService),
		RewardProfileHandler: http.NewRewardProfileHandler(rewardProfileService, translators...),
	}

	return &CultivationContainer{
		CultivationHandlerGroup: handlerGroup,
		TraitOfferRepository:    traitOfferRepository,
		TraitOfferService:       traitOfferService,
		UserTraitRepository:     userTraitRepo,
		RewardProfileRepository: rewardProfileRepository,
		UserStatsRepo:           userStatsRepo,
		UserElementExpRepo:      userElementExpRepo,
		ElementRepo:             elementRepo,
		UserDifficultyStatsRepo: userDiffStatsRepo,
	}, nil
}
