// Command neoscout is a standalone connectivity tester that runs next to
// NeoTunnel without touching it. On a server that has turned "Iran access"
// — ping abroad is dead, yet some paths may still carry bytes — it sends a
// peer real traffic in every shape (plain, TLS with an allowed name, DNS/
// NTP/QUIC/WireGuard/STUN shaped UDP, and raw ICMP/IP-in-IP/GRE/ESP/
// FakeTCP) and reports which get through, each way, judged by bytes rather
// than by ping.
//
// It has two sides and no control channel of its own:
//
//	on the foreign server:  sudo neoscout post --code SC1.…
//	on the Iran server:     sudo neoscout run <foreign-ip>
//
// `run` prints the exact `post` command to paste on the far server, waits
// for you to start it, then runs the suite.
package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"time"

	"github.com/neoauroraproject/neoscout/scout"
)

const version = "0.1.0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(os.Args[2:])
	case "post":
		err = cmdPost(os.Args[2:])
	case "code":
		err = cmdCode(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Println("neoscout", version)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`neoscout — standalone connectivity tester for NeoTunnel servers

  On the FOREIGN server:   sudo neoscout post --code SC1.…
  On the IRAN server:      sudo neoscout run <foreign-ip>

Commands:
  run <foreign-ip>   test every shape of traffic to the foreign server
  post --code …      run the responder (use the code 'run' prints)
  code --src <ip>    mint a code up front (for scripted/two-step runs)
  version            print the version

run flags:
  --seconds N   how long the responder must stay up (default 90)
  --per D       how long each method transfers (default 2s)
  --size N      bytes per frame (default 1200)
  --only a,b    only these methods (default: all)
  --yes         do not wait for Enter before sending
`)
}

// ---------- run (initiator) ----------

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	seconds := fs.Int("seconds", 90, "how long the responder stays up")
	per := fs.Duration("per", 2*time.Second, "per-method transfer time")
	size := fs.Int("size", 1200, "bytes per frame")
	only := fs.String("only", "", "comma-separated method names")
	yes := fs.Bool("yes", false, "do not wait for Enter")
	codeIn := fs.String("code", "", "reuse a code from `neoscout code` instead of minting one")
	// The IP may come before or after the flags: pull the first bare token
	// out as the IP, then parse the rest as flags (Go's flag package stops
	// at the first non-flag, so it can't do this on its own).
	peerIP := ""
	var rest []string
	for _, a := range args {
		if peerIP == "" && !strings.HasPrefix(a, "-") {
			peerIP = a
			continue
		}
		rest = append(rest, a)
	}
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if peerIP == "" {
		return fmt.Errorf("give the foreign server's IP: neoscout run <ip>")
	}
	if net.ParseIP(peerIP) == nil {
		return fmt.Errorf("%q is not an IP address", peerIP)
	}
	if runtime.GOOS == "linux" && os.Geteuid() != 0 {
		fmt.Println("note: not root — the raw methods (ICMP, GRE, IPIP, ESP, FakeTCP) will be skipped. Run with sudo to include them.")
	}

	var run scout.RunID
	var key scout.Key
	if *codeIn != "" {
		var cs int
		var derr error
		run, key, _, cs, derr = decodeCode(*codeIn)
		if derr != nil {
			return derr
		}
		if cs > 0 {
			*seconds = cs
		}
	} else {
		src, e := localIPTo(peerIP)
		if e != nil {
			return fmt.Errorf("could not find this server's address toward %s: %w", peerIP, e)
		}
		run, key = scout.NewRunID(), scout.NewKey()
		code := encodeCode(run, key, src, *seconds)
		fmt.Println("Run this on the FOREIGN server (" + peerIP + "), as root:")
		fmt.Println()
		fmt.Println("    sudo neoscout post --code " + code)
		fmt.Println()
		if !*yes {
			fmt.Print("Once the responder is up over there, press Enter here to start… ")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
	}

	opts := scout.RunOptions{PerMethod: *per, FrameSize: *size}
	for _, s := range strings.Split(*only, ",") {
		if s = strings.TrimSpace(s); s != "" {
			opts.Only = append(opts.Only, s)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*seconds)*time.Second+time.Minute)
	defer cancel()
	fmt.Println("testing… (sending real traffic in every shape)")
	// No control channel: upload is judged by the return path; the far
	// server's own terminal shows the authoritative tally live.
	res := scout.Run(ctx, peerIP, run, key, opts, nil)
	printResult(res, peerIP)
	return nil
}

// ---------- code (mint one for scripted/two-step runs) ----------

func cmdCode(args []string) error {
	fs := flag.NewFlagSet("code", flag.ContinueOnError)
	src := fs.String("src", "", "the initiator's (Iran server's) public IP")
	seconds := fs.Int("seconds", 90, "how long the responder stays up")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if net.ParseIP(*src) == nil {
		return fmt.Errorf("give the Iran server's public IP: neoscout code --src <ip>")
	}
	fmt.Println(encodeCode(scout.NewRunID(), scout.NewKey(), *src, *seconds))
	return nil
}

// ---------- post (responder) ----------

func cmdPost(args []string) error {
	fs := flag.NewFlagSet("post", flag.ContinueOnError)
	code := fs.String("code", "", "the SC1.… code that `run` printed")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *code == "" {
		return fmt.Errorf("give the code `run` printed: --code SC1.…")
	}
	if runtime.GOOS == "linux" && os.Geteuid() != 0 {
		fmt.Println("note: not root — some low ports and the raw methods can't be served. Run with sudo for a full test.")
	}
	run, key, peerIP, seconds, err := decodeCode(*code)
	if err != nil {
		return err
	}
	ip, err := parseAddr(peerIP)
	if err != nil {
		return err
	}
	post, err := scout.StartPost(scout.PostConfig{Run: run, Key: key, Peer: ip, Duration: time.Duration(seconds) * time.Second})
	if err != nil {
		return err
	}
	defer post.Stop()
	fmt.Printf("responder up for %ds, answering only %s\n", seconds, peerIP)
	if busy := post.Report().Busy; len(busy) > 0 {
		fmt.Println("ports already in use (not tested):", strings.Join(busy, ", "))
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	end := time.After(time.Duration(seconds) * time.Second)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-end:
			fmt.Println()
			printReport(post.Report())
			return nil
		case <-stop:
			fmt.Println("\nstopped.")
			printReport(post.Report())
			return nil
		case <-tick.C:
			printLive(post.Report())
		}
	}
}

// ---------- the SC1 code ----------

type codeJSON struct {
	R string `json:"r"`
	K string `json:"k"`
	P string `json:"p"`
	S int    `json:"s"`
}

func encodeCode(run scout.RunID, key scout.Key, srcIP string, seconds int) string {
	b, _ := json.Marshal(codeJSON{R: run.String(), K: key.String(), P: srcIP, S: seconds})
	return "SC1." + base64.RawURLEncoding.EncodeToString(b)
}

func decodeCode(s string) (run scout.RunID, key scout.Key, peerIP string, seconds int, err error) {
	raw := strings.TrimPrefix(s, "SC1.")
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil {
		return run, key, "", 0, fmt.Errorf("bad code")
	}
	var c codeJSON
	if json.Unmarshal(b, &c) != nil {
		return run, key, "", 0, fmt.Errorf("bad code")
	}
	if run, err = scout.ParseRunID(c.R); err != nil {
		return
	}
	if key, err = scout.ParseKey(c.K); err != nil {
		return
	}
	return run, key, c.P, c.S, nil
}

// ---------- helpers ----------

func localIPTo(peer string) (string, error) {
	c, err := net.Dial("udp", net.JoinHostPort(peer, "9"))
	if err != nil {
		return "", err
	}
	defer c.Close()
	host, _, _ := net.SplitHostPort(c.LocalAddr().String())
	return host, nil
}

func parseAddr(s string) (netip.Addr, error) {
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("bad initiator IP %q in code", s)
	}
	return ip.Unmap(), nil
}

var gradeLabel = map[scout.Grade]string{
	scout.GradeNone:   "—  nothing",
	scout.GradeOneWay: "→  one way",
	scout.GradeCut:    "x  cut",
	scout.GradeStable: "✓  stable",
	scout.GradeFast:   "✓✓ usable",
}

func printResult(res scout.RunResult, peerIP string) {
	fmt.Printf("\nScout to %s — %.1fs\n", peerIP, res.Took)
	fmt.Printf("  %-16s %-34s %-7s %-7s %-11s %s\n", "method", "shape", "up", "down", "grade", "speed")
	for _, m := range res.Methods {
		speed := ""
		if m.Mbps > 0 {
			speed = fmt.Sprintf("%.1f Mbps", m.Mbps)
		} else if m.Err != "" {
			speed = m.Err
		}
		fmt.Printf("  %-16s %-34s %-7s %-7s %-11s %s\n",
			m.Name, clip(m.Title, 34), tally(m.Up, m.UpCount), tally(m.Down, m.DownCount), gradeLabel[m.Grade], speed)
	}
	fmt.Println()
	for _, n := range res.Notes {
		fmt.Println(" ", n)
	}
	if res.Best != "" {
		fmt.Println("best path a tunnel can carry:", res.Best)
	} else {
		fmt.Println("no shape got through both ways with a tunnel to build.")
	}
}

func tally(ok bool, n uint32) string {
	if !ok {
		return "·"
	}
	return fmt.Sprintf("%d", n)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func printLive(r scout.Report) {
	var live []string
	for _, m := range scout.Catalog {
		if s := r.Seen[m.Name]; s.Count > 0 {
			live = append(live, fmt.Sprintf("%s=%d", m.Name, s.Count))
		}
	}
	if len(live) == 0 {
		fmt.Println("  waiting… nothing has arrived yet")
		return
	}
	fmt.Println("  arrived:", strings.Join(live, " "))
}

func printReport(r scout.Report) {
	fmt.Println("What arrived on this server:")
	any := false
	for _, m := range scout.Catalog {
		s := r.Seen[m.Name]
		if s.Count == 0 {
			continue
		}
		any = true
		fmt.Printf("  %-16s %6d frames  %d bytes\n", m.Name, s.Count, s.Bytes)
	}
	if !any {
		fmt.Println("  nothing arrived from the other server.")
	}
}
