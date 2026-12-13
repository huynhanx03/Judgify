#!/usr/bin/env python3
"""Render the small allowlisted Envoy deployment template safely."""

from __future__ import annotations

import argparse
import re
from pathlib import Path

HOST_PATTERN = re.compile(
    r"^(?=.{1,253}$)[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$",
    re.IGNORECASE,
)
TOKENS = {
    "__JUDGIFY_PUBLIC_HOST__": "host",
    "__JUDGIFY_BFF_HOST__": "bff_host",
    "__JUDGIFY_AUTHZ_HOST__": "authz_host",
    "__JUDGIFY_AUTHZ_SERVER_NAME__": "authz_server_name",
    "__JUDGIFY_WEBSITE_HOST__": "website_host",
    "__JUDGIFY_OTEL_HOST__": "otel_host",
}


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--template", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--host", required=True)
    parser.add_argument("--bff-host", default="edge-bff")
    parser.add_argument("--authz-host", default="api")
    parser.add_argument("--authz-server-name")
    parser.add_argument("--website-host", default="website")
    parser.add_argument("--otel-host", default="alloy")
    return parser.parse_args()


def valid_host(value: str) -> bool:
    return bool(HOST_PATTERN.fullmatch(value))


def main() -> int:
    args = parse_args()
    values = {
        "host": args.host,
        "bff_host": args.bff_host,
        "authz_host": args.authz_host,
        "authz_server_name": args.authz_server_name or args.authz_host,
        "website_host": args.website_host,
        "otel_host": args.otel_host,
    }
    for name, value in values.items():
        if value != value.strip().lower() or not valid_host(value):
            raise SystemExit(f"Envoy {name.replace('_', ' ')} must be a canonical DNS name")
    source = args.template.read_text(encoding="utf-8")
    rendered = source
    for token, value_name in TOKENS.items():
        if source.count(token) != 1:
            raise SystemExit(f"Envoy template must contain exactly one {token} token")
        rendered = rendered.replace(token, values[value_name])
    if any(token in rendered for token in TOKENS):
        raise SystemExit("Envoy template retained an unresolved deployment token")
    args.output.parent.mkdir(mode=0o755, parents=True, exist_ok=True)
    args.output.write_text(rendered, encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
