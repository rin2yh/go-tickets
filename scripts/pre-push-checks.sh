#!/bin/sh
set -eu

root=$(git rev-parse --show-toplevel)
cd "$root"

# CI で落ちるものを push の前に手元で落とす。速く終わる検査から流し、E2E を最後にする。
echo "==> Checking lint, architecture, format and types"
mise run check

echo "==> Running unit tests"
mise run test

# 依存を変えたときだけ監査する。比べる相手は main との分岐点で、無ければ両方を監査する。
if base=$(git merge-base origin/main HEAD 2>/dev/null); then
  changed=$(git diff --name-only "$base" HEAD)
else
  changed="frontend/pnpm-lock.yaml
backend/go.mod"
fi
if printf '%s\n' "$changed" | grep -Eq '^frontend/(pnpm-lock\.yaml|pnpm-workspace\.yaml|(.+/)?package\.json)$'; then
  echo "==> Auditing frontend dependencies"
  mise run audit-frontend
fi
if printf '%s\n' "$changed" | grep -Eq '^(backend/go\.(mod|sum)|mise\.toml)$'; then
  echo "==> Auditing Go dependencies"
  mise run audit-backend
fi

echo "==> Building Workers and running Wrangler dry-runs"
mise run dry

echo "==> Preparing isolated local D1 for E2E"
if ! rg -q '^CLERK_SECRET_KEY=.+$' .dev.vars; then
  echo "Set CLERK_SECRET_KEY in .dev.vars to run the CI-equivalent E2E suite." >&2
  exit 1
fi
mise run ensure-check-in-key
mise run e2e-prepare

echo "==> Building Public Worker assets for E2E"
PUBLIC_EVENTS_JSON="$(cat frontend/e2e/fixtures/public-events.json)" mise run build-public

echo "==> Building Admin Worker assets for E2E"
mise run build-admin

echo "==> Running Playwright E2E tests"
(cd frontend && mise exec -- pnpm --filter @go-tickets/e2e test)
