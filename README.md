# Judgify

Judgify is a single-tenant online judge for DSA practice, programming contests,
reproducible code evaluation, learning content, and cultivation-style learner
progression. The public product and administration console share one typed API,
one authorization model, and one realtime WebSocket transport.

## Product capabilities

- Versioned problems, taxonomy, statements, test groups, immutable testsets,
  checker profiles, language runtimes, publication, archive, and rollback.
- Idempotent submissions, JetStream dispatches, durable attempts/judgements, isolated execution,
  capability-aware workers, cancellation/rejudge, and realtime verdict updates.
- Contest registration, announcements, clarifications, standings, rating runs,
  rerating, participant visibility rules, and replayable realtime updates.
- Password and OAuth authentication, protected browser sessions, recovery-contact
  lifecycle, session/device management, audit history, and Ent-backed Casbin
  role/policy administration.
- Learning materials with versioned render artifacts, publication lifecycle,
  search, related content, and privacy-safe view accounting.
- Server-owned cultivation catalogs, durable onboarding trait offers, immutable
  reward facts, progression, rankings, and administrative catalogs.
- Notification inbox/campaigns, operational controls, health/readiness, bounded
  metrics, correlation-aware logs, encrypted backup/restore, and N/N-1 rollout.

All browser-facing Vietnamese copy is centralized so another locale can be
introduced without rewriting components. Light, dark, and system themes use the
same tokenized design system across public and admin routes.

## Architecture

```mermaid
flowchart LR
    Browser["Next.js web + admin"] --> Ingress["TLS ingress"]
    Ingress --> BFF["Go BFF"]
    BFF --> API["Go API role"]
    Ingress --> Web["Next.js standalone role"]
    API --> DB[("PostgreSQL system of record")]
    API --> WS["Authorized WebSocket hub"]
    API --> Outbox["Transactional outbox"]
    Outbox --> NATS["NATS JetStream"]
    NATS --> Worker["Go judge worker role"]
    Worker --> DB
    Worker --> Sandbox["Dedicated rootless sandbox daemon"]
```

The backend is a modular monolith with explicit API, worker, and migration
roles. PostgreSQL is canonical; JetStream durably delivers dispatch and domain
events, while PostgreSQL keeps execution attempts and reconciliation state.
API processes never receive a Docker socket. Browser realtime uses short-lived authenticated tickets,
bounded queues, replay cursors, and resynchronization rather than SSE or network
polling.

## Technology

- Go 1.27.1, Gin, Ent, Casbin with the Ent adapter, PostgreSQL 18
- Next.js 16, React 19, TypeScript, Tailwind CSS 4
- `go-common` lifecycle, health, security, observability, WebSocket, outbox,
  inbox, and JetStream packages
- Docker/Compose for local and single-host production topology

Only focused packages are imported from the sibling `go-common` module. Local
development uses the sibling working tree; release source must reference an
immutable published version and contain no filesystem replace.

## Repository layout

```text
api/        Go commands, domain modules, Ent schema, migrations, and Dockerfile
website/    Next.js application, browser contracts, and Dockerfile
docker/     Sandbox image and shared infrastructure configuration
deploy/     Single-host production topology, role bootstrap, and runbook
scripts/    Migration, verification, backup, restore, rollout, and smoke tools
test/       Load, chaos, rollout, and backup/restore evidence scenarios
docs/       Architecture guides plus approved design and execution plans
```

## Local development

Prepare the local environment, migrate the database, and create the local admin:

```sh
make local-setup
```

This copies the env templates, generates a JWT secret and key pair, then
starts PostgreSQL, applies migrations (including the baseline catalog data),
and creates the local admin.

To build and start the server stack:

```sh
# Start observability-platform first; it creates the shared local telemetry network.
make run-local
```

The local observability stack lives in the separate `observability-platform`
repository. Start it first, then start Judgify:

```sh
cd ../observability-platform
cp .env.example .env
# Set GRAFANA_ADMIN_PASSWORD in .env, then:
make up
cd ../Judgify
make run-local
```

It listens on Grafana `localhost:3301` and local OTLP `localhost:14319`/`14320`,
leaving the previous Judgify monitor's ports available during migration.
Judgify's API and Envoy containers send telemetry to Alloy over the shared
`observability_telemetry` Docker network. `api/.env.example` and
`api/config/local.yaml` use the host OTLP ports when running the API directly.

Open <http://localhost:8080>. This command builds and starts PostgreSQL, NATS
JetStream, Temporal, the API, website, and Envoy; it does not rerun migrations.
The Temporal UI is available at <http://localhost:8233>. Start the local BFF
from the sibling `go-bff` checkout so `/api/*` and `/ws` follow the same path as
the deployed stack:

```sh
cd ../go-bff
LISTEN_ADDR=0.0.0.0:8010 BFF_UPSTREAM_URL=http://127.0.0.1:8000 go run ./cmd/edge-bff
```

The API's port 8000 is published to loopback only for this host-run BFF. Stop
the stack with `docker compose down`; add `--volumes` to reset the database. After
resetting volumes, run `make local-setup` again. Local settings
live in `api/config/local.yaml`; the local admin is `admin` / `judgify-local-admin`.
The API reads `config/<GO_ENV>.yaml`; if `GO_ENV` is unset, it uses
`config/local.yaml`. `server.mode` controls development or production behavior.
Production uses the templates under `deploy/`.

## Verification and release

Focused checks are available through the component Make targets:

```sh
make test-unit
make test-race
make test-integration
make test-frontend
make verify
make verify-release
```

`make verify` runs the regular backend, integration, frontend, contract, and
dependency checks. `make verify-release` adds release coverage, migration, and
packaging checks. `make release-evidence` is a separate manual step that needs
the approved image inventory and evidence settings; it does not publish or
deploy anything.

Production is not started with the local Compose file. Follow
[`deploy/README.md`](deploy/README.md) for topology, release manifest approval,
database roles, rootless sandboxing, probes, backup/restore, deployment, and
rollback.

## Project guides

- [`docs/BACKEND_GUIDE.md`](docs/BACKEND_GUIDE.md)
- [`docs/FRONTEND_GUIDE.md`](docs/FRONTEND_GUIDE.md)
- [`SECURITY.md`](SECURITY.md)
- [`CONTRIBUTING.md`](CONTRIBUTING.md)

Judgify is licensed under the [MIT License](LICENSE).
