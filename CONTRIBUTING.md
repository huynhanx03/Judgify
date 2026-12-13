# Contributing to Judgify

Judgify is security-sensitive infrastructure: it authenticates users, makes
authorization decisions, stores contest state, and executes untrusted code.
Changes should preserve the documented boundaries even during local-only
development.

## Prerequisites

- Go 1.27.1
- Node.js 22.22.0 with npm lockfile installs
- Docker Engine with Compose and Buildx
- Atlas 1.0.0 for schema authoring/verification
- `golangci-lint`, `govulncheck`, and Make for the complete release gate
- a sibling `../go-common` checkout during local multi-module development

## Local setup

```sh
make local-setup
make run-local
```

`make local-setup` prepares local secrets, keys, and database data. `make
run-local` only builds and starts PostgreSQL, the API, website, and Envoy. Open
<http://localhost:8080>. Stop the stack with `docker compose down`; add
`--volumes` to reset its database.

## Architecture rules

- Keep business policy inside its domain; add reusable infrastructure only to
  domain-neutral `go-common` packages.
- PostgreSQL is canonical. Outbox and JetStream delivery must be idempotent and replayable;
  an acknowledged submission cannot depend on process memory.
- Schema changes are authored through Ent/Atlas and checked in as SQL. Runtime
  processes never call automatic schema creation.
- Every protected route has a named resource/action policy and is enforced on
  the server. UI capability checks improve UX but never replace authorization.
- Propagate `context.Context` and correlation IDs through HTTP, WebSocket,
  transactions, queue records, workers, and outbound calls. Logs must use
  bounded fields and must not contain secrets, source code, test data, SQL
  arguments, or raw external error bodies.
- Frontend feature code uses the canonical API/realtime clients, strict schema
  decoders, centralized API route builders, and the typed `i18n/` catalog (via
  `text()` or its stable `constants/text.ts` compatibility export). Do not add
  fake fallback data, browser token storage, SSE, or network polling.
- Preserve light/dark/system tokens, keyboard operation, visible focus,
  reduced-motion behavior, responsive layouts, and semantic labels.

See [`docs/BACKEND_GUIDE.md`](docs/BACKEND_GUIDE.md) and
[`docs/FRONTEND_GUIDE.md`](docs/FRONTEND_GUIDE.md) before introducing a new
pattern.

## Development checks

Use one focused command while working, then run the full gate before review:

```sh
make verify
```

The backend targets are `make test-unit`, `make test-race`, and
`make test-integration`. Run `make test-frontend` for the complete frontend
check. These are also the component commands called by CI.

`make verify` combines the routine checks. CI runs backend unit, race, quality,
and integration checks alongside one complete frontend verification command.
Cross-stack contracts, browser E2E, production image builds, and security scans
run as separate parallel checks. PRs into `release` also require the `Verify
release` check, which only passes when every CI track passes.

The scheduled/manual integration workflow covers encrypted backup/restore,
load, chaos, and resilience evidence. The release workflow additionally
requires a clean immutable source tree, digest-pinned image inventory, and
unsigned release evidence. Neither workflow publishes or deploys artifacts.
Destructive database, backup/restore, load, chaos, and release-evidence checks
require an isolated test environment and explicit acknowledgement variables;
never point them at production or a shared developer database.

Generated Ent and mock output must match its source. Do not manually repair
generated files; update schemas/interfaces and run the repository generation
targets, then inspect the diff.

## Pull requests

1. Branch from `main` and keep the change focused.
2. Document behavior, migration, compatibility, and operational impact.
3. Add failure/concurrency/security cases in addition to the happy path.
4. Run the relevant canonical gates and record any intentionally deferred
   environment-only evidence.
5. Fill in the pull-request template. Never include credentials, private logs,
   contestant source, hidden tests, or production data in an issue or PR.

Use conventional commit prefixes when the repository owner asks for commits.
Security findings follow [`SECURITY.md`](SECURITY.md), not public issues.
