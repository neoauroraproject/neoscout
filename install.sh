#!/bin/sh
# Install neoscout into /usr/local/bin. Downloads the release binary for
# this machine's architecture. Run with sudo.
set -eu
REPO="neoauroraproject/neoscout"
DEST="${DEST:-/usr/local/bin}"
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
if [ "$OS" != "linux" ]; then
  echo "neoscout release binaries are built for Linux; on $OS build from source with: go build -o neoscout ./cmd/neoscout" >&2
  exit 1
fi
URL="https://github.com/$REPO/releases/latest/download/neoscout-linux-$ARCH"
TMP=$(mktemp)
echo "downloading $URL"
if command -v curl >/dev/null 2>&1; then
  curl -fsSL "$URL" -o "$TMP"
else
  wget -qO "$TMP" "$URL"
fi
chmod +x "$TMP"
mv "$TMP" "$DEST/neoscout"
echo "installed: $DEST/neoscout"
"$DEST/neoscout" version
