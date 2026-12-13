package http

import (
	"context"

	"github.com/huynhanx03/judgify/internal/localization"
)

func localizeDifficulty(ctx context.Context, translator localization.SeedTranslator, response *DifficultyResponse) {
	if response == nil {
		return
	}
	response.Name = localization.LocalizeSeed(ctx, translator, "difficulty", response.Name)
	response.Description = localization.LocalizeSeed(ctx, translator, "difficulty", response.Description)
}

func localizeTag(ctx context.Context, translator localization.SeedTranslator, response *TagResponse) {
	if response == nil {
		return
	}
	response.Name = localization.LocalizeSeed(ctx, translator, "tag", response.Name)
	for _, element := range response.Elements {
		if element != nil {
			element.Name = localization.LocalizeSeed(ctx, translator, "element", element.Name)
		}
	}
}
