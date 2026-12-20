#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIR="$ROOT/data/bin"
mkdir -p "$DIR"
ARCH="$(uname -m)"
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$ARCH" in
  arm64|aarch64) ARCH=aarch64 ;;
  x86_64|amd64) ARCH=x86_64 ;;
esac
case "$OS" in
  darwin) OS=macos ;;
  linux) OS=linux ;;
  *) echo "unsupported OS: $OS"; exit 1 ;;
esac
ASSET="obscura-${ARCH}-${OS}-stealth.tar.gz"
URL="https://github.com/h4ckf0r0day/obscura/releases/download/v0.2.9/${ASSET}"
TMP="$(mktemp)"
echo "Downloading $URL"
curl -L --retry 5 --retry-delay 2 -o "$TMP" "$URL"
tar -xzf "$TMP" -C "$DIR"
rm -f "$TMP"
# normalize binary name
if [[ ! -x "$DIR/obscura" ]]; then
  BIN="$(find "$DIR" -type f -name 'obscura' | head -n1)"
  if [[ -n "${BIN:-}" ]]; then
    mv "$BIN" "$DIR/obscura"
  fi
fi
chmod +x "$DIR/obscura"
"$DIR/obscura" --version || "$DIR/obscura" version || true
echo "Installed: $DIR/obscura"
