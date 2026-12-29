#!/usr/bin/env bash
# Two-sided standalone test of neoscout on a real kernel. hub = Iran server
# (initiator), edge = foreign peer (responder), joined by a veth link. No
# NeoTunnel, no pairing — neoscout runs on its own. Two path conditions:
#   open    nothing filtered.
#   access  ICMP + raw tunnelling protocols dropped on the path, TCP/UDP kept.
# Usage (root): e2e.sh /path/to/neoscout-linux-amd64
set -euo pipefail
BIN=$(realpath "${1:?usage: e2e.sh <neoscout binary>}")
H=ns-hub E=ns-edge HI=192.0.2.1 EI=192.0.2.2
pass(){ printf '\033[32mPASS\033[0m %s\n' "$*"; }
fail(){ printf '\033[31mFAIL\033[0m %s\n' "$*"; cat /tmp/sc.out 2>/dev/null; exit 1; }
cleanup(){ set +e; [ -f /tmp/post.pid ] && kill "$(cat /tmp/post.pid)" 2>/dev/null; for n in $H $E; do ip netns del $n 2>/dev/null; done; }
trap cleanup EXIT
for m in nf_tables nft_compat ip_gre sit ipip tun esp4 xfrm_user; do modprobe $m 2>/dev/null || true; done
ip netns add $H; ip netns add $E
ip link add vh netns $H type veth peer name ve netns $E
ip -n $H addr add $HI/24 dev vh; ip -n $E addr add $EI/24 dev ve
for n in $H $E; do ip -n $n link set lo up; done
ip -n $H link set vh up; ip -n $E link set ve up

grade(){ grep -E "^  $1 " /tmp/sc.out | head -1; }
scenario(){ # name
  code=$(ip netns exec $H "$BIN" code --src $HI --seconds 40)
  ip netns exec $E "$BIN" post --code "$code" >/tmp/post.out 2>&1 & echo $! >/tmp/post.pid
  sleep 1
  ip netns exec $H "$BIN" run $EI --code "$code" --yes --per 400ms --size 400 >/tmp/sc.out 2>&1 || true
  kill "$(cat /tmp/post.pid)" 2>/dev/null || true; sleep 0.3
  cat /tmp/sc.out
}

echo "== open =="
scenario
grep -q "best path a tunnel can carry" /tmp/sc.out || fail "open: no usable path"
for m in tcp-plain tcp-tls-sni udp-dns icmp gre; do grade "$m" | grep -Eq "stable|usable" || fail "open: $m not passing ($(grade "$m"))"; done
pass "open: TCP, UDP, ICMP-with-payload and GRE all pass; tunnel recommended"

echo "== Iran-access (ICMP + raw protos dropped on the path) =="
ip netns exec $H nft -f - <<NFT || fail "nft install"
table inet acc {
  chain out {
    type filter hook output priority -300; policy accept;
    ip daddr $EI icmp type echo-request drop
    ip daddr $EI meta l4proto { 4, 41, 47, 50 } drop
  }
}
NFT
scenario
grep -q "best path a tunnel can carry" /tmp/sc.out || fail "access: no usable TCP path"
for m in tcp-plain tcp-tls-sni; do grade "$m" | grep -Eq "stable|usable" || fail "access: $m should pass ($(grade "$m"))"; done
for m in icmp gre ipip 6in4; do grade "$m" | grep -Eq "nothing" || fail "access: $m should be dead ($(grade "$m"))"; done
ip netns exec $H nft delete table inet acc
pass "access: ICMP/GRE/IPIP/6in4 dead, TCP still passes, tunnel recommended"
echo; pass "neoscout e2e complete"
