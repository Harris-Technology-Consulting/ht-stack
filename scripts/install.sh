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


# A token is only needed if the repo is private. It comes from `gh` (which also honors GH_TOKEN),
# never from this script's own environment, and it never goes on a command line or into a URL:
# command lines show up in `ps`, and URLs get saved into .git/config.
token=""
if command -v gh >/dev/null 2>&1; then
  token="$(gh auth token 2>/dev/null || true)"
fi

auth_args=()
if [[ -n "$token" ]]; then
  (umask 077; printf 'Authorization: Bearer %s\n' "$token" > "$tmpdir/auth-header")
  auth_args=(-H "@$tmpdir/auth-header")
fi

echo "hts install: looking for ${asset} (${REPO}, ${VERSION})"

download_release() {
  local api json url
  if [[ "$VERSION" == "latest" ]]; then
    api="https://api.github.com/repos/${REPO}/releases/latest"
  else
    api="https://api.github.com/repos/${REPO}/releases/tags/${VERSION}"
  fi
  json="$(curl -fsSL ${auth_args[@]+"${auth_args[@]}"} -H "Accept: application/vnd.github+json" "$api" 2>/dev/null || true)"
  if [[ -z "$json" ]]; then
    return 1
  fi
  # Find this platform's asset in the release JSON. No python or jq needed.
  url="$(printf '%s' "$json" | grep -o "\"browser_download_url\": *\"[^\"]*/${asset}\"" | head -n 1 | sed -E 's/.*"(https[^"]*)"$/\1/' || true)"
  if [[ -z "$url" ]]; then
    return 1
  fi
  echo "hts install: downloading ${url##*/}"
  curl -fsSL ${auth_args[@]+"${auth_args[@]}"} "$url" -o "$tmpdir/$asset"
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
  # Let gh supply credentials when it is signed in; otherwise clone anonymously (public repo).
  if [[ -n "$token" ]]; then
    gh repo clone "$REPO" "$persist" -- --depth 1 --branch "$branch"
  else
    git clone --depth 1 --branch "$branch" "https://github.com/${REPO}.git" "$persist"
  fi


  (cd "$persist" && CGO_ENABLED=0 go build -ldflags="-s -w" -o "$tmpdir/hts-built" ./cmd/hts)
  install_binary "$tmpdir/hts-built"
  echo "hts install: installed binary to $INSTALL_DIR/hts"
  "$INSTALL_DIR/hts" version || true
}

print_footer() {
  case ":$PATH:" in
    *":$INSTALL_DIR:"*) ;;
    *) echo "hts install: $INSTALL_DIR is not on your PATH. Add it to your shell profile." >&2 ;;
  esac
  echo "hts install: next, run \`hts init\` in a repo. Help: \`hts --help\`"
  echo "hts install: to uninstall, run: rm -f \"$INSTALL_DIR/hts\" && rm -rf \"${HTS_HOME:-$HOME/.hts}\""
}

if download_release; then
  install_binary "$tmpdir/$asset"
  echo "hts install: installed binary to $INSTALL_DIR/hts"
  "$INSTALL_DIR/hts" version || true
else
  install_from_source
fi
print_footer
