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

row(){ grep -F "│ $1 " /tmp/sc.out | head -1; }
want(){ row "$1" | grep -Fq "$2" || fail "$3: '$1' should be '$2', got: $(row "$1")"; }
# The interactive flow: run prints the command, the responder starts later
# with the code in it, and the test must begin by itself.
scenario(){
  ip netns exec $H "$BIN" run $EI --per 400ms --size 400 </dev/null >/tmp/sc.out 2>&1 & rp=$!
  for _ in $(seq 20); do grep -q 'SC2\.' /tmp/sc.out && break; sleep 0.2; done
  code=$(grep -o 'SC2\.[A-Za-z0-9_-]*' /tmp/sc.out | head -1)
  [ -n "$code" ] || fail "no command printed"
  sleep 1
  ip netns exec $E "$BIN" post --code "$code" >/tmp/post.out 2>&1 & echo $! >/tmp/post.pid
  wait $rp || fail "run failed"
  for _ in $(seq 20); do kill -0 "$(cat /tmp/post.pid)" 2>/dev/null || break; sleep 0.2; done
  kill -0 "$(cat /tmp/post.pid)" 2>/dev/null && fail "the responder did not end by itself"
  cat /tmp/sc.out
}

echo "== open, with tcp/443 taken on the far server =="
ip netns exec $E python3 -m http.server 443 >/dev/null 2>&1 & web=$!
sleep 0.5
scenario
for m in "WebSocket over HTTP" "TLS, foreign name" "UDP, like DNS" "WireGuard" "VXLAN" "ICMP with real data" "GRE (proto 47)" "IPIP, noise inside" "FakeTCP"; do want "$m" "✓ passes" open; done
ip netns exec $E nft list tables | grep -q neoscout && fail "firewall rules were left behind"
grep -q "best for a tunnel" /tmp/sc.out || fail "open: nothing recommended"
[ -s /var/lib/neoscout/last.json ] || fail "last run was not saved"
kill $web
pass "open: everything passes, a port in use included, and no rule is left behind"

echo "== Iran access: ICMP and raw protocols dropped; UDP replies lost on the way back =="
ip netns exec $H nft -f - <<NFT || fail "nft install"
table inet acc {
  chain out {
    type filter hook output priority -300; policy accept;
    ip daddr $EI icmp type echo-request drop
    ip daddr $EI meta l4proto { 4, 41, 47, 50 } drop
  }
  chain in {
    type filter hook input priority -300; policy accept;
    ip saddr $EI meta l4proto udp drop
  }
}
NFT
scenario
for m in "TCP, noise" "TLS, foreign name"; do want "$m" "✓ passes" access; done
for m in "ICMP with real data" "GRE (proto 47)" "IPIP (proto 4)" "6to4 (proto 41)"; do want "$m" "✕ blocked" access; done
want "UDP, like DNS" "→ one way" access
grep -q "best for a tunnel" /tmp/sc.out || fail "access: nothing recommended"
pass "access: raw dead, UDP seen as one way through the in-band tally, TCP recommended"
echo; pass "neoscout e2e complete"
