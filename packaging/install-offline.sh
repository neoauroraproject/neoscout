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
# Copy beside, then rename: a neoscout that is running can't be written over.
cp "$BIN" "$DEST/.neoscout.new"
chmod 0755 "$DEST/.neoscout.new"
mv -f "$DEST/.neoscout.new" "$DEST/neoscout"
echo "installed: $("$DEST/neoscout" version)"
[ -d /etc/neotunnel ] && echo "NeoTunnel found: its servers are offered in the menu, and results show in its panel"
echo "start: sudo neoscout"
