#!/bin/sh
# Install neoscout into /usr/local/bin, then run it with any arguments given:
#   curl -fsSL https://raw.githubusercontent.com/neoauroraproject/neoscout/main/install.sh | sudo sh
#   curl -fsSL …/install.sh | sudo sh -s -- post --code SC1.…
set -eu
# Under sudo-rs (Ubuntu 25.10 and later) a piped "sudo sh" is not the
# terminal's foreground: touching the terminal would stop it.
trap '' TTOU
REPO="neoauroraproject/neoscout"
DEST="${DEST:-/usr/local/bin}"
BASE="${NEOSCOUT_BASE:-https://github.com/$REPO/releases/latest/download}"
die() { echo "error: $*" >&2; exit 1; }

[ "$(uname -s)" = Linux ] || die "neoscout releases are for Linux; elsewhere: go build ./cmd/neoscout"
[ "$(id -u)" = 0 ] || die "run it as root (sudo)"
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "unsupported CPU $(uname -m) (amd64 and arm64 only)" ;;
esac

# A minimal Ubuntu 26.04 has neither curl nor wget, nor the certificates.
if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
  command -v apt-get >/dev/null 2>&1 || die "curl or wget is needed"
  echo "installing curl"
  apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl ca-certificates >/dev/null || die "could not install curl"
fi

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
# get URL FILE. The body goes through a pipe, since curl from snap may not
# write under /tmp itself. Errors are shown; an empty file is a failure.
get() {
  rm -f "$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 2 --connect-timeout 15 "$1" | cat > "$2"
    [ -s "$2" ] && return 0
    curl -4 -fsSL --noproxy '*' --retry 2 --connect-timeout 15 "$1" | cat > "$2"
    [ -s "$2" ] && return 0
  fi
  if command -v wget >/dev/null 2>&1; then
    wget -nv -T 20 -t 3 -O - "$1" | cat > "$2"
    [ -s "$2" ] && return 0
  fi
  return 1
}

NAME="neoscout-linux-$ARCH"
ok=1
echo "downloading $NAME"
if get "$BASE/$NAME" "$TMP/$NAME" && get "$BASE/SHA256SUMS" "$TMP/sums"; then
  sed 's/ \*/  /' "$TMP/sums" | grep " $NAME\$" > "$TMP/sum" && (cd "$TMP" && sha256sum -c sum >/dev/null 2>&1) || die "checksum mismatch: the download is damaged"
  mkdir -p "$DEST"
  chmod 0755 "$TMP/$NAME"
  mv -f "$TMP/$NAME" "$DEST/neoscout"
  chown 0:0 "$DEST/neoscout" 2>/dev/null || true
else
  ok=0
fi
if [ "$ok" = 0 ]; then
  [ -x "$DEST/neoscout" ] || die "download failed. Get $NAME.tar.gz on another machine from
  https://github.com/$REPO/releases/latest
copy it here, then: tar xzf $NAME.tar.gz && sudo ./$NAME/install-offline.sh"
  echo "download failed; using the neoscout already installed"
fi
echo "installed: $("$DEST/neoscout" version)"
if [ $# -gt 0 ]; then
  rm -rf "$TMP"
  exec "$DEST/neoscout" "$@"
fi
[ -d /etc/neotunnel ] && echo "NeoTunnel found: its servers are offered in the menu, and results show in its panel"
echo "start: sudo neoscout"
