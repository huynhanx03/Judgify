#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
renderer="${repo_root}/scripts/deploy/render-envoy.py"
template="${repo_root}/docker/infrastructure/envoy.yaml.tmpl"
output="$(mktemp)"
trap 'rm -f "$output"' EXIT

if python3 "$renderer" --template "$template" --output "$output" --host 'bad host' >/dev/null 2>&1; then
  echo "envoy renderer: accepted invalid hostname" >&2
  exit 1
fi
if python3 "$renderer" --template "$template" --output "$output" \
  --host 'judgify.example.com' --bff-host 'edge-bff:8010' >/dev/null 2>&1; then
  echo "envoy renderer: accepted a BFF address with a port in the host field" >&2
  exit 1
fi

python3 "$renderer" --template "$template" --output "$output" --host 'judgify.example.com' \
  --bff-host 'edge-bff.edge-bff.svc.cluster.local' \
  --authz-host 'judgify-api.judgify.svc.cluster.local' \
  --website-host 'judgify-website.judgify.svc.cluster.local' \
  --otel-host 'observability-alloy.observability.svc.cluster.local'
grep -Fq 'judgify.example.com' "$output"
grep -Fq 'address: edge-bff.edge-bff.svc.cluster.local, port_value: 8010' "$output"
grep -Fq 'sni: judgify-api.judgify.svc.cluster.local' "$output"
grep -Fq 'address: judgify-api.judgify.svc.cluster.local, port_value: 9000' "$output"
grep -Fq 'address: judgify-website.judgify.svc.cluster.local, port_value: 3000' "$output"
grep -Fq 'address: observability-alloy.observability.svc.cluster.local, port_value: 4317' "$output"
if grep -Eq '__JUDGIFY_(PUBLIC_HOST|BFF_HOST|AUTHZ_HOST|AUTHZ_SERVER_NAME|WEBSITE_HOST|OTEL_HOST)__' "$output"; then
  echo "envoy renderer: left an unresolved template value" >&2
  exit 1
fi
if ! grep -Fq 'pack_trace_reason: false' "$output"; then
  echo "envoy renderer: request IDs may be trace-mutated" >&2
  exit 1
fi
if ! grep -Fq 'preserve_external_request_id: false' "$output"; then
  echo "envoy renderer: browser request IDs may be trusted" >&2
  exit 1
fi
for header in forwarded x-forwarded-for x-forwarded-host x-forwarded-port x-forwarded-proto x-real-ip x-correlation-id x-judgify-admission; do
  if ! grep -Fq "remove: $header" "$output"; then
    echo "envoy renderer: client $header header is not sanitized" >&2
    exit 1
  fi
done
grep -Fq 'key: x-forwarded-proto, value: https' "$output"
grep -Fq 'key: x-forwarded-host, value: "%REQ(:AUTHORITY)%"' "$output"
grep -Fq 'key: x-forwarded-port, value: "443"' "$output"

echo "envoy renderer contract passed"
