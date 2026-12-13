# Shared Locale Middleware Design

## Goal

Use one reusable Go middleware to negotiate the request locale for Judgify and future Go services, while keeping translation lookup and response-field mapping in the application.

## Chosen approach

Put locale negotiation in `go-common/pkg/i18n/gin` and register it once on each API router. The middleware reads `Accept-Language`, selects from configured supported locales, adds `Vary: Accept-Language`, and stores the selected locale in request context for translators. Judgify keeps Vietnamese as its default and supports Vietnamese and English.

Envoy continues forwarding the request header. Envoy Lua/Wasm and the authorization check are not used for presentation locale negotiation; neither needs to know Judgify translation keys or response shapes.

## Behavior

- Match language preferences, including quality weights and regional variants, against configured supported locales.
- Ignore unsupported or zero-quality preferences and use the configured default if no supported preference remains.
- Reject invalid middleware configuration during router setup.
- Keep translation opt-in at known response fields; middleware only establishes the locale context.
- Preserve existing `Vary` values and avoid adding a duplicate `Accept-Language` token.

## Out of scope

- Parsing locale in Envoy or `ext_authz`.
- Translating whole JSON responses or user-authored content.
- Changing locale support or translation storage.
