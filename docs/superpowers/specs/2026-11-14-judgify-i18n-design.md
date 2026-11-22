# Judgify i18n Design

## Goal

Persist Judgify translations as ordinary rows, return localized seeded labels from the API, and expose authorized backend APIs for translation maintenance. The website management UI is deferred.

## Storage and runtime

- Use `go-common/pkg/i18n` with the Judgify PostgreSQL Ent driver and the service's existing process-local cache.
- Store one row per `(domain, key, locale, form)` in `i18n_translations`; keep text in a `TEXT` column.
- Keep plural `form` values (`zero`, `one`, `two`, `few`, `many`, `other`) so go-i18n can select locale-specific messages from named parameters and a count.
- Load translations lazily for the requested domain/key and cache only that key. Admin writes invalidate the local key; the configured TTL bounds staleness on other API instances.
- Keep database ownership and migrations in Judgify. The common package supplies the Ent schema mixin and PostgreSQL adapter.

## Domains and keys

- `cultivation` owns element, level, rank, rarity, and trait seed labels, matching `internal/cultivation`.
- `problem` owns difficulty and tag seed labels, matching `internal/problem`.
- Stable keys are stored directly in catalog display fields as `<entity>.<stable-slug>.<field>`, such as `element.metal.name`.
- A problem tag response can include an element; localization routes that field to the cultivation client instead of duplicating the translation row.

## Request behavior

- The frontend sends the selected locale in `Accept-Language`.
- A shared `go-common/pkg/i18n/gin` middleware supports configured locales, resolves `Accept-Language` once per request, and stores the locale in context. Judgify configures Vietnamese and English, defaulting to Vietnamese.
- HTTP response adapters translate only known seed display fields. If a key or translation is unavailable, the original database value is returned.
- API responses that vary by language include `Vary: Accept-Language`.
- The management API scopes authorization to the requested domain. It supports listing domains and entries, writing/deleting a row, and checking locale coverage.

## Out of scope

- Website translation management UI.
- Automatically translating user-authored problem, material, contest, or notification content.
- Redis/L2 caching, revision snapshots, draft/publish workflows, or duplicate per-entity translation columns.

## Acceptance

- The i18n schema migration runs before the catalog seed. The catalog seed stores readable i18n keys, and a separate translation seed inserts current Vietnamese and English values into their owning domains.
- Requests for English labels return English; missing/unsupported locales and missing rows fall back to Vietnamese source text.
- Plural translations select the right form and render named parameters.
- Translation API permissions are checked against the specific domain, and CRUD invalidates only the affected cached key.
- Go tests cover routing between domains, locale fallback, plural/parameter behavior, management authorization, and row persistence.
