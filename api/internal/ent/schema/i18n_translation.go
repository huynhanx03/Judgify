package schema

import (
	"entgo.io/ent"

	i18nent "github.com/huynhanx03/go-common/pkg/i18n/ent"
)

// I18nTranslation stores one key, locale, and plural form per row.
type I18nTranslation struct{ ent.Schema }

func (I18nTranslation) Mixin() []ent.Mixin {
	return []ent.Mixin{i18nent.TranslationMixin{}}
}
