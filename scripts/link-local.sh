#!/usr/bin/env bash
# Point the hts on PATH at this checkout.
# Undo: rerun the curl install script.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
INSTALL_DIR="${HTS_INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "$INSTALL_DIR"
if ! command -v go >/dev/null 2>&1; then
  echo "go is required to link a local build" >&2
  exit 1
fi
tmp="$INSTALL_DIR/.hts.new.$$"
rm -f "$INSTALL_DIR/hts"
CGO_ENABLED=0 go build -ldflags="-s -w" -o "$tmp" "$ROOT/cmd/hts"
chmod +x "$tmp"
if [[ "$(uname -s)" == "Darwin" ]]; then
  xattr -d com.apple.quarantine "$tmp" 2>/dev/null || true
  if command -v codesign >/dev/null 2>&1; then
    codesign --force -s - "$tmp" >/dev/null 2>&1 || true
  fi
fi
mv -f "$tmp" "$INSTALL_DIR/hts"
echo "hts → $INSTALL_DIR/hts (built from $ROOT)"
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "warning: $INSTALL_DIR is not on PATH — add it to your shell profile" >&2 ;;
esac
