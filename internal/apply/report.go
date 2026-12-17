package apply

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/shurastik/agterm-kit/internal/agterm"
)

// ReportFile is the per-round report the applier writes.
const ReportFile = "report.json"

// Artifacts a blocked report may point at.
var Artifacts = []string{"proposal", "specs", "design", "tasks", "finding"}

// Report is a validated round report.
type Report struct {
	Status   string `json:"status"`
	Progress string `json:"progress,omitempty"`
	Summary  string `json:"summary"`
	Problem  string `json:"problem,omitempty"`
	Artifact string `json:"artifact,omitempty"`
}

// ParseReport validates the applier's report.json.
func ParseReport(b []byte) (Report, error) {
	var r Report
	if err := json.Unmarshal(b, &r); err != nil {
		return Report{}, fmt.Errorf("report is not a JSON object with string fields: %v", err)
	}
	switch {
	case r.Status != "done" && r.Status != "blocked":
		return Report{}, fmt.Errorf("report status %q is not done or blocked", r.Status)
	case r.Summary == "":
		return Report{}, errors.New("report has no summary")
	case r.Status == "blocked" && r.Problem == "":
		return Report{}, errors.New("blocked report has no problem")
	case r.Status == "blocked" && !slices.Contains(Artifacts, r.Artifact):
		return Report{}, fmt.Errorf("blocked report artifact %q is not one of %v", r.Artifact, Artifacts)
	}
	return r, nil
}

// Outcome is what `agk apply wait` prints.
type Outcome struct {
	Status   string `json:"status"`
	Round    int    `json:"round"`
	Reason   string `json:"reason,omitempty"`
	Progress string `json:"progress,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Problem  string `json:"problem,omitempty"`
	Artifact string `json:"artifact,omitempty"`
	// Background is the number of background tasks and wakeups in flight when
	// the applier is paused (Reason "background").
	Background int `json:"background,omitempty"`
	// Retries is the number of retries of a failed turn made in the round
	// (Reason "retry").
	Retries int `json:"retries,omitempty"`
}

// ReasonBackground marks a running outcome whose applier ended its turn with
// work in flight: it is paused, waiting to be woken up.
const ReasonBackground = "background"

// ReasonRetry marks a running outcome whose applier's turn ended on an API
// error and waits for the next retry; ReasonAPIError marks the needs-human
// outcome of a failure that no retry resolved.
const (
	ReasonRetry    = "retry"
	ReasonAPIError = "api-error"
)

// ReasonCompactionLoop marks the needs-human outcome of a round whose pi
// applier was stopped in a compaction loop (the round holds
// CompactionLoopFile).
const ReasonCompactionLoop = "compaction-loop"

// ReasonGenerationLoop marks the blocked outcome of a round whose pi applier
// was stopped in a generation loop (the round holds GenerationLoopFile), and
// the needs-human outcome of a second one in a row.
const ReasonGenerationLoop = "generation-loop"

// Decide maps round k's report (nil when absent), the companion's matched
// status, the wait error (nil, agterm.ErrGone or agterm.ErrTimeout) and the
// recorded turn state to an outcome. A report, when present, always decides.
//
// turn is the applier's turn state, nil when the run records none. Only a turn
// state of round k counts; one of another round is treated as missing, which
// decides from the status alone. A turn that is still running, or that ended
// with work in flight, is not over whatever the status says: it keeps the
// outcome `running`, with reason "background" for the paused one. A turn that
// ended on an API error is not a missing report: it is `running` with reason
// "retry" (agk apply wait retries it).
//
// loop says round k holds the compaction loop marker: the pi applier was
// stopped and will write no report, so without a report the outcome is
// needs-human with reason "compaction-loop" whatever the status, unless the
// companion is gone.
//
// generation is the generation loop marker of round k (nil when there is
// none): the pi applier was stopped in a generation loop and will write no
// report, so without a report the outcome is blocked with reason
// "generation-loop" and the problem naming the rule and quoting the tail,
// whatever the status, unless the companion is gone. prevGeneration says
// round k-1 ended on a generation loop too: the note that was sent did not
// help, and the outcome is needs-human with reason "generation-loop".
func Decide(k int, report []byte, status string, waitErr error, turn *Turn, loop bool, generation *GenerationLoop, prevGeneration bool) Outcome {
	if report != nil {
		r, err := ParseReport(report)
		if err != nil {
			return Outcome{Status: "needs-human", Round: k, Reason: "invalid-report"}
		}
		return Outcome{Status: r.Status, Round: k, Progress: r.Progress, Summary: r.Summary, Problem: r.Problem, Artifact: r.Artifact}
	}
	if loop && !errors.Is(waitErr, agterm.ErrGone) {
		return Outcome{Status: "needs-human", Round: k, Reason: ReasonCompactionLoop}
	}
	if generation != nil && !errors.Is(waitErr, agterm.ErrGone) {
		if prevGeneration {
			return Outcome{Status: "needs-human", Round: k, Reason: ReasonGenerationLoop}
		}
		return Outcome{Status: "blocked", Round: k, Reason: ReasonGenerationLoop,
			Problem: "stopped in a generation loop (" + generation.Rule + "); end of the response:" + generation.Tail}
	}
	var current *Turn
	if turn != nil && turn.Round == k {
		current = turn
	}
	running := Outcome{Status: "running", Round: k}
	if current != nil && current.Paused() {
		running.Reason, running.Background = ReasonBackground, current.InFlight()
	}
	if current != nil && current.Failed() {
		running.Reason = ReasonRetry
	}
	switch {
	case errors.Is(waitErr, agterm.ErrGone):
		return Outcome{Status: "cancelled", Round: k}
	case errors.Is(waitErr, agterm.ErrTimeout):
		return running
	case status == "blocked":
		return Outcome{Status: "needs-human", Round: k, Reason: "permission"}
	case status == "completed" || status == "idle":
		if current != nil && (current.State == TurnRunning || current.Paused() || current.Failed()) {
			return running
		}
		return Outcome{Status: "needs-human", Round: k, Reason: "no-report"}
	}
	return running
}
