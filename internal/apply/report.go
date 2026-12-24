package apply

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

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
	Status string `json:"status"`
	Round  int    `json:"round"`
	Reason string `json:"reason,omitempty"`
	// ResetsAt is when the usage limit resets (Reason "limit"), RFC 3339.
	ResetsAt string `json:"resets_at,omitempty"`
	Progress string `json:"progress,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Problem  string `json:"problem,omitempty"`
	Artifact string `json:"artifact,omitempty"`
	// Fresh says the outcome is one the main session answers with a fresh
	// session (`agk apply send --fresh`): a compaction loop, or a streak of
	// looping rounds. It is absent when false.
	Fresh bool `json:"fresh,omitempty"`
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

// ReasonLimit marks a running or needs-human outcome of an applier stopped by
// its subscription's usage limit.
const ReasonLimit = "limit"

// ReasonCompactionLoop marks the outcome of a round whose pi applier was
// stopped in a compaction loop (the round holds CompactionLoopFile): needs-human
// after a fresh round or in a run without fresh sessions, blocked with
// fresh true otherwise.
const ReasonCompactionLoop = "compaction-loop"

// ReasonGenerationLoop marks the outcome of a round whose pi applier was
// stopped in a generation loop (the round holds GenerationLoopFile): blocked
// with fresh true when a streak of looping rounds ends at the round, needs-human
// after a fresh round, blocked with no fresh otherwise.
const ReasonGenerationLoop = "generation-loop"

// History is the loop state of the rounds ending at k, computed by the caller.
// Streak counts the looping rounds ending at k, k included (0 when round k is
// not looping): a round is looping when it holds a compaction-loop or a
// generation-loop marker and no valid report. Fresh says whether any of those
// rounds holds the fresh marker. PrevGeneration says whether round k-1 holds a
// generation-loop marker and no valid report. FreshSessions is the run's
// fresh_sessions flag. CompactionRule is round k's compaction marker rule,
// "" when there is no marker or it does not parse.
type History struct {
	Streak         int
	Fresh          bool
	PrevGeneration bool
	FreshSessions  bool
	CompactionRule string
}

// generationProblem is the problem of a generation loop outcome: the rule
// and the tail of the response.
func generationProblem(g *GenerationLoop) string {
	return "stopped in a generation loop (" + g.Rule + "); end of the response:" + g.Tail
}

// compactionProblem is the problem of a compaction loop outcome: the applier
// was stopped in a compaction loop, naming the marker's rule when it has one.
func compactionProblem(rule string) string {
	if rule == "" {
		return "stopped in a compaction loop"
	}
	return "stopped in a compaction loop (" + rule + ")"
}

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
// "retry" (agk apply wait retries it), or with reason "limit" when a usage
// limit stopped it (agk apply wait waits for the reset).
//
// loop says round k holds the compaction loop marker and generation is the
// generation loop marker of round k (nil when there is none): the pi applier
// was stopped and will write no report, so without a report the outcome is the
// loop outcome ladder's. h is the history of the rounds ending at k (see
// History). A companion that is gone decides as before, without the ladder.
//
// The ladder, in order, when the run supports fresh sessions:
//  1. Any round of the streak is fresh: needs-human with the reason of round k
//     (compaction-loop when it holds that marker, else generation-loop).
//  2. Round k holds a compaction loop: blocked, reason compaction-loop, fresh
//     true, no artifact, and a problem naming the marker's rule.
//  3. The streak has 2 or more rounds: blocked, reason generation-loop, fresh
//     true, no artifact, and the problem of the generation loop outcome.
//  4. Otherwise: the generation loop outcome (blocked, reason generation-loop,
//     no fresh).
//
// A run that does not support fresh sessions keeps the outcomes from before
// the change: a compaction loop is needs-human with reason compaction-loop; a
// generation loop is needs-human with reason generation-loop when round k-1
// holds a generation-loop marker and no valid report, and rule 4's outcome
// otherwise.
func Decide(k int, report []byte, status string, waitErr error, turn *Turn, loop bool, generation *GenerationLoop, h History) Outcome {
	if report != nil {
		r, err := ParseReport(report)
		if err != nil {
			return Outcome{Status: "needs-human", Round: k, Reason: "invalid-report"}
		}
		return Outcome{Status: r.Status, Round: k, Progress: r.Progress, Summary: r.Summary, Problem: r.Problem, Artifact: r.Artifact}
	}
	if (loop || generation != nil) && !errors.Is(waitErr, agterm.ErrGone) {
		if h.FreshSessions {
			if h.Fresh {
				reason := ReasonGenerationLoop
				if loop {
					reason = ReasonCompactionLoop
				}
				return Outcome{Status: "needs-human", Round: k, Reason: reason}
			}
			if loop {
				return Outcome{Status: "blocked", Round: k, Reason: ReasonCompactionLoop, Fresh: true, Problem: compactionProblem(h.CompactionRule)}
			}
			if h.Streak >= 2 {
				return Outcome{Status: "blocked", Round: k, Reason: ReasonGenerationLoop, Fresh: true, Problem: generationProblem(generation)}
			}
			return Outcome{Status: "blocked", Round: k, Reason: ReasonGenerationLoop, Problem: generationProblem(generation)}
		}
		if loop {
			return Outcome{Status: "needs-human", Round: k, Reason: ReasonCompactionLoop}
		}
		if h.PrevGeneration {
			return Outcome{Status: "needs-human", Round: k, Reason: ReasonGenerationLoop}
		}
		return Outcome{Status: "blocked", Round: k, Reason: ReasonGenerationLoop, Problem: generationProblem(generation)}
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
	if current != nil && current.LimitHit() {
		running.Reason = ReasonLimit
		if !current.LimitResetsAt.IsZero() {
			running.ResetsAt = current.LimitResetsAt.Format(time.RFC3339)
		}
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
