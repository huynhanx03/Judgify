# Judgify Docker and test cleanup

## Intent

Make local infrastructure and backend test commands easier to understand and reuse. Integration tests use one PostgreSQL Testcontainer per `make test-integration` run, not one container per test. The suite migrates that database once before running the tagged tests.

## Design

- Add a focused `go-common/pkg/testutil/postgres` package with a suite-owned PostgreSQL container API that returns a connection URL and has an explicit close operation. Keep `containers.StartPostgres(t)` as a per-test convenience wrapper over it.
- Judgify's integration runner starts one PostgreSQL container through go-common, applies the checked-in migration chain once, runs only the PostgreSQL integration tests against the resulting DSN, then terminates the container. It does not rerun the full unit suite. The integration package list runs sequentially.
- Remove the integration-only Compose file and shell orchestration. Keep the regular local Compose stack; it still starts PostgreSQL for development.
- Keep production PostgreSQL settings, secrets, migrations, and the pinned production image Judgify-owned. Allow CI to pass its existing pinned verification image to the Testcontainers runner; local runs use go-common's shared PostgreSQL image constant.
- Make local Compose reuse the PostgreSQL service definition from `go-common/docker/postgres.yml`, while Judgify supplies its local database name, credentials, port, and volume. Extract the local Envoy service into a Judgify Compose fragment; Envoy routes and headers remain Judgify-owned.
- Keep `test-unit`, `test-race`, `test-integration`, and the single frontend test target. Unit tests produce and print authored Go coverage in the same invocation; race tests remain a separate run. Release coverage floors remain enforced.
- Keep CI test jobs independent and parallel, then report their outcomes in the test overview before quality and security gates. Preserve the final required gate and release verification.
- Remove unused Makefile aliases and redundant per-image overrides. Keep only values that carry build provenance or provide the go-common Docker build context.
- Do not run go-common's whole test suite from Judgify and do not commit these changes.

## Constraints and non-goals

- Do not change production database versions, secrets, migrations, or application behavior.
- A regular local Compose database remains available for `make run-local`; Testcontainers is only for the integration-test command.
- The integration runner owns the container lifecycle and does not leave test services running after success or failure.

## Acceptance

- go-common exposes a reusable suite-level PostgreSQL Testcontainers lifecycle API, and the existing per-test helper continues to work through it.
- One `make test-integration` invocation starts one PostgreSQL container, applies migrations once, runs only the tagged PostgreSQL integration tests, and reliably cleans up.
- Local Compose reuses go-common's PostgreSQL service fragment and has a separate local Envoy service fragment.
- `test-unit` reports coverage from one test run; `test-race` and the frontend test target stay separate.
- CI runs test tracks independently, reports the test overview before quality/security, and keeps all required merge gates intact.
