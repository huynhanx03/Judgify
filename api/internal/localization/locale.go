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
	StatusDomain      = "status"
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
	"status":     StatusDomain,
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
	parts := strings.Split(key, ".")
	if len(parts) < 3 || parts[0] != entity {
		return false
	}
	if last := parts[len(parts)-1]; last != "name" && last != "description" {
		return false
	}
	for _, part := range parts[1 : len(parts)-1] {
		if part == "" {
			return false
		}
		for _, char := range part {
			if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '_' && char != '-' {
				return false
			}
		}
	}
	return len(key) <= 128
}
