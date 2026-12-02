#!/usr/bin/env bash
# Build hts release assets for the current (or given) platform.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) GOARCH="amd64"; ARCH="x64" ;;
  arm64|aarch64) GOARCH="arm64"; ARCH="arm64" ;;
  *) echo "unsupported arch: $ARCH" >&2; exit 1 ;;
esac

OUT_DIR="${OUT_DIR:-$ROOT/dist}"
NAME="hts-${OS}-${ARCH}"
mkdir -p "$OUT_DIR"

if ! command -v go >/dev/null 2>&1; then
  echo "go is required" >&2
  exit 1
fi

echo "building $NAME …"
CGO_ENABLED=0 GOOS="$OS" GOARCH="$GOARCH" go build -ldflags="-s -w" -o "$OUT_DIR/$NAME" ./cmd/hts
chmod +x "$OUT_DIR/$NAME"
if [[ "$OS" == "darwin" ]] && command -v codesign >/dev/null 2>&1; then
  codesign --force -s - "$OUT_DIR/$NAME" >/dev/null 2>&1 || true
fi
"$OUT_DIR/$NAME" version
echo "asset: $OUT_DIR/$NAME"
