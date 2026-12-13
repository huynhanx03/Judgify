package schema

import "regexp"

func catalogTranslationKey(domain, field string) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(domain) + `\.[a-z0-9_-]+(\.[a-z0-9_-]+)*\.` + field + `$`)
}
