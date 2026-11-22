#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
api="$root/api"
mode="${1:-quality}"
verify_mode="${JUDGIFY_VERIFY_MODE:-development}"

fail() {
  echo "Go verification: $*" >&2
  exit 1
}

case "$verify_mode" in
  development|release) ;;
  *) fail "JUDGIFY_VERIFY_MODE must be development or release" ;;
esac

[[ -f "$api/go.mod" && -f "$api/go.sum" ]] || fail "API Go module is incomplete"
command -v go >/dev/null 2>&1 || fail "go is required"

case "$mode" in
  unit)
    coverage="$(mktemp "${TMPDIR:-/tmp}/judgify-go-coverage.XXXXXX")"
    authored="$(mktemp "${TMPDIR:-/tmp}/judgify-go-authored.XXXXXX")"
    cleanup() { rm -f -- "$coverage" "$authored"; }
    trap cleanup EXIT

    (cd "$api" && go test -count=1 -coverprofile="$coverage" ./...)
    grep -v -E '/internal/ent/generate/|/mocks/' "$coverage" >"$authored"
    [[ -s "$authored" ]] || fail "authored coverage profile is empty"

    total="$(cd "$api" && go tool cover -func="$authored" | awk '/^total:/ {gsub(/%/, "", $3); print $3}')"
    [[ "$total" =~ ^[0-9]+([.][0-9]+)?$ ]] || fail "could not read total coverage"

    if [[ "$verify_mode" == release ]]; then
      floor="${JUDGIFY_GO_COVERAGE_FLOOR_PERCENT:?release verification requires JUDGIFY_GO_COVERAGE_FLOOR_PERCENT}"
      awk -v actual="$total" -v floor="$floor" '
        BEGIN {
          if (floor !~ /^[0-9]+([.][0-9]+)?$/ || floor < 0 || floor > 100) exit 2
          if (actual + 0 < floor + 0) exit 1
        }
      ' || {
        status=$?
        if [[ "$status" -eq 2 ]]; then
          fail "coverage floor is malformed"
        fi
        fail "coverage ${total}% is below ${floor}%"
      }
    fi
    printf 'Go unit tests passed; API authored coverage=%s%% mode=%s\n' "$total" "$verify_mode"
    ;;

  race)
    (cd "$api" && go test -race -count=1 ./...)
    printf '%s\n' 'Go race tests passed'
    ;;

  quality)
    for command in go gofmt git; do
      command -v "$command" >/dev/null 2>&1 || fail "$command is required"
    done

    unformatted="$(find "$api" -type f -name '*.go' -not -path '*/vendor/*' -print0 | xargs -0 gofmt -l | LC_ALL=C sort)"
    [[ -z "$unformatted" ]] || {
      echo "Go verification: unformatted files in $api:" >&2
      printf '%s\n' "$unformatted" >&2
      exit 1
    }

    (
      cd "$api"
      go mod verify
      go mod tidy -diff
      go vet ./...
    )
    "$root/scripts/verify/generated.sh"

    if command -v golangci-lint >/dev/null 2>&1; then
      (cd "$api" && golangci-lint run --timeout=5m)
    elif [[ "$verify_mode" == release ]]; then
      fail "release verification requires golangci-lint"
    fi

    printf 'Go quality checks passed; mode=%s\n' "$verify_mode"
    ;;

  security)
    if command -v govulncheck >/dev/null 2>&1; then
      (cd "$api" && govulncheck ./...)
    elif [[ "$verify_mode" == release ]]; then
      fail "release verification requires govulncheck"
    fi
    printf 'Go security checks passed; mode=%s\n' "$verify_mode"
    ;;

  *)
    fail "usage: $0 {unit|race|quality|security}"
    ;;
esac
