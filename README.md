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

- **TCP:** plain, HTTP-shaped, TLS (no SNI / an allowed server name / a
  split ClientHello), SSH-shaped.
- **UDP:** plain, and shaped like DNS, NTP, QUIC, WireGuard, STUN.
- **Raw IP** (Linux, root): ICMP with a real payload, IP-in-IP (proto 4),
  6in4 (41), GRE (47), ESP/IPsec (50), and FakeTCP (a bare TCP segment).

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
# on the FOREIGN server (the peer), as root:
sudo neoscout post --code SC1.…

# on the IRAN server, as root:
sudo neoscout run <foreign-ip>
```

`run` prints the exact `post` command to paste on the foreign server, waits
for you to start it, then sends the suite and prints the result. The foreign
server's own terminal shows, live, what arrives there — so a one-way path
(upload works, replies are filtered) is visible on that side.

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

- It installs and runs entirely on its own; it does not read or change any
  NeoTunnel configuration.
- The responder opens every test port it can; a port already in use (443 by
  a panel, say) is reported as busy and that method is left untested rather
  than marked failed.
- Raw-IP methods need Linux and root; on other systems they are skipped and
  the TCP/UDP methods still run.

The tester's engine is the same one built into NeoTunnel's panel (the
"راه‌یاب" page); this repository packages it as a separate binary you can
drop onto a server on its own.

[NeoTunnel]: https://github.com/neoauroraproject/neotunnel
