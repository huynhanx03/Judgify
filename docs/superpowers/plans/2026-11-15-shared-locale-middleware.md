# Shared Locale Middleware Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Move request locale negotiation into reusable go-common middleware and use it once at the Judgify API router.

**Architecture:** The go-common i18n package owns the locale context and Gin middleware. Judgify configures `vi` as default and `vi`/`en` as supported, while its response adapters continue translating only known catalog fields.

**Tech Stack:** Go, Gin, `golang.org/x/text/language`, go-common i18n.

**Spec:** `docs/superpowers/specs/2026-11-15-shared-locale-middleware-design.md`

## Global Constraints

- Envoy forwards `Accept-Language` without locale parsing.
- Locale negotiation runs once per API request, not in each handler or the auth check.
- Unsupported locale preferences fall back to the configured default (`vi` in Judgify).
- The middleware sets `Vary: Accept-Language` without deleting other `Vary` values.

## Review Focus

- Weighted and regional language preferences select the best supported locale; middleware tests exercise both.
- Malformed, unsupported, and `q=0` preferences fall back safely; middleware tests cover these cases.
- Invalid supported-locale configuration fails router construction; constructor tests cover this case.
- Existing `Vary` values survive and are not duplicated; middleware tests cover this case.

---

### Task 1: Shared middleware and Judgify wiring

**Files:**
- Create: `go-common/pkg/i18n/context.go`
- Create: `go-common/pkg/i18n/gin/locale.go`
- Test: `go-common/pkg/i18n/gin/locale_test.go`
- Modify: `go-common/pkg/i18n/client.go` only if context locale is resolved by the client.
- Modify: `Judgify/api/internal/infrastructure/router.go`
- Modify: `Judgify/api/internal/localization/locale.go`
- Test: existing Judgify localization and router tests.

**Interfaces:**
- Produces: `i18n.WithLocale(context.Context, string) context.Context`, `i18n.LocaleFromContext(context.Context) string`, and `i18ngin.NewLocaleMiddleware(i18ngin.LocaleConfig) (gin.HandlerFunc, error)`.

- [x] Add behavior tests for locale negotiation, context propagation, `Vary`, fallback, and invalid configuration; the initial run failed on the missing middleware API.
- [x] Implement context helpers and reusable Gin middleware in go-common.
- [x] Replace Judgify's private locale parser with the common middleware, preserving its `vi` default and `vi`/`en` support.
- [x] Update localization tests to exercise the common context and retain catalog translation fallback/routing assertions.
- [x] Run focused go-common and Judgify tests plus `git diff --check` in both repositories.
