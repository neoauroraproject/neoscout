// Command neoscout is a standalone connectivity tester that runs next to
// NeoTunnel without touching it. On a server that has turned "Iran access"
// — ping abroad is dead, yet some paths may still carry bytes — it sends a
// peer real traffic in every shape (noise, TLS with several names, DNS/NTP/
// QUIC/STUN shaped UDP, WireGuard, VXLAN, IPIP, GRE, 6to4, ESP, FakeTCP…) and reports which get through, each way, judged by bytes rather
// than by ping.
//
// It has two sides and no control channel of its own:
//
//	on the foreign server:  sudo neoscout post --code SC2.…
//	on the Iran server:     sudo neoscout run <foreign-ip>
//
// `run` prints the exact command to paste on the far server (it installs
// neoscout there and starts it), notices when it answers, then runs the
// suite. With no arguments it is a small menu that also offers the servers
// already added to NeoTunnel on this machine.
package main

import (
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
	"syscall"
	"time"

	"github.com/neoauroraproject/neoscout/scout"
)

const version = "0.2.0"

// installURL installs neoscout and runs it with the arguments given.
const installURL = "https://raw.githubusercontent.com/neoauroraproject/neoscout/main/install.sh"

// manualFor is how long the responder listens unless told otherwise: time
// enough to paste the command on the other server.
const manualFor = 900

func main() {
	var err error
	if len(os.Args) < 2 {
		if !isTerminal() {
			usage()
			os.Exit(2)
		}
		if err = menu(); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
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
	fmt.Print(`neoscout: which shapes of traffic still reach another server?

  sudo neoscout                 menu: pick a server or type its IP
  sudo neoscout run <ip>        test the path to a server (from the Iran server)
  sudo neoscout post --code …   answer a test (on the foreign server)
  neoscout code --src <ip>      mint a code up front, for scripts
  neoscout version

run flags:
  --per D       how long each method transfers (default 2s)
  --size N      bytes per frame (default 1200)
  --only a,b    only these methods (default: all)
  --seconds N   how long the other side listens (default 900)
  --code C      use a code from 'neoscout code' that is already answered
  --yes         start at once, without waiting for the other side to answer
`)
}

// ---------- run (initiator) ----------

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	seconds := fs.Int("seconds", manualFor, "how long the responder stays up")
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

	opts := scout.RunOptions{PerMethod: *per, FrameSize: *size}
	for _, s := range strings.Split(*only, ",") {
		if s = strings.TrimSpace(s); s != "" {
			opts.Only = append(opts.Only, s)
		}
	}
	return runTest(peerIP, "", *codeIn, *seconds, *yes, opts)
}

// runTest is a whole run toward peerIP (name, when it is a NeoTunnel
// server): hand out the command, wait for the answer, test, show, save.
func runTest(peerIP, name, code string, seconds int, now bool, opts scout.RunOptions) error {
	run, key := scout.NewRunID(), scout.NewKey()
	if code != "" {
		var err error
		if run, key, _, seconds, err = decodeCode(code); err != nil {
			return err
		}
	} else {
		if now {
			return fmt.Errorf("--yes needs --code: the other side must already be answering that code")
		}
		src, err := localIPTo(peerIP)
		if err != nil {
			return fmt.Errorf("could not find this server's address toward %s: %w", peerIP, err)
		}
		if ip := net.ParseIP(src); ip != nil && ip.IsPrivate() {
			if a := neotunnelAddress(); a != "" {
				src = a
			} else {
				fmt.Println(warnC("!"), "this server's address looks private ("+src+"); if it is behind NAT, use: neoscout code --src <public ip>")
			}
		}
		fmt.Println()
		fmt.Println(bold("Paste this on the other server (" + peerIP + "):"))
		fmt.Println("it installs neoscout there and starts it")
		fmt.Println()
		fmt.Println("  " + installCommand(encodeCode(run, key, src, seconds)))
		fmt.Println()
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if !now {
		fmt.Println(dim("Waiting for it to answer; the test then starts by itself. Enter starts it now, Ctrl+C quits."))
		if !waitAnswer(ctx, peerIP, run, key, time.Duration(seconds)*time.Second) {
			return fmt.Errorf("the other server did not answer")
		}
	}
	fmt.Println(accent("›"), "testing: real traffic in every shape…")
	res := scout.Run(ctx, peerIP, run, key, opts, nil)
	if ctx.Err() != nil {
		return fmt.Errorf("stopped")
	}
	res.Peer = name
	printResult(res)
	saveLast(res)
	return nil
}

// waitAnswer returns true when the responder answers or Enter is pressed.
func waitAnswer(ctx context.Context, peerIP string, run scout.RunID, key scout.Key, d time.Duration) bool {
	wctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	up, enter := make(chan bool, 1), make(chan struct{}, 1)
	go func() { up <- scout.Wait(wctx, peerIP, run, key) }()
	if isTerminal() {
		go func() {
			if _, err := stdin.ReadString('\n'); err == nil {
				enter <- struct{}{}
			}
		}()
	}
	select {
	case ok := <-up:
		if ok {
			fmt.Println(okC("✓"), "the other server answered")
		}
		return ok
	case <-enter:
		cancel()
		<-up
		return ctx.Err() == nil
	}
}

func installCommand(code string) string {
	return "sudo bash -c 'set -o pipefail; command -v curl >/dev/null || { apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl ca-certificates; }; " +
		"curl -fsSL " + installURL + " | sh -s -- post --code " + code + "'"
}

// ---------- code (mint one for scripted/two-step runs) ----------

func cmdCode(args []string) error {
	fs := flag.NewFlagSet("code", flag.ContinueOnError)
	src := fs.String("src", "", "the initiator's (Iran server's) public IP")
	seconds := fs.Int("seconds", manualFor, "how long the responder stays up")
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
	code := fs.String("code", "", "the SC2.… code that `run` printed")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *code == "" {
		return fmt.Errorf("give the code `run` printed: --code SC2.…")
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
	fmt.Printf("%s answering %s for up to %d minutes; it ends by itself after the test\n", okC("✓"), peerIP, (seconds+59)/60)
	if busy := post.Report().Busy; len(busy) > 0 {
		fmt.Println("ports already in use (not tested):", strings.Join(busy, ", "))
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	end := time.After(time.Duration(seconds) * time.Second)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-post.Fetched():
			time.Sleep(time.Second)
			fmt.Println("\n" + okC("✓") + " the test is over; its result is on the other server")
			printReport(post.Report())
			return nil
		case <-end:
			fmt.Println()
			printReport(post.Report())
			return nil
		case <-stop:
			fmt.Println()
			printReport(post.Report())
			return nil
		case <-tick.C:
			printLive(post.Report())
		}
	}
}

// ---------- the SC2 code ----------

type codeJSON struct {
	R string `json:"r"`
	K string `json:"k"`
	P string `json:"p"`
	S int    `json:"s"`
}

func encodeCode(run scout.RunID, key scout.Key, srcIP string, seconds int) string {
	b, _ := json.Marshal(codeJSON{R: run.String(), K: key.String(), P: srcIP, S: seconds})
	return "SC2." + base64.RawURLEncoding.EncodeToString(b)
}

func decodeCode(s string) (run scout.RunID, key scout.Key, peerIP string, seconds int, err error) {
	raw, ok := strings.CutPrefix(s, "SC2.")
	if !ok {
		return run, key, "", 0, fmt.Errorf("this code is not from this version of the tester; update both servers")
	}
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
