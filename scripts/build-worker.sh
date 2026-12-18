#!/bin/sh
set -eu

app="${1:-}"

case "$app" in
  public|admin) ;;
  *)
    echo "Usage: $0 <public|admin>" >&2
    exit 1
    ;;
esac

cd "$(dirname "$0")/.."

# Workers Builds は corepack 経由で pnpm を動かす。corepack は今いるディレクトリの package.json の
# packageManager で版を選ぶので、frontend に入ってから呼ぶ。リポジトリの直下から --dir で呼ぶと、
# ビルド環境の既定の版で動き、packageManager の版と食い違って止まる。
(
  cd frontend
  pnpm install --frozen-lockfile
  pnpm run "build:$app"
)

cd backend

go tool workers-assets-gen -mode=go -o "build/$app"
mv "build/$app/worker.mjs" "build/$app/worker-runtime.mjs"

GOOS=js GOARCH=wasm go build \
  -trimpath \
  -buildvcs=false \
  -ldflags="-s -w" \
  -o "build/$app/app.wasm" \
  "./cmd/$app"
