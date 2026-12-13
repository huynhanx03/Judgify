package localization

import (
	"context"
	"fmt"

	"entgo.io/ent/dialect"
	"github.com/huynhanx03/go-common/pkg/common/cache"
	commoni18n "github.com/huynhanx03/go-common/pkg/i18n"
	i18nent "github.com/huynhanx03/go-common/pkg/i18n/ent"
	commonsettings "github.com/huynhanx03/go-common/pkg/settings"
)

// Components connects Judgify's database and cache to the shared i18n API.
type Components struct {
	Repository commoni18n.Repository
	Manager    *commoni18n.Manager
	Translator SeedTranslator
}

func New(ctx context.Context, driver dialect.Driver, localCache *cache.Cache) (*Components, error) {
	if ctx == nil || driver == nil || localCache == nil {
		return nil, commoni18n.ErrInvalidConfig
	}
	repository, err := i18nent.NewStore(driver)
	if err != nil {
		return nil, fmt.Errorf("create i18n repository: %w", err)
	}
	manager, err := commoni18n.NewManager(repository, localCache)
	if err != nil {
		return nil, fmt.Errorf("create i18n manager: %w", err)
	}
	cultivationClient, err := commoni18n.New(ctx, commonsettings.I18n{
		Domain: CultivationDomain, DefaultLocale: DefaultLocale,
	}, commoni18n.ClientConfig{Repository: repository, Cache: localCache})
	if err != nil {
		return nil, fmt.Errorf("create cultivation translation client: %w", err)
	}
	problemClient, err := commoni18n.New(ctx, commonsettings.I18n{
		Domain: ProblemDomain, DefaultLocale: DefaultLocale,
	}, commoni18n.ClientConfig{Repository: repository, Cache: localCache})
	if err != nil {
		return nil, fmt.Errorf("create problem translation client: %w", err)
	}
	statusClient, err := commoni18n.New(ctx, commonsettings.I18n{
		Domain: StatusDomain, DefaultLocale: DefaultLocale,
	}, commoni18n.ClientConfig{Repository: repository, Cache: localCache})
	if err != nil {
		return nil, fmt.Errorf("create status translation client: %w", err)
	}
	return &Components{
		Repository: repository,
		Manager:    manager,
		Translator: seedTranslator{cultivation: cultivationClient, problem: problemClient, status: statusClient},
	}, nil
}

type seedTranslator struct {
	cultivation Translator
	problem     Translator
	status      Translator
}

func (t seedTranslator) TranslateSeed(ctx context.Context, entity, key string, options commoni18n.Options) (commoni18n.Result, error) {
	domain, ok := seedDomains[entity]
	if !ok {
		return commoni18n.Result{}, commoni18n.ErrInvalidDefinition
	}
	var client Translator
	switch domain {
	case CultivationDomain:
		client = t.cultivation
	case ProblemDomain:
		client = t.problem
	case StatusDomain:
		client = t.status
	default:
		return commoni18n.Result{}, commoni18n.ErrInvalidDefinition
	}
	if client == nil {
		return commoni18n.Result{}, commoni18n.ErrInvalidConfig
	}
	return client.Translate(ctx, key, options)
}
