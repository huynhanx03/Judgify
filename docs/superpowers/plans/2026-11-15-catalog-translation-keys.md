# Catalog Translation Keys Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Store readable translation keys in seeded catalog display fields and resolve them through Judgify's shared i18n client.

**Architecture:** Update the catalog seed migration so seeded `name`/`description` fields store readable keys. Keep translated text in a separate migration after the i18n table exists. HTTP adapters pass stored keys directly to i18n instead of deriving keys from UUIDs, including nested labels surfaced in material, profile, ranking, reward profile, and onboarding responses.

**Tech Stack:** Go, Gin, Ent, PostgreSQL, Atlas, `go-common/pkg/i18n`.

**Spec:** `docs/superpowers/specs/2026-11-15-catalog-translation-keys-design.md`

## Global Constraints

- The user authorized updating `20261102000000_seed_catalog.sql`; account for its checksum change if it has already been applied in an environment.
- Store keys as `<entity>.<stable-slug>.<field>`, for example `element.metal.name`.
- Use `cultivation` and `problem` as domains, with no service prefix.
- Keep models as plain data and localization in the localization/HTTP adapter layers.
- Preserve unrelated worktree changes.

## Review Focus

- A stored key has no `vi` or `en` row: the API falls back to the raw key; integration verification must find no uncovered seeded keys.
- A seeded key is sent to the wrong domain: localization tests must verify cultivation and problem routing.
- A catalog value is ordinary user-entered text, not a seeded key: translation failure must preserve that value.
- A translation backend returns an error: the response must retain its source value and remain successful.
- A response contains a nested element under a problem tag: the element name must resolve through `cultivation`, while the tag name resolves through `problem`.

---

### Task 1: Store readable catalog keys and seed translations separately

**Files:**
- Modify: `api/migration/20261102000000_seed_catalog.sql`
- Keep: `api/migration/20261101140000_create_i18n_translations.sql`
- Create: `api/migration/20261114000100_seed_catalog_translations.sql`
- Modify: `api/migration/atlas.sum`
- Test: `api/internal/problem/adapters/driven/db/catalog_translation_integration_test.go`
- Modify: `docs/superpowers/specs/2026-11-14-judgify-i18n-design.md`
- Modify: `docs/superpowers/plans/2026-11-14-judgify-i18n.md`

**Interfaces:**
- Migration order: `20261101132638_init.sql` → `20261101140000_create_i18n_translations.sql` → `20261102000000_seed_catalog.sql` → `20261114000100_seed_catalog_translations.sql`.
- The catalog seed stores stable keys in seeded `name` and `description` fields. The separate translation migration inserts each key's Vietnamese and English rows into `i18n_translations`.
- Entity slugs: existing `elements.code`, `rarities.code`, and `traits.code`; semantic stable slugs for difficulties, levels, ranks, and tags. Keys end with `.name` or `.description`.

- [x] Add `TestCatalogTranslationSeedPostgresCoversStoredKeys` in the integration DB package. After the migration runner applies the chain, assert there are 122 seeded name/description keys and each has both `vi` and `en` rows in the owning domain.
- [x] Run the focused HTTP localization tests before implementation and confirm they fail because UUID-derived lookup cannot resolve readable stored keys.
- [x] Convert the seeded catalog `name`/`description` values in `20261102000000_seed_catalog.sql` to readable keys and remove its appended UUID-key translation INSERT.
- [x] Insert the existing Vietnamese/English translations under readable keys in `20261114000100_seed_catalog_translations.sql`; end the INSERT with `ON CONFLICT DO NOTHING`.
- [x] Update the existing i18n design/plan docs to use readable stored keys, unprefixed domains, and the migration order.
- [x] Run Atlas hashing/validation and the integration runner. The fresh database applied all four migrations and the 122-key coverage test passed; the package still has four unrelated existing failures (three missing tenant scope and one duplicate difficulty level).

### Task 2: Resolve stored keys directly in HTTP responses

**Files:**
- Modify: `api/internal/localization/locale.go`
- Modify: `api/internal/localization/locale_test.go`
- Modify: `api/internal/cultivation/adapters/driver/http/catalog_localization.go`
- Modify: `api/internal/cultivation/adapters/driver/http/trait.go`
- Modify: `api/internal/problem/adapters/driver/http/catalog_localization.go`
- Create: `api/internal/problem/adapters/driver/http/localization_test.go`
- Modify: `api/internal/cultivation/adapters/driver/http/localization_test.go`
- Modify: `api/internal/cultivation/adapters/driver/http/ranking.go` and `reward_profile.go`
- Create: `api/internal/cultivation/adapters/driver/http/catalog_display_localization_test.go`
- Modify: `api/internal/material/adapters/driver/http/material.go`; create `catalog_localization_test.go`
- Modify: `api/internal/profile/adapters/driver/http/routes.go` and `handler_test.go`
- Modify: `api/internal/identity/adapters/driver/http/routes.go`; create `localization_test.go`
- Modify: `api/internal/di/cultivation.go`, `material.go`, and `wire.go`

**Interfaces:**
- Replace UUID-derived lookup with `LocalizeSeed(ctx context.Context, translator SeedTranslator, entity, key string) string`.
- Keep `SeedTranslator.TranslateSeed(ctx, entity, key, options)` and the existing `seedDomains` routing.
- When no translator is supplied or translation fails, return the stored field value unchanged.

- [x] Update `TestSeedTranslationRoutesByOwningDomainAndKeepsSourceFallback` to pass readable keys, verify the owning translator receives each key, and assert missing/empty translations return the stored key; the exact-key HTTP behavior failed before implementation, and the updated routing/fallback test now passes.
- [x] Update `TestPublicElementListUsesRequestedTranslation` so the service returns readable keys; assert the response contains localized name/description and the translator receives those exact keys; the test failed before implementation.
- [x] Add `TestLocalizeTagUsesKeysFromEachOwningDomain` with a problem tag key and nested cultivation element key; assert both values are translated and each key reaches the correct entity translator.
- [x] Change `locale.go` to pass stored keys directly to the translator; remove UUID parsing and key construction. Reject non-key-shaped user content before a lookup.
- [x] Update the cultivation and problem catalog response adapters to localize `name`/`description` fields directly, including nested rarity and element responses.
- [x] Localize seeded labels on all other API response paths: problem details, material details/search, rankings, reward profiles, profile summaries, and onboarding trait offers.
- [x] Run focused localization tests across cultivation, problem, material, profile, identity, and DI response boundaries; all pass. The whole problem HTTP package still has the pre-existing `TestCreateProblemSlugConflictReturnsSafeStructured409WithCID` failure.

### Task 3: Verify the final migration chain and focused behavior

**Files:**
- Verify: all files above.

- [x] Run `atlas migrate validate --dir file://migration`; the ordered migration chain and checksums validate.
- [x] Run `GOCACHE=/private/tmp/go-build-judgify-i18n go test ./internal/ent/migrate`; this existing package does not compile because `embeddedMigrations` is undefined in its tests.
- [x] Run `git diff --check`; no whitespace errors. Confirmed 244 separate translation rows (122 per locale) in the two unprefixed domains.
