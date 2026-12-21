package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// needsHumanFile is the round's record of a printed needs-human: what the wait
// decided on, so that waiting again on the same outcome waits for a change
// instead of printing it at once.
const needsHumanFile = "needs-human.json"

type needsHumanRecord struct {
	Reason string `json:"reason"`
	// Turn is the raw turn.json the wait read, empty when the run records none.
	Turn string `json:"turn"`
	// Report is the sha256 of the report the wait read, empty when there was none.
	Report string `json:"report_sha256"`
	// Status is the agent status the wait saw, empty when it did not look.
	Status string `json:"status"`
}

func rawTurn(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, apply.TurnFile))
	return string(b)
}

func reportHash(dir string, k int) string {
	b, err := os.ReadFile(reportPath(dir, k))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// emitApply prints the outcome of `agk apply wait`; a needs-human is recorded
// in the round's directory first (a failed write changes nothing else).
func (e *Env) emitApply(run applyRun, o apply.Outcome, status string) int {
	if o.Status == "needs-human" {
		_ = rundir.WriteJSON(rundir.RoundDir(run.dir, run.round), needsHumanFile, needsHumanRecord{
			Reason: o.Reason, Turn: rawTurn(run.dir), Report: reportHash(run.dir, run.round), Status: status,
		})
	}
	return e.printJSON(o)
}

// waitChange is waitPolling for a repeated wait: it goes on when Wait answers a
// status outside until, which is no answer but still spends a slice.
func (e *Env) waitChange(ctx context.Context, companion string, until []string, left time.Duration, changed func() bool) (status string, err error, found bool, rest time.Duration) {
	for {
		status, err, found, rest = e.waitPolling(ctx, companion, until, left, changed)
		if err != nil || found || slices.Contains(until, status) {
			return status, err, found, rest
		}
		left = rest - min(pollSlice, rest)
		if left <= 0 {
			return status, agterm.ErrTimeout, false, 0
		}
	}
}

// decideBudget is what a repeated wait whose timeout passed with nothing
// changed gets to decide once from the current state: a status query and, for
// a codex worker, the two screen reads that confirm an idle.
func decideBudget(harnessName string) time.Duration {
	if harnessName == config.Codex {
		return statusCheck + 2*pollSlice
	}
	return statusCheck
}

// holdRepeated is the start of a wait on a round whose last printed outcome was
// a needs-human that still stands (the same turn state and report; for a
// permission prompt, the prompt still open): it waits for a change instead of
// printing it again. done is true when it printed the outcome (code). Otherwise
// the normal wait goes on with rest; timedOut says the timeout passed with
// nothing changed, so the caller decides once from the current state.
func (e *Env) holdRepeated(ctx context.Context, run applyRun, companion string, left time.Duration) (code int, done bool, rest time.Duration, timedOut bool) {
	k := run.round
	var rec needsHumanRecord
	if have, err := rundir.ReadJSON(rundir.RoundDir(run.dir, k), needsHumanFile, &rec); err != nil || !have {
		return 0, false, left, false
	}
	if rawTurn(run.dir) != rec.Turn || reportHash(run.dir, k) != rec.Report {
		return 0, false, left, false
	}
	changed := func() bool { return rawTurn(run.dir) != rec.Turn || reportHash(run.dir, k) != rec.Report }
	// A prompt that opens is news, whatever was recorded; a prompt that was
	// recorded is over when the status leaves blocked.
	// A recorded stop followed by a status that stays active is no news: for a
	// run with turn state only turn.json or the report says the applier works
	// again, and for one without it only a status turning active from the one
	// the record saw.
	until := []string{"active", "blocked"}
	switch {
	case rec.Reason == "permission":
		until = []string{"active", "completed", "idle"}
	case run.state.TurnHooks || rec.Status == "active":
		until = []string{"blocked"}
	}
	cancelled := func() int { return e.emitApply(run, apply.Outcome{Status: "cancelled", Round: k}, "") }
	status, werr, found, rest := e.waitChange(ctx, companion, until, left, changed)
	switch {
	case errors.Is(werr, agterm.ErrGone):
		return cancelled(), true, rest, false
	case errors.Is(werr, agterm.ErrTimeout):
		return 0, false, rest, true
	case werr != nil:
		return e.errorf("wait for applier %s: %v", companion, werr), true, rest, false
	case found:
		return 0, false, rest, false
	case status == "blocked":
		if changed() { // a report or a new turn came with the prompt: the normal wait decides
			return 0, false, rest, false
		}
		return e.emitApply(run, apply.Outcome{Status: "needs-human", Round: k, Reason: "permission"}, status), true, rest, false
	case status == "active":
		markStarted(run.dir, k)
		if !run.state.TurnHooks {
			break
		}
		// The applier works again: give its hook a moment to record the new turn
		// before the normal wait reads the old state as a turn that ended.
		fb := min(turnFallback, rest)
		status, werr, found, r2 := e.waitPolling(ctx, companion, []string{"blocked"}, fb, changed)
		rest -= fb - r2
		switch {
		case errors.Is(werr, agterm.ErrGone):
			return cancelled(), true, rest, false
		case werr != nil && !errors.Is(werr, agterm.ErrTimeout):
			return e.errorf("wait for applier %s: %v", companion, werr), true, rest, false
		case !found && status == "blocked":
			if changed() {
				return 0, false, rest, false
			}
			return e.emitApply(run, apply.Outcome{Status: "needs-human", Round: k, Reason: "permission"}, status), true, rest, false
		}
	}
	return 0, false, rest, false
}
