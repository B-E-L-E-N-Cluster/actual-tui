#!/bin/sh
# actual-tui installer.
#   curl -fsSL https://raw.githubusercontent.com/B-E-L-E-N-Cluster/actual-tui/main/install.sh | sh
#
# Downloads the prebuilt binary for your OS/arch from the latest GitHub Release
# and installs it onto your PATH. Set ACTUAL_TUI_VERSION=vX.Y.Z to pin a version.
set -eu

REPO="B-E-L-E-N-Cluster/actual-tui"
BIN="actual-tui"

err() { echo "error: $*" >&2; exit 1; }

# --- detect platform -------------------------------------------------------
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux)  os=linux  ;;
  darwin) os=darwin ;;
  *) err "unsupported OS '$os' — install with: go install github.com/$REPO/cmd/actual-tui@latest" ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64)  arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) err "unsupported architecture '$arch' — install with: go install github.com/$REPO/cmd/actual-tui@latest" ;;
esac

command -v curl >/dev/null 2>&1 || err "curl is required"
command -v tar  >/dev/null 2>&1 || err "tar is required"

# --- resolve version -------------------------------------------------------
version="${ACTUAL_TUI_VERSION:-}"
if [ -z "$version" ]; then
  version=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
    | grep '"tag_name"' | head -1 | sed -E 's/.*"tag_name": *"([^"]+)".*/\1/')
fi
[ -n "$version" ] || err "could not determine the latest release (is there a published release yet?)"

archive="${BIN}_${os}_${arch}.tar.gz"
url="https://github.com/$REPO/releases/download/$version/$archive"

# --- download & extract ----------------------------------------------------
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
echo "Downloading $BIN $version ($os/$arch)…"
curl -fsSL "$url" -o "$tmp/$archive" || err "download failed: $url"
tar -xzf "$tmp/$archive" -C "$tmp" || err "failed to extract $archive"
[ -f "$tmp/$BIN" ] || err "binary '$BIN' not found in archive"
chmod +x "$tmp/$BIN"

# --- choose install dir ----------------------------------------------------
if [ -w "/usr/local/bin" ]; then
  dest="/usr/local/bin"
else
  dest="$HOME/.local/bin"
  mkdir -p "$dest"
fi

echo "Installing to $dest/$BIN"
if [ -w "$dest" ]; then
  mv "$tmp/$BIN" "$dest/$BIN"
elif command -v sudo >/dev/null 2>&1; then
  sudo mv "$tmp/$BIN" "$dest/$BIN"
else
  err "cannot write to $dest (no sudo); set a writable dir or run as root"
fi

echo ""
echo "✅ Installed $($dest/$BIN --version 2>/dev/null || echo "$BIN $version")"

# PATH hint
case ":$PATH:" in
  *":$dest:"*) ;;
  *) echo "⚠️  $dest is not on your PATH. Add it, e.g.:  export PATH=\"$dest:\$PATH\"" ;;
esac

# --- official CLI dependency ----------------------------------------------
if ! command -v actual >/dev/null 2>&1; then
  echo ""
  echo "ℹ️  actual-tui delegates data operations to the official Actual CLI, which isn't installed."
  echo "    Install it (requires Node.js 18+):  npm install -g @actual-app/cli"
fi

echo ""
echo "Next:  $BIN login --server https://your-actual-server"
