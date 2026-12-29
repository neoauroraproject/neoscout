package scout

import (
	"context"
	"fmt"
	"net/netip"
	"testing"
	"time"
)

// A responder and a runner over loopback: every userspace method whose
// port the responder could bind must pass both ways.
func TestLoopbackUserspace(t *testing.T) {
	run, key := NewRunID(), NewKey()
	post, err := StartPost(PostConfig{Run: run, Key: key, Peer: netip.MustParseAddr("127.0.0.1"), Duration: 20 * time.Second})
	if err != nil {
		t.Fatalf("start post: %v", err)
	}
	defer post.Stop()

	busy := map[string]bool{}
	for _, b := range post.Report().Busy {
		busy[b] = true
	}

	res := Run(context.Background(), "127.0.0.1", run, key, RunOptions{PerMethod: 400 * time.Millisecond, FrameSize: 300},
		func() (Report, error) { return post.Report(), nil })

	tested := 0
	for _, m := range res.Methods {
		if m.Cat == CatRaw {
			continue // no raw on loopback in the test
		}
		proto := "tcp"
		if m.Cat == CatUDP {
			proto = "udp"
		}
		if busy[fmt.Sprintf("%s/%d", proto, m.Port)] {
			t.Logf("%s: port busy, skipped", m.Name)
			continue
		}
		// A well-known port (<1024) may be held or intercepted by an OS
		// service on a developer machine; the Linux Docker e2e covers
		// those as root. Here, assert only on the private high ports.
		if m.Port < 1024 {
			continue
		}
		tested++
		if !m.Up || !m.Down {
			t.Errorf("%s: up=%v down=%v err=%q — expected both ways", m.Name, m.Up, m.Down, m.Err)
		}
		if m.Grade < GradeStable {
			t.Errorf("%s: grade %d, want >= stable (up=%d down=%d durable=%v)", m.Name, m.Grade, m.UpCount, m.DownCount, m.Durable)
		}
	}
	if tested == 0 {
		t.Skip("no userspace port could be bound in this environment")
	}
	t.Logf("tested %d methods, best=%q", tested, res.Best)
}

// A wrong key must never be counted as a pass.
func TestWrongKeyRejected(t *testing.T) {
	run := NewRunID()
	k1, k2 := NewKey(), NewKey()
	f := Frame{Method: mTCPPlain, Role: RoleProbe, Run: run, Seq: 1}
	b := make([]byte, HeaderLen)
	f.Encode(b, k1)
	if _, err := Decode(b, k2, run); err == nil {
		t.Fatal("a frame signed with another key was accepted")
	}
	if _, err := Decode(b, k1, NewRunID()); err == nil {
		t.Fatal("a frame of another run was accepted")
	}
	if got, err := Decode(b, k1, run); err != nil || got.Seq != 1 {
		t.Fatalf("round trip: %v %+v", err, got)
	}
}
