//go:build integration

package db

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCatalogTranslationSeedPostgresCoversStoredKeys(t *testing.T) {
	ctx, database, _ := openTaxonomyPostgres(t)

	var catalogRows, invalidKeys, duplicateKeys, uncoveredKeys int
	err := database.QueryRowContext(ctx, `
		WITH catalog(domain, key) AS (
			SELECT 'cultivation', name FROM public.elements WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'cultivation', description FROM public.elements WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'problem', name FROM public.difficulties WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'problem', description FROM public.difficulties WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'cultivation', name FROM public.levels WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'cultivation', description FROM public.levels WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'cultivation', name FROM public.ranks WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'cultivation', description FROM public.ranks WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'problem', name FROM public.tags WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'cultivation', name FROM public.rarities WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'cultivation', description FROM public.rarities WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'cultivation', name FROM public.traits WHERE id::text LIKE '019c1234-abcd-7%'
			UNION ALL SELECT 'cultivation', description FROM public.traits WHERE id::text LIKE '019c1234-abcd-7%'
		)
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE key !~ '^(element|difficulty|level|rank|tag|rarity|trait)\.[a-z0-9_]+\.(name|description)$'),
			COUNT(*) - COUNT(DISTINCT (domain, key)),
			COUNT(*) FILTER (
				WHERE NOT EXISTS (
					SELECT 1 FROM public.i18n_translations AS vi
					WHERE vi.domain = catalog.domain AND vi.key = catalog.key
					  AND vi.locale = 'vi' AND vi.form = 'other'
				) OR NOT EXISTS (
					SELECT 1 FROM public.i18n_translations AS en
					WHERE en.domain = catalog.domain AND en.key = catalog.key
					  AND en.locale = 'en' AND en.form = 'other'
				)
			)
		FROM catalog
	`).Scan(&catalogRows, &invalidKeys, &duplicateKeys, &uncoveredKeys)
	require.NoError(t, err)
	require.Equal(t, 122, catalogRows, "all seeded display fields should store one readable key")
	require.Zero(t, invalidKeys, "seeded display fields should use the documented key format")
	require.Zero(t, duplicateKeys, "each seeded display field should own a distinct key")
	require.Zero(t, uncoveredKeys, "each stored key should have vi and en translations in its owning domain")
}
