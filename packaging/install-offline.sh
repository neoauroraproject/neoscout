#!/bin/sh
# Offline installer: copies the neoscout binary that sits next to this
# script into /usr/local/bin. No network needed. Run with sudo.
#   tar xzf neoscout-linux-amd64.tar.gz
#   sudo ./neoscout-linux-amd64/install-offline.sh
set -eu
DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
BIN="$DIR/neoscout"
[ -f "$BIN" ] || { echo "neoscout binary not found next to this script ($BIN)" >&2; exit 1; }
DEST="${DEST:-/usr/local/bin}"
mkdir -p "$DEST"
cp "$BIN" "$DEST/neoscout"
chmod 0755 "$DEST/neoscout"
echo "installed: $DEST/neoscout"
"$DEST/neoscout" version
