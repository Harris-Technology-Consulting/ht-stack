#!/usr/bin/env bash
# HT Stack installer — public GitHub Releases (token optional).
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/Harris-Technology-Consulting/ht-stack/master/scripts/install.sh | bash
set -euo pipefail

REPO="${HTS_REPO:-Harris-Technology-Consulting/ht-stack}"
INSTALL_DIR="${HTS_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${HTS_VERSION:-latest}"
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="x64" ;;
  arm64|aarch64) ARCH="arm64" ;;
esac

asset="hts-${OS}-${ARCH}"
tmpdir="$(mktemp -d)"
cleanup() { rm -rf "$tmpdir"; }
trap cleanup EXIT


sign_macos() {
  local bin="$1"
  if [[ "$(uname -s)" == "Darwin" ]]; then
    xattr -d com.apple.quarantine "$bin" 2>/dev/null || true
    if command -v codesign >/dev/null 2>&1; then
      codesign --force -s - "$bin" >/dev/null 2>&1 || true
    fi
  fi
}

install_binary() {
  local src="$1"
  mkdir -p "$INSTALL_DIR"
  # Never overwrite an existing Mach-O in place — macOS kills it (Code Signature Invalid).
  local tmp="$INSTALL_DIR/.hts.new.$$"
  rm -f "$INSTALL_DIR/hts"
  cp "$src" "$tmp"
  chmod +x "$tmp"
  sign_macos "$tmp"
  mv -f "$tmp" "$INSTALL_DIR/hts"
}


token="${GH_TOKEN:-${GITHUB_TOKEN:-}}"
if [[ -z "$token" ]] && command -v gh >/dev/null 2>&1; then
  token="$(gh auth token 2>/dev/null || true)"
fi

api_auth=()
asset_auth=()
if [[ -n "$token" ]]; then
  api_auth=(-H "Authorization: Bearer ${token}" -H "Accept: application/vnd.github+json")
  asset_auth=(-H "Authorization: Bearer ${token}" -H "Accept: application/octet-stream")
else
  api_auth=(-H "Accept: application/vnd.github+json")
fi

echo "hts install: repo=${REPO} version=${VERSION} asset=${asset}"

download_release() {
  local api json url
  if [[ "$VERSION" == "latest" ]]; then
    api="https://api.github.com/repos/${REPO}/releases/latest"
  else
    api="https://api.github.com/repos/${REPO}/releases/tags/${VERSION}"
  fi
  json="$(curl -fsSL "${api_auth[@]}" "$api" 2>/dev/null || true)"
  if [[ -z "$json" ]]; then
    return 1
  fi
  # Prefer browser_download_url (public); fall back to API asset url (needs auth for private)
  url="$(printf '%s' "$json" | python3 -c "
import sys, json
r=json.load(sys.stdin)
for a in r.get('assets', []):
  if a.get('name') in ('${asset}', '${asset}.tar.gz'):
    print(a.get('browser_download_url') or a.get('url') or '')
    break
")"
  if [[ -z "$url" ]]; then
    return 1
  fi
  if [[ "$url" == https://api.github.com/* ]]; then
    curl -fsSL "${asset_auth[@]}" "$url" -o "$tmpdir/$asset"
  else
    curl -fsSL "$url" -o "$tmpdir/$asset"
  fi
}

install_from_source() {
  echo "hts install: no release asset found — building from source with Go"
  if ! command -v go >/dev/null 2>&1; then
    echo "hts install: go is required for source install (https://go.dev/dl/)" >&2
    exit 1
  fi
  if ! command -v git >/dev/null 2>&1; then
    echo "hts install: git is required for source install" >&2
    exit 1
  fi
  local persist="${HTS_HOME:-$HOME/.hts}/src"
  mkdir -p "$(dirname "$persist")"
  rm -rf "$persist"
  local branch="${HTS_BRANCH:-master}"
  local clone_url
  if [[ -n "$token" ]]; then
    clone_url="https://x-access-token:${token}@github.com/${REPO}.git"
  else
    clone_url="https://github.com/${REPO}.git"
  fi
  git clone --depth 1 --branch "$branch" "$clone_url" "$persist"


  (cd "$persist" && CGO_ENABLED=0 go build -ldflags="-s -w" -o "$tmpdir/hts-built" ./cmd/hts)
  install_binary "$tmpdir/hts-built"
  echo "hts install: installed binary to $INSTALL_DIR/hts"
  echo "hts install: ensure $INSTALL_DIR is on PATH"
  "$INSTALL_DIR/hts" version || true
}

if download_release; then
  install_binary "$tmpdir/$asset"
  echo "hts install: installed binary to $INSTALL_DIR/hts"
  "$INSTALL_DIR/hts" version || true
else
  install_from_source
fi
