package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/review"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// reviewNeedsHuman is a review round's record of a printed needs-human
// (needsHumanFile): the reason and the agent status the wait decided on.
type reviewNeedsHuman struct {
	Reason string `json:"reason"`
	Status string `json:"status"`
	// Output is, for the reason limit, the sha256 of the output file the wait
	// saw, empty when there was none.
	Output string `json:"output_sha256,omitempty"`
}

// reviewNeedsHumanOutcome prints a needs-human of round k and records it in the
// round's directory first (a failed write changes nothing else).
func (e *Env) reviewNeedsHumanOutcome(dir string, k int, reason, status string) int {
	_ = rundir.WriteJSON(rundir.RoundDir(dir, k), needsHumanFile, reviewNeedsHuman{Reason: reason, Status: status})
	return e.printJSON(waitOutcome{Status: "needs-human", Round: k, Reason: reason})
}

// outputHash is the sha256 of round k's output file, empty when there is none.
func outputHash(dir string, k int) string {
	b, err := os.ReadFile(outputPath(dir, k))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// reviewLimitOutcome prints what waitLimit decided for round k; status is the
// agent status it decided on. A needs-human is recorded first, like every
// other one.
func (e *Env) reviewLimitOutcome(dir string, k int, out *limitOutcome, status string) int {
	if out.status == "needs-human" {
		if out.reason != reasonLimit {
			return e.reviewNeedsHumanOutcome(dir, k, out.reason, out.agentStatus)
		}
		// An invalid output file may be on disk: it must not end the hold.
		_ = rundir.WriteJSON(rundir.RoundDir(dir, k), needsHumanFile,
			reviewNeedsHuman{Reason: out.reason, Status: status, Output: outputHash(dir, k)})
	}
	return e.printJSON(waitOutcome{Status: out.status, Round: k, Reason: out.reason, ResetsAt: out.resetsAt})
}

// holdRepeatedReview is the start of a review wait on a round whose last printed
// outcome was a needs-human that still stands (no output file, or for the
// reason limit the same one; for a permission prompt, the prompt still open): it waits for a change instead of printing it
// again. done is true when it printed an outcome (code). Otherwise the normal
// wait goes on with rest; when the timeout passed with nothing changed, rest is
// just enough to decide once from the current state.
func (e *Env) holdRepeatedReview(ctx context.Context, run reviewRun, k int, companion string, left time.Duration) (code int, done bool, rest time.Duration) {
	rd := rundir.RoundDir(run.dir, k)
	var rec reviewNeedsHuman
	if have, err := rundir.ReadJSON(rd, needsHumanFile, &rec); err != nil || !have {
		return 0, false, left
	}
	written := func() bool { return fileExists(outputPath(run.dir, k)) }
	if rec.Reason == reasonLimit {
		written = func() bool { return outputHash(run.dir, k) != rec.Output }
	}
	if written() {
		return 0, false, left
	}
	// A prompt that opens is news, whatever was recorded; a prompt that was
	// recorded is over when the status leaves blocked. An active the record
	// already saw is no news.
	until := []string{"active", "blocked"}
	switch {
	case rec.Reason == review.ReasonPermission:
		until = []string{"active", "completed", "idle"}
	case rec.Status == "active":
		until = []string{"blocked"}
	}
	status, err, _, rest := e.waitChange(ctx, companion, until, left, written)
	switch {
	case errors.Is(err, agterm.ErrGone) && written():
		// The output came with the close: the normal wait decides on it. It needs
		// some budget to see that the companion is gone when the file is invalid.
		return 0, false, max(rest, statusCheck)
	case errors.Is(err, agterm.ErrGone):
		return e.printJSON(waitOutcome{Status: "cancelled", Round: k}), true, rest
	case errors.Is(err, agterm.ErrTimeout):
		return 0, false, decideBudget(run.state.Worker.Harness)
	case err != nil:
		return e.errorf("wait for reviewer %s: %v", companion, err), true, rest
	case status == "blocked" && !written():
		return e.reviewNeedsHumanOutcome(run.dir, k, review.ReasonPermission, status), true, rest
	case status == "active":
		// The reviewer works again: what it asks next is a new outcome.
		markStarted(run.dir, k)
		_ = os.Remove(filepath.Join(rd, needsHumanFile))
	}
	return 0, false, rest
}
