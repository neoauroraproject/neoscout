package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/neoauroraproject/neoscout/scout"
)

var stdin = bufio.NewReader(os.Stdin)

func isTerminal() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

var color = func() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0 && os.Getenv("NO_COLOR") == ""
}()

func paint(code, s string) string {
	if !color {
		return s
	}
	return "\033[" + code + "m" + s + "\033[0m"
}
func bold(s string) string   { return paint("1", s) }
func dim(s string) string    { return paint("2", s) }
func accent(s string) string { return paint("38;5;208", s) }
func okC(s string) string    { return paint("38;5;78", s) }
func warnC(s string) string  { return paint("38;5;221", s) }

// ---------- menu ----------

func menu() error {
	fmt.Println()
	fmt.Println(accent("  ◆ neoscout"), dim(version+"  which traffic still gets through?"))
	fmt.Println()
	servers := neotunnelServers()
	if len(servers) > 0 {
		fmt.Println("  " + bold("Servers in NeoTunnel"))
	}
	for i, s := range servers {
		fmt.Printf("  %s %s  %s\n", accent(fmt.Sprintf("%2d", i+1)), pad(s.Name, 18), dim(s.Address))
	}
	fmt.Printf("  %s %s\n", accent(" r"), "answer a test (this is the foreign server)")
	fmt.Printf("  %s %s\n\n", accent(" q"), "quit")
	for {
		if len(servers) > 0 {
			fmt.Print("  Number, or the other server's IP: ")
		} else {
			fmt.Print("  The other server's IP: ")
		}
		line, err := stdin.ReadString('\n')
		if err != nil {
			return nil
		}
		line = strings.TrimSpace(line)
		if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(servers) {
			return runTest(servers[n-1].Address, servers[n-1].Name, "", manualFor, false, scout.RunOptions{})
		}
		switch {
		case line == "q" || line == "Q":
			return nil
		case line == "r" || line == "R":
			fmt.Print("  Code (SC2.…): ")
			c, err := stdin.ReadString('\n')
			if err != nil {
				return nil
			}
			return cmdPost([]string{"--code", strings.TrimSpace(c)})
		case net.ParseIP(line) != nil:
			return runTest(line, "", "", manualFor, false, scout.RunOptions{})
		case line != "":
			fmt.Println(warnC("  !"), "not a number from the list, nor an IP")
		}
	}
}

// ---------- NeoTunnel on this machine ----------

type ntServer struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

type ntState struct {
	Address string     `json:"address"`
	Peers   []ntServer `json:"peers"`
}

// neotunnelStates reads (never writes) the state of every NeoTunnel
// instance here; it needs root, and finds nothing without it.
func neotunnelStates() []ntState {
	files, _ := filepath.Glob("/etc/neotunnel*/state.json")
	var out []ntState
	for _, f := range files {
		var st ntState
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &st) == nil {
			out = append(out, st)
		}
	}
	return out
}

func neotunnelServers() []ntServer {
	var out []ntServer
	seen := map[string]bool{}
	for _, st := range neotunnelStates() {
		for _, p := range st.Peers {
			if net.ParseIP(p.Address) != nil && !seen[p.Address] {
				seen[p.Address] = true
				out = append(out, p)
			}
		}
	}
	return out
}

func neotunnelAddress() string {
	for _, st := range neotunnelStates() {
		if net.ParseIP(st.Address) != nil {
			return st.Address
		}
	}
	return ""
}

// lastFile is where NeoTunnel's panel looks for the last run made here.
const lastFile = "/var/lib/neoscout/last.json"

func saveLast(res scout.RunResult) {
	if os.Geteuid() != 0 {
		return
	}
	b, err := json.Marshal(res)
	if err != nil || os.MkdirAll(filepath.Dir(lastFile), 0o755) != nil {
		return
	}
	tmp := lastFile + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, lastFile) == nil && len(neotunnelStates()) > 0 {
		fmt.Println(dim("  Also in NeoTunnel's panel: Servers → راه‌یاب"))
	}
}

// ---------- the result ----------

func pad(s string, n int) string {
	if w := utf8.RuneCountInString(s); w < n {
		return s + strings.Repeat(" ", n-w)
	}
	return s
}
func lpad(s string, n int) string {
	if w := utf8.RuneCountInString(s); w < n {
		return strings.Repeat(" ", n-w) + s
	}
	return s
}

func verdict(m scout.MethodResult) (string, func(string) string) {
	if m.Skipped {
		return "? port busy", warnC
	}
	if m.Lossy && m.Grade >= scout.GradeStable {
		return "~ lossy", warnC
	}
	switch m.Grade {
	case scout.GradeFast, scout.GradeStable:
		return "✓ passes", okC
	case scout.GradeCut:
		return "! gets cut", warnC
	case scout.GradeOneWay:
		return "→ one way", warnC
	}
	return "✕ blocked", dim
}

func printResult(res scout.RunResult) {
	w := []int{26, 9, 9, 12, 12}
	line := func(l, m, r string) string {
		var p []string
		for _, n := range w {
			p = append(p, strings.Repeat("─", n+2))
		}
		return dim("  " + l + strings.Join(p, m) + r)
	}
	bar := dim("│")
	row := func(c ...string) { fmt.Println("  " + bar + " " + strings.Join(c, " "+bar+" ") + " " + bar) }
	tally := func(ok bool, n uint32) string {
		if !ok {
			return "-"
		}
		return strconv.FormatUint(uint64(n), 10)
	}
	to := res.PeerIP
	if res.Peer != "" {
		to = res.Peer + " (" + res.PeerIP + ")"
	}
	fmt.Println()
	fmt.Println("  "+bold("Path to "+to), dim(fmt.Sprintf("%.1fs", res.Took)))
	fmt.Println(line("┌", "┬", "┐"))
	row(bold(pad("method", w[0])), bold(lpad("sent ↑", w[1])), bold(lpad("back ↓", w[2])), bold(pad("result", w[3])), bold(lpad("speed/got", w[4])))
	last := scout.Cat(255)
	best := ""
	var moved []string // tested on another port
	for _, m := range res.Methods {
		if m.Cat != last {
			fmt.Println(line("├", "┼", "┤"))
			last = m.Cat
		}
		v, c := verdict(m)
		speed := ""
		if m.Mbps > 0 {
			speed = fmt.Sprintf("%.1f Mbps", m.Mbps)
		}
		if m.Cat != scout.CatTCP && m.Down {
			speed = fmt.Sprintf("%d%%", m.Arrived())
		}
		if m.Alt != 0 {
			moved = append(moved, fmt.Sprintf("%s: %d", m.Label, m.Alt))
		}
		label := pad(m.Label, w[0])
		if m.Name == res.Best {
			best, label = m.Label, bold(label)
		}
		row(label, lpad(tally(m.Up, m.UpCount), w[1]), lpad(tally(m.Down, m.DownCount), w[2]), c(pad(v, w[3])), lpad(speed, w[4]))
	}
	fmt.Println(line("└", "┴", "┘"))
	if len(moved) > 0 {
		fmt.Println(dim("  Port in use there, so tested on another: " + strings.Join(moved, ", ")))
	}
	if best != "" {
		fmt.Println("  "+okC("✓"), "best for a tunnel:", bold(best))
	} else {
		fmt.Println("  "+warnC("!"), "nothing a tunnel could use gets through both ways")
	}
	if !res.Tallied {
		fmt.Println(dim("  The other server's own count could not be read: an upload that got no\n  reply shows as blocked here. Its terminal shows what really arrived."))
	}
}
