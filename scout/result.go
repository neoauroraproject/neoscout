package scout

import "time"

// Grade is how well a method did, worst to best. The panel colours and
// orders by it.
type Grade int

const (
	// GradeNone: nothing of ours reached the far end, either way.
	GradeNone Grade = iota
	// GradeOneWay: our bytes reached the far end but no reply came back
	// (or the reverse) — the path is open one way only.
	GradeOneWay
	// GradeCut: both ways worked at first, then the flow was cut within
	// the durability window (a filter that kills a flow after a few
	// packets).
	GradeCut
	// GradeStable: both ways held for the whole window.
	GradeStable
	// GradeFast: stable and carried a usable speed in the short transfer.
	GradeFast
)

// MethodResult is how one method did in a run.
type MethodResult struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Cat   Cat    `json:"cat"`
	Port  int    `json:"port,omitempty"`
	Proto int    `json:"proto,omitempty"`

	// Up is set when the far end verified at least one of our frames
	// (known from its report, which comes over the agent channel and so
	// does not depend on the return path). UpCount is how many.
	Up      bool   `json:"up"`
	UpCount uint32 `json:"up_count"`
	// Down is set when at least one signed reply reached us. DownCount is
	// how many.
	Down      bool   `json:"down"`
	DownCount uint32 `json:"down_count"`
	// Durable is set when frames kept arriving through the whole window,
	// not only at the start.
	Durable bool `json:"durable"`
	// Mbps and RTTms are filled for methods that reached the speed stage.
	Mbps  float64 `json:"mbps,omitempty"`
	RTTms float64 `json:"rtt_ms,omitempty"`

	Build Build  `json:"build"`
	Grade Grade  `json:"grade"`
	Err   string `json:"err,omitempty"`
}

// RunResult is a whole run.
type RunResult struct {
	Run     string         `json:"run"`
	Peer    string         `json:"peer"`
	PeerIP  string         `json:"peer_ip"`
	Started time.Time      `json:"started"`
	Took    float64        `json:"took_s"`
	Methods []MethodResult `json:"methods"`
	// Notes are for information only, never the verdict: how ping and a
	// plain probe to known foreign hosts behaved, so the operator sees the
	// "ICMP dead, TCP alive" picture the tester is built for.
	Notes []string `json:"notes,omitempty"`
	// Best is the name of the highest-grading method with a tunnel to
	// build ("" = none got through).
	Best string `json:"best,omitempty"`
	Err  string `json:"err,omitempty"`
}

// grade decides a method's grade from what each direction did.
func (r *MethodResult) grade() {
	switch {
	case !r.Up && !r.Down:
		r.Grade = GradeNone
	case r.Up != r.Down:
		r.Grade = GradeOneWay
	case !r.Durable:
		r.Grade = GradeCut
	case r.Mbps > 0:
		r.Grade = GradeFast
	default:
		r.Grade = GradeStable
	}
}
