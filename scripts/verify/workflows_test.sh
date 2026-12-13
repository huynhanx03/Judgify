#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
workflows="$root/.github/workflows"
ci="$workflows/ci.yml"
integration="$workflows/integration.yml"
release="$workflows/release-evidence.yml"
labeler="$workflows/labeler.yml"

fail() {
  printf 'workflow contract failed: %s\n' "$*" >&2
  exit 1
}

require_literal() {
  local file="$1"
  local literal="$2"
  grep -Fq -- "$literal" "$file" || fail "$(basename "$file") is missing: $literal"
}

for file in "$ci" "$integration" "$release" "$labeler"; do
  [[ -s "$file" ]] || fail "missing workflow: $(basename "$file")"
  require_literal "$file" "permissions:"
  require_literal "$file" "contents: read"
  require_literal "$file" "persist-credentials: false"
  if grep -Fq 'pull_request_target:' "$file"; then
    fail "$(basename "$file") uses pull_request_target"
  fi
  while IFS= read -r action; do
    [[ "$action" =~ @([0-9a-f]{40})([[:space:]]|$) ]] ||
      fail "$(basename "$file") contains an unpinned action: $action"
  done < <(grep -E '^[[:space:]]*uses:[[:space:]]+' "$file")
done

for file in "$ci" "$integration" "$release"; do
  if grep -Eq '(^|[[:space:]])(contents|packages|actions|deployments|id-token|pull-requests):[[:space:]]+write' "$file"; then
    fail "$(basename "$file") grants a write permission"
  fi
done

require_literal "$labeler" 'pull-requests: write'
require_literal "$labeler" 'timeout-minutes: 5'
if grep -Eq '(^|[[:space:]])(contents|packages|actions|deployments|id-token):[[:space:]]+write' "$labeler"; then
  fail "labeler workflow grants a write permission beyond pull-request labels"
fi

for canonical_gate in \
  'test: [unit, race]' \
  'run: make test-${{ matrix.test }}' \
  'run: make test-integration' \
  'run: make test-frontend' \
  'make verify-go-quality' \
  'make verify-go-security' \
  'scripts/verify/frontend_e2e.sh' \
  'make verify-contracts' \
  'make verify-supply-chain' \
  'scripts/verify/migrations.sh --integration'; do
  require_literal "$ci" "$canonical_gate"
done
for ci_job in backend-tests backend-integration frontend cross-stack-e2e cross-stack-platform test-overview quality security final-gate verify-release; do
  require_literal "$ci" "${ci_job}:"
done
require_literal "$ci" 'branches: [main, develop, release]'
require_literal "$ci" 'needs: [backend-tests, backend-integration, frontend, cross-stack-e2e, cross-stack-platform]'
require_literal "$ci" 'needs: [test-overview]'
require_literal "$ci" 'needs: [quality]'
require_literal "$ci" 'name: Test overview'
require_literal "$ci" "github.base_ref == 'release'"
require_literal "$ci" 'name: Verify release'
require_literal "$ci" 'syft'
require_literal "$ci" 'grype'
require_literal "$ci" 'gitleaks'
require_literal "$ci" 'cancel-in-progress: true'
require_literal "$ci" '@sha256:'

for file in "$ci" "$integration" "$release"; do
  if grep -Eq '^[[:space:]]+repository:' "$file"; then
    fail "$(basename "$file") checks out a secondary repository"
  fi
  require_literal "$file" 'sh scripts/prepare-dependencies.sh'
done

if grep -Fq 'test-common:' "$root/Makefile"; then
  fail 'Makefile still exposes the removed test-common target'
fi

require_literal "$integration" 'workflow_dispatch:'
require_literal "$integration" 'cancel-in-progress: false'
require_literal "$integration" 'environment: judgify-integration'
require_literal "$integration" 'runs-on: [self-hosted, linux, x64, judgify-integration]'
require_literal "$integration" 'DESTROY_ONLY_JUDGIFY_RESTORE_TEST_DATABASES'
require_literal "$integration" 'LOAD_ONLY_JUDGIFY_TEST'
require_literal "$integration" 'CHAOS_ONLY_JUDGIFY_TEST'
require_literal "$integration" 'JUDGIFY_CHAOS_DRIVER'
require_literal "$integration" 'JUDGIFY_CHAOS_MARKER_FILE'
require_literal "$integration" 'JUDGIFY_CHAOS_VOLUME'
require_literal "$integration" 'JUDGIFY_WS_UNREAD_TOPIC'
require_literal "$integration" 'if-no-files-found: error'
require_literal "$integration" 'retention-days: 30'

require_literal "$release" 'workflow_dispatch:'
require_literal "$release" 'environment: judgify-release-evidence'
require_literal "$release" 'runs-on: [self-hosted, linux, x64, judgify-release]'
require_literal "$release" 'GENERATE_UNSIGNED_RELEASE_EVIDENCE'
require_literal "$release" 'JUDGIFY_RELEASE_IMAGES_FILE'
require_literal "$release" 'make verify-release'
require_literal "$release" 'make release-evidence'
require_literal "$release" 'if-no-files-found: error'
require_literal "$release" 'retention-days: 30'
if grep -Eq '(^|[[:space:]])(cosign|gh[[:space:]]+release|docker[[:space:]]+push|scripts/deploy/)' "$release"; then
  fail "release-evidence workflow must not sign, publish, or deploy"
fi

printf '%s\n' 'workflow permissions, pinning, isolation, gates, and evidence retention verified'
