package localization

import (
	"context"
	"strings"

	"github.com/huynhanx03/go-common/pkg/i18n"
)

const (
	DefaultLocale     = "vi"
	CultivationDomain = "cultivation"
	ProblemDomain     = "problem"
)

// Translator is the small part of the i18n SDK used by HTTP response adapters.
type Translator interface {
	Translate(context.Context, string, i18n.Options) (i18n.Result, error)
}

// SeedTranslator routes seeded fields to the translation domain that owns them.
type SeedTranslator interface {
	TranslateSeed(context.Context, string, string, i18n.Options) (i18n.Result, error)
}

var seedDomains = map[string]string{
	"element":    CultivationDomain,
	"level":      CultivationDomain,
	"rank":       CultivationDomain,
	"rarity":     CultivationDomain,
	"trait":      CultivationDomain,
	"difficulty": ProblemDomain,
	"tag":        ProblemDomain,
}

// LocalizeSeed translates a key stored in the catalog and keeps it as a safe
// fallback when the translation is absent or unavailable.
func LocalizeSeed(ctx context.Context, translator SeedTranslator, entity, key string) string {
	if translator == nil || !validSeedKey(entity, key) {
		return key
	}
	locale := i18n.LocaleFromContext(ctx)
	if locale == "" {
		locale = DefaultLocale
	}
	result, err := translator.TranslateSeed(ctx, entity, key, i18n.Options{Locale: locale})
	if err != nil || result.Text == "" {
		return key
	}
	return result.Text
}

func validSeedKey(entity, key string) bool {
	if _, ok := seedDomains[entity]; !ok {
		return false
	}
	keyEntity, remainder, ok := strings.Cut(key, ".")
	if !ok || keyEntity != entity {
		return false
	}
	slug, field, ok := strings.Cut(remainder, ".")
	if !ok || strings.Contains(field, ".") || (field != "name" && field != "description") {
		return false
	}
	for _, char := range slug {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '_' {
			return false
		}
	}
	return slug != ""
}
