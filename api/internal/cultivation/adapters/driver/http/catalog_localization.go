package http

import (
	"context"

	"github.com/huynhanx03/judgify/internal/localization"
)

func localizeCatalog(ctx context.Context, translator localization.SeedTranslator, entity, name, description string) (string, string) {
	return localization.LocalizeSeed(ctx, translator, entity, name),
		localization.LocalizeSeed(ctx, translator, entity, description)
}
