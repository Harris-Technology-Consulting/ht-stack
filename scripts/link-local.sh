#!/usr/bin/env bash
# Point the hts on PATH at this checkout so local edits take effect immediately.
# Undo: rerun the curl install script.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
INSTALL_DIR="${HTS_INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "$INSTALL_DIR"
cat > "$INSTALL_DIR/hts" <<WRAP
#!/usr/bin/env bash
set -euo pipefail
exec bun "$ROOT/src/cli.ts" "\$@"
WRAP
chmod +x "$INSTALL_DIR/hts"
echo "hts → $ROOT (dev link)"
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "warning: $INSTALL_DIR is not on PATH — add it to your shell profile" >&2 ;;
esac
