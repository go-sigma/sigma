#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${SWAGGER_UI_VERSION:-5.36.0}"
OUT_DIR="${SWAGGER_UI_DIR:-$ROOT_DIR/web/public/swagger}"
TMP_DIR="$(mktemp -d)"

cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

curl -fsSL "https://github.com/swagger-api/swagger-ui/archive/refs/tags/v${VERSION}.tar.gz" \
  -o "$TMP_DIR/swagger-ui.tar.gz"
tar -xzf "$TMP_DIR/swagger-ui.tar.gz" -C "$TMP_DIR"

rm -rf "$OUT_DIR"
mkdir -p "$OUT_DIR"
cp -R "$TMP_DIR/swagger-ui-${VERSION}/dist/." "$OUT_DIR/"

sed -i.bak 's#url: "https://petstore.swagger.io/v2/swagger.json"#url: "swagger.json"#' \
  "$OUT_DIR/swagger-initializer.js"
rm -f "$OUT_DIR/swagger-initializer.js.bak"

cd "$ROOT_DIR"
go tool swag init --output "$OUT_DIR" --outputTypes json

# Keep an already-built local dist in sync so the running server can serve the
# assets immediately without rebuilding the web bundle.
DIST_DIR="$ROOT_DIR/web/dist"
if [ -d "$DIST_DIR" ]; then
  rm -rf "$DIST_DIR/swagger"
  cp -R "$OUT_DIR" "$DIST_DIR/swagger"
fi
