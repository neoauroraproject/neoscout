# neoscout

A small, standalone **connectivity tester** that runs next to [NeoTunnel]
on the same server without touching it. It answers one question for a
server that has turned *"Iran access"* — reaches inside the country but no
longer abroad — **which shapes of traffic still reach the other server, and
in which direction**, judged by real bytes rather than by ping.

Ping (ICMP) is never the test. Many servers in this state still carry a
plain TCP connection to a foreign peer while ICMP and the usual tunnelling
protocols are dropped. neoscout sends the peer real, signed traffic in every
shape and counts what actually arrives, each way.

## What it tries

36 methods, each with its real shape from the first byte on and nothing but
encrypted noise after it:

- **TCP:** noise (on 443, on another port, in tiny pieces), WebSocket, SSH,
  TLS (no SNI / a foreign name / an Iranian name / another port / the
  ClientHello split over two packets or two records).
- **UDP:** noise (on 443, on a high port, with decoy packets), DNS, QUIC,
  DTLS, STUN, NTP, WireGuard (also after noise), VXLAN, GENEVE, L2TPv3.
- **Raw IP** (Linux, root): IPIP, 6to4, SIT, GRE, GRETAP, EoIP, L2TPv3,
  ESP/IPsec, FakeTCP, ICMP with real data, and IPIP and GRE with noise inside.

Each method is graded **nothing → one way → cut → stable → usable**, and the
ones that get through name the NeoTunnel tunnel that carries traffic the same
way (e.g. *TLS + allowed name* → a `tlsmux` tunnel with that SNI, *DNS* →
NeoObfs with the `dns` carrier, *FakeTCP* → NeoObfs with the `faketcp`
carrier).

## How it works

Two sides, no control channel of its own. Every frame is signed with a key
unique to the run, so the far side counts only genuine frames — a stray
packet, or the kernel's own echo of an ICMP probe, is never mistaken for a
pass.

```
# on the IRAN server
sudo neoscout
```

The menu lists the servers already added to NeoTunnel on that machine, or
takes an IP. It then prints one command to paste on the foreign server, which
installs neoscout there and starts it. The test begins by itself as soon as
that side answers, and the result is a table. The foreign side ends by itself.

The far server's own count is read back over whichever TCP method got through,
so an upload whose replies are lost shows as *one way*. If no TCP method
passes, only that server's terminal knows what arrived.

For scripts: `neoscout run <ip>`, `neoscout post --code …`,
`neoscout code --src <ip>`.

## Install

Run it with `sudo` on both servers so the raw-IP methods and the well-known
ports are included.

### Offline (for a cut-off / Iran-access server)

The Iran server usually can't reach GitHub, so install from a tarball:

1. On any machine **with** internet, open the
   [latest release](https://github.com/neoauroraproject/neoscout/releases/latest)
   and download the tarball for the server's CPU —
   `neoscout-linux-amd64.tar.gz` (most VPSes) or `neoscout-linux-arm64.tar.gz`.
2. Copy it to the server (scp, rsync, a USB stick…).
3. On the server:

   ```sh
   tar xzf neoscout-linux-amd64.tar.gz
   sudo ./neoscout-linux-amd64/install-offline.sh
   ```

That copies the `neoscout` binary into `/usr/local/bin`. The binary is fully
static — no other files, no network, nothing else to install.

### Online (where GitHub is reachable)

```sh
curl -fsSL https://raw.githubusercontent.com/neoauroraproject/neoscout/main/install.sh | sudo sh
```

### From source (Go 1.25+)

```sh
go build -o neoscout ./cmd/neoscout
```

## Notes

- It works on its own. When NeoTunnel is on the same server it reads (never
  changes) its server list for the menu, and leaves its last result in
  `/var/lib/neoscout/last.json`, which NeoTunnel's panel shows.
- Ports in use on the foreign server (443 by a panel, 22 by sshd) are tested
  all the same. UDP is read off the network card. For TCP, a temporary
  nftables rule brings only the test's own connections (from the Iran
  server's address, source ports 61000-61999) to neoscout, and an iptables
  rule lets them in; programs on those ports are not touched, and the rules
  go away when the test ends. Without nftables a stand-in port is used.
- Both servers need the same version.
- Raw-IP methods need Linux and root; on other systems they are skipped and
  the TCP/UDP methods still run.

The tester's engine is the same one built into NeoTunnel's panel (the
"راه‌یاب" page); this repository packages it as a separate binary you can
drop onto a server on its own.

[NeoTunnel]: https://github.com/neoauroraproject/neotunnel
