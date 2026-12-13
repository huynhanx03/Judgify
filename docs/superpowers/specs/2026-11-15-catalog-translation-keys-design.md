# Catalog Translation Keys Design

## Intent

Make seeded display data multilingual with simple, readable keys. Store the i18n key in catalog `name` and `description` fields, then resolve it directly through the shared i18n client.

## Approaches

- **UUID-derived keys:** rejected because keys such as `element.<uuid>.name` are hard to read and require runtime key construction.
- **Keep display text and map by catalog code:** preserves a human-readable database fallback, but requires code columns or mapping logic for catalogs that do not have codes.
- **Store readable i18n keys in display fields (selected):** values such as `element.metal.name` and `element.metal.description` are explicit in catalog data. The response adapter passes that key directly to i18n, with no UUID-to-key mapping.

## Design

- Catalog `name` and `description` fields hold stable keys in the form `<entity>.<stable-slug>.<field>`, for example `element.metal.name`, `difficulty.easy.name`, and `trait.local_root_bone.description`.
- Stable slugs describe catalog identity and do not derive from Vietnamese display text or database UUIDs.
- `cultivation` owns element, level, rank, rarity, and trait translations. `problem` owns difficulty and tag translations. Domain names have no service prefix.
- Update `20261102000000_seed_catalog.sql` so seeded display fields store readable keys. Keep translated text in a separate later migration after `i18n_translations` exists. The user explicitly authorized changing the catalog seed migration; its checksum will change, so environments that already applied it must account for migration checksum drift.
- HTTP response adapters pass the stored key directly to the translation client wherever catalog labels are returned: catalog endpoints, nested problem/material responses, rankings, profile summaries, reward profiles, and onboarding trait offers. Ordinary user text is passed through unchanged. The SDK uses the selected locale and Vietnamese default locale; if a key has no translation in either locale, the raw key is the final fallback, so seed completeness must be verified.
- Preserve the row-based i18n schema, local cache, management API, and domain authorization behavior.

## Scope and verification

- Localize the current seeded catalog names and descriptions in both Vietnamese and English.
- Verify key-to-text mapping through each response boundary and verify the seed contains every referenced key for both locales.
- Validate migration order and Atlas checksums, and run the focused localization tests.
- Keep the website UI, user-authored content, and automatic translation out of scope.
