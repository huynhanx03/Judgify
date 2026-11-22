# Local Observability Stack

## Intent

Run Judgify's local traces, metrics, and logs tools with Docker Compose so Envoy, the API, and the worker can send telemetry to a local UI.

## Current state

- Envoy already exports OTLP gRPC to `alloy:4317`.
- API and worker export OTLP when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.
- API and worker expose Prometheus metrics on private probe listeners at `127.0.0.1:9090` and `127.0.0.1:9091` in local config.
- The shared logger writes to stdout and can add a rotating JSON file. Its context-aware API already attaches `trace_id` and `span_id` when the active span is present in the log context.
- Infrastructure Compose currently starts PostgreSQL and Envoy, but no telemetry services.

## Selected approach

Use five local services:

1. Alloy receives OTLP from Envoy and local Go processes, then exports traces to Tempo.
2. Tempo stores traces on a local named volume.
3. Prometheus scrapes service metrics.
4. Loki stores structured application logs.
5. Grafana is provisioned with Tempo, Prometheus, and Loki data sources.

Keep API and website as host-run services. Keep published monitoring ports bound to `127.0.0.1`; Envoy reaches Alloy through Compose DNS. Add the telemetry service definitions and their configs under `docker/infrastructure`, and start them through the existing infrastructure Compose workflow.

Add a logger output setting with two mutually exclusive choices: `stdout` and `otlp`. `stdout` preserves the current console output. `otlp` makes the OpenTelemetry Logs SDK with a bounded batch processor the only application log sink; it sends OTLP logs to Alloy, which batches and forwards them through Loki's native OTLP ingestion endpoint. The API/worker use the existing OTLP endpoint setting for logs and traces. In `otlp` mode, disable stdout and file output, flush during logger shutdown, and do not fall back to another sink when the collector is unavailable. Carry the active request context into the OTLP log record so trace/span identity is preserved as native trace context.

## Alternatives considered

- Alloy + Tempo + Grafana only: simplest, but no metrics or centralized logs.
- Alloy + Tempo + Prometheus + Grafana: adds metrics, but does not centralize application logs.
- Alloy + Tempo + Prometheus + Loki + Grafana: selected to search traces, metrics, and logs in one UI.

## Scope

- Local development only; this is not a production deployment topology.
- No changes to trace sampling, application instrumentation, or production Envoy configuration.
- Do not expose monitoring UIs or OTLP ports outside localhost.
- Retain telemetry data in named volumes; normal Compose down preserves it.
- The async OTLP log sink lowers synchronous output work but adds record conversion, queue memory, and batch delay. A full queue or process crash can lose pending logs; log loss is preferred over blocking application requests.

## Open implementation detail

Prometheus runs in a container, while API and worker run on the host. Their local metrics listeners currently bind only to loopback, which a regular Compose container cannot scrape through the host gateway. Prometheus cannot scrape API/worker metrics until those listeners become host-reachable. The implementation must either expose the local probe listeners on a host-reachable address or preserve loopback privacy and omit those scrape targets. No listener binding change is included until this is resolved.
