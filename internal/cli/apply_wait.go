package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// retriesFile is the round's retry record: how many retries of a failed turn
// were typed and which failure the last one answered.
const retriesFile = "retries.json"

// retryPauses are the pauses before retries 1 to 8 of a round, each measured
// from the failure it answers.
var retryPauses = []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute,
	16 * time.Minute, 30 * time.Minute, 30 * time.Minute, 30 * time.Minute}

type retryRecord struct {
	Retries int    `json:"retries"`
	Retried string `json:"retried,omitempty"` // failed_at of the failure the last retry answered
	// Unconfirmed is the failed_at of a failure whose retry line was typed and
	// never started: it still needs a human.
	Unconfirmed string `json:"unconfirmed,omitempty"`
}

// readRetries returns the retries made in round k and the failure the last one
// answered (zero when none).
func readRetries(dir string, k int) (n int, retried time.Time) {
	var rec retryRecord
	if have, err := rundir.ReadJSON(rundir.RoundDir(dir, k), retriesFile, &rec); err != nil || !have {
		return 0, time.Time{}
	}
	at, _ := time.Parse(time.RFC3339Nano, rec.Retried)
	return max(rec.Retries, 0), at
}

func writeRetries(dir string, k, n int, retried time.Time) {
	_ = rundir.WriteJSON(rundir.RoundDir(dir, k), retriesFile, retryRecord{Retries: n, Retried: retried.UTC().Format(time.RFC3339Nano)})
}

// markUnconfirmed records that the retry line answering the failure at at
// never started.
func markUnconfirmed(dir string, k int, at time.Time) {
	var rec retryRecord
	_, _ = rundir.ReadJSON(rundir.RoundDir(dir, k), retriesFile, &rec)
	rec.Unconfirmed = at.UTC().Format(time.RFC3339Nano)
	_ = rundir.WriteJSON(rundir.RoundDir(dir, k), retriesFile, rec)
}

// turnFallback is how long a wait gives the hooks to record a turn state after
// the agent status shows the turn over, before it reads the turn as ended with
// nothing in flight.
const turnFallback = 30 * time.Second

// readTurnOf returns the raw turn.json and, when it is valid and of round k,
// its state. A turn state of any other round counts as missing: a late hook of
// an earlier round must not decide the current one.
func readTurnOf(dir string, k int) (raw []byte, t apply.Turn, ok bool) {
	raw, _ = os.ReadFile(filepath.Join(dir, apply.TurnFile))
	t, err := apply.ParseTurn(raw)
	return raw, t, err == nil && t.Round == k
}

// waitHooked is `agk apply wait` for a run whose claude applier has turn-state
// hooks (applyState.TurnHooks). The turn state tells a pause (the turn ended
// with background work in flight) from the end of the round; the files decide
// and the agent status is only a wake-up signal:
//
//   - the round has not started: wait for it, ending the wait early on a turn
//     state of the round, which proves its start;
//   - the turn runs or is paused: wait for a permission prompt only, in slices
//     that end when the report appears or turn.json changes;
//   - the turn ended with nothing in flight: no report, ask the companion once
//     more and decide;
//   - no turn state yet although the round started: wait for the status to show
//     the turn over, then give the hooks turnFallback and decide;
//   - the turn failed: retry it on the schedule, or, when a usage limit stopped
//     it, wait for the reset (waitLimit).
func (e *Env) waitHooked(ctx context.Context, run applyRun, companion string, left time.Duration) int {
	k := run.round
	// finish prints the outcome. The report and the turn state are re-read
	// first: the hooks may land after the wait last looked, and an outcome must
	// carry what is on disk now (a pause must never read as no-report).
	finish := func(status string, werr error) int {
		report, err := readReport(run.dir, k)
		if err != nil {
			return e.errorf("%v", err)
		}
		var tp *apply.Turn
		if _, t, ok := readTurnOf(run.dir, k); ok {
			tp = &t
		}
		o := apply.Decide(k, report, status, werr, tp, hasLoopMarker(run.dir, k), generationMarker(run.dir, k), loopHistory(run.dir, k, run.state.FreshSessions))
		if o.Reason == apply.ReasonRetry {
			o.Retries, _ = readRetries(run.dir, k)
		}
		return e.emitApply(run, o, status)
	}
	emit := func(o apply.Outcome) int { return e.emitApply(run, o, "") }
	// live reports a turn that is running or paused on disk now.
	live := func() bool {
		_, t, ok := readTurnOf(run.dir, k)
		return ok && (t.State == apply.TurnRunning || t.Paused())
	}
	// failed is a wait error that is neither a gone companion nor a timeout.
	failed := func(werr error) bool {
		return werr != nil && !errors.Is(werr, agterm.ErrGone) && !errors.Is(werr, agterm.ErrTimeout)
	}
	fail := func(werr error) int { return e.errorf("wait for applier %s: %v", companion, werr) }
	started := roundStarted(run.dir, k)
	var announced time.Time // the reset this wait already said it waits for
	for {
		report, err := readReport(run.dir, k)
		if err != nil {
			return e.errorf("%v", err)
		}
		raw, turn, have := readTurnOf(run.dir, k)
		if report != nil {
			return finish("", nil)
		}
		if have && !started {
			markStarted(run.dir, k)
			started = true
		}
		if left <= 0 {
			return finish("", agterm.ErrTimeout)
		}
		// changed ends a slice: the report appeared or the turn state moved.
		changed := func() bool {
			if _, err := os.Stat(reportPath(run.dir, k)); err == nil {
				return true
			}
			now, _ := os.ReadFile(filepath.Join(run.dir, apply.TurnFile))
			return !bytes.Equal(now, raw)
		}
		switch {
		case have && started && turn.LimitHit():
			watch := hookedLimitWatch(run, companion, raw)
			watch.announced = announced
			out, rest, err := e.waitLimit(ctx, watch, limitHit{turn.LimitResetsAt}, left)
			if err != nil {
				return e.errorf("%v", err)
			}
			if out != nil {
				return e.applyLimitOutcome(run, out)
			}
			announced, left = watch.announced, rest
		case have && started && turn.Failed():
			// The turn ended on an API error: retry it after a pause.
			code, again, rest := e.retryFailed(ctx, run, companion, raw, turn, left, changed, finish, fail, emit)
			left = rest
			if !again {
				return code
			}
		case !started:
			// Unconfirmed start (a trust prompt, a slow login): a fresh session's
			// idle would read as "turn over". A first round may also be over already.
			until := []string{"active", "blocked"}
			if k == 1 {
				until = append(until, "completed")
			}
			status, werr, found, rest := e.waitPolling(ctx, companion, until, left, changed)
			left = rest
			switch {
			case failed(werr):
				return fail(werr)
			case werr != nil:
				return finish("", werr)
			case found:
			case status == "active":
				markStarted(run.dir, k)
				started = true
			case status == "blocked":
				return finish(status, nil)
			case status == "completed":
				started = true // round 1 ended before it was seen; not recorded
			}
		case have && (turn.State == apply.TurnRunning || turn.Paused()):
			// Running or paused: not over, whatever the status says.
			status, werr, found, rest := e.waitPolling(ctx, companion, []string{"blocked"}, left, changed)
			left = rest
			switch {
			case failed(werr):
				return fail(werr)
			case werr != nil:
				return finish("", werr)
			case found:
			case status == "blocked":
				return finish(status, nil)
			}
		case have:
			// The turn ended with nothing in flight.
			if code, again := e.noReport(ctx, companion, finish, fail, live); !again {
				return code
			}
		default:
			// The round started and no turn state is recorded: wait for the
			// status to show the turn over.
			status, werr, found, rest := e.waitPolling(ctx, companion, []string{"completed", "blocked", "idle"}, left, changed)
			left = rest
			switch {
			case failed(werr):
				return fail(werr)
			case werr != nil:
				return finish("", werr)
			case found:
				continue
			case status == "blocked":
				return finish(status, nil)
			case changed():
				continue // the report or the turn state landed with the status
			}
			// The status shows the turn over: give the hooks time to say how.
			fb := min(turnFallback, left)
			status, werr, found, rest = e.waitPolling(ctx, companion, []string{"active", "blocked"}, fb, changed)
			left -= fb - rest
			switch {
			case failed(werr):
				return fail(werr)
			case errors.Is(werr, agterm.ErrGone):
				return finish("", werr)
			case found || status == "active":
				continue
			case status == "blocked":
				return finish(status, nil)
			case live():
				continue // a hook landed after the last slice's budget check
			case left <= 0:
				return finish("", agterm.ErrTimeout)
			}
			if code, again := e.noReport(ctx, companion, finish, fail, live); !again {
				return code
			}
		}
	}
}

// noReport is the end of a turn that left no report: one more look at the
// companion first, a closed one is cancelled and one that asks for permission
// is not a missing report. The look takes time: if the turn is live on disk by
// then (it started again or paused), again is true and the wait carries on.
func (e *Env) noReport(ctx context.Context, companion string, finish func(string, error) int, fail func(error) int, live func() bool) (code int, again bool) {
	status, err := e.Ctl.Wait(ctx, companion, []string{"active", "completed", "idle", "blocked"}, statusCheck)
	switch {
	case errors.Is(err, agterm.ErrGone):
		return finish("", err), false
	case err != nil && !errors.Is(err, agterm.ErrTimeout):
		return fail(err), false
	case status == "blocked":
		return finish(status, nil), false
	case live():
		return 0, true
	}
	return finish("completed", nil), false
}

// retryFailed handles a failed turn of round k with no report. A failure the
// last retry already answered is not retried again: the wait follows the disk
// until something changes. A new failure is retried after its pause: once the
// applier's turn is over and no prompt is open, the round's kickoff line is
// typed again. again is true when the normal loop should look at the files
// again; rest is the budget left.
func (e *Env) retryFailed(ctx context.Context, run applyRun, companion string, raw []byte, turn apply.Turn, left time.Duration,
	changed func() bool, finish func(string, error) int, fail func(error) int, emit func(apply.Outcome) int) (code int, again bool, rest time.Duration) {
	k := run.round
	n, retried := readRetries(run.dir, k)
	gone := func(werr error) bool { return errors.Is(werr, agterm.ErrGone) }
	other := func(werr error) bool { return werr != nil && !gone(werr) && !errors.Is(werr, agterm.ErrTimeout) }
	// follow waits on the disk for a change, for a prompt or for the timeout.
	follow := func(d time.Duration) (code int, again bool, rest time.Duration) {
		status, werr, found, rest := e.waitPolling(ctx, companion, []string{"blocked"}, d, changed)
		switch {
		case other(werr):
			return fail(werr), false, rest
		case gone(werr):
			return finish("", werr), false, rest
		case found:
			return 0, true, rest
		case status == "blocked":
			return finish(status, nil), false, rest
		}
		return 0, true, rest // the span passed
	}
	if turn.FailedAt.Equal(retried) {
		code, again, rest = follow(left)
		if again && rest <= 0 {
			// The files may have moved in the last slice (a report, a new turn or a
			// new failure): the normal loop decides from them, nothing is recorded.
			if changedSince(run.dir, k, raw) {
				return 0, true, 0
			}
			if apiErrorStands(run, turn.FailedAt) {
				// The retry line was typed and never started, and nothing moved
				// since: still needs a human, unless a prompt or a gone companion
				// says more.
				status, serr := e.currentStatus(ctx, companion)
				switch {
				case serr != nil:
					return finish("", serr), false, 0
				case status == "blocked":
					return finish(status, nil), false, 0
				case changedSince(run.dir, k, raw):
					return 0, true, 0 // moved while the status was queried
				}
				return emit(apply.Outcome{Status: "needs-human", Round: k, Reason: apply.ReasonAPIError}), false, 0
			}
			return finish("", agterm.ErrTimeout), false, 0
		}
		return code, again, rest
	}
	if n >= len(retryPauses) {
		return emit(apply.Outcome{Status: "needs-human", Round: k, Reason: apply.ReasonAPIError}), false, left
	}
	pause := retryPauses[n]
	if wait := turn.FailedAt.Add(pause).Sub(e.Now()); wait > 0 {
		if wait >= left {
			code, again, rest = follow(left)
			if again && rest <= 0 {
				return finish("", agterm.ErrTimeout), false, 0
			}
			return code, again, rest
		}
		code, again, rest = follow(wait)
		left -= wait - rest // what the pause spent of the whole budget
		if !again || changedSince(run.dir, k, raw) {
			return code, again, left
		}
	}
	if changedSince(run.dir, k, raw) {
		return 0, true, left // the report or the turn moved: the normal loop decides
	}
	line := kickoff(filepath.Join(rundir.RoundDir(run.dir, k), "prompt.md"))
	typed := false
	t0 := e.Now()
	started, err := e.typeWhenIdleIf(ctx, applierWorker, companion, line, fmt.Sprintf("retry %d", n+1), left, time.Time{}, nil, &typeOpts{
		guard: func() bool {
			if changedSince(run.dir, k, raw) {
				return false
			}
			typed = true // the line goes out right after this check
			return true
		},
		over:    func() bool { return turnOver(run.dir, k) },
		started: func() bool { return changedSince(run.dir, k, raw) },
	})
	left = max(left-e.Now().Sub(t0), 0)
	if typed {
		writeRetries(run.dir, k, n+1, turn.FailedAt)
		fmt.Fprintf(e.Stderr, "agk: retry %d after %s\n", n+1, pause)
	}
	var ie *idleError
	switch {
	case errors.As(err, &ie) && errors.Is(ie.kind, errGuard):
		return 0, true, left
	case errors.As(err, &ie) && errors.Is(ie.kind, agterm.ErrGone):
		return finish("", agterm.ErrGone), false, left
	case errors.As(err, &ie) && errors.Is(ie.kind, errPrompt):
		return finish("blocked", nil), false, left
	case errors.As(err, &ie) && errors.Is(ie.kind, agterm.ErrTimeout):
		return finish("", agterm.ErrTimeout), false, left
	case err != nil:
		return fail(err), false, left
	case started:
		return 0, true, left
	}
	// The line was typed but its start is not confirmed. The files decide first.
	if changedSince(run.dir, k, raw) {
		return 0, true, left // a report, or a turn state other than the retried failure
	}
	status, serr := e.currentStatus(ctx, companion)
	switch {
	case serr != nil:
		return finish("", serr), false, left
	case status == "blocked":
		return finish(status, nil), false, left
	case changedSince(run.dir, k, raw):
		return 0, true, left // moved while the status was queried: record nothing
	}
	markUnconfirmed(run.dir, k, turn.FailedAt)
	return emit(apply.Outcome{Status: "needs-human", Round: k, Reason: apply.ReasonAPIError}), false, left
}

// changedSince reports whether round k has a report or its turn.json differs
// from raw.
func changedSince(dir string, k int, raw []byte) bool {
	if fileExists(reportPath(dir, k)) {
		return true
	}
	now, _ := os.ReadFile(filepath.Join(dir, apply.TurnFile))
	return !bytes.Equal(now, raw)
}

// turnOver reports that turn.json records round k's turn as stopped with
// nothing in flight, failed or not.
func turnOver(dir string, k int) bool {
	_, t, ok := readTurnOf(dir, k)
	return ok && t.State == apply.TurnStopped && t.InFlight() == 0
}

// apiErrorStands reports that the retry line answering the failure at at never
// started and nothing has moved since.
func apiErrorStands(run applyRun, at time.Time) bool {
	var rec retryRecord
	have, err := rundir.ReadJSON(rundir.RoundDir(run.dir, run.round), retriesFile, &rec)
	if err != nil || !have || rec.Unconfirmed == "" || fileExists(reportPath(run.dir, run.round)) {
		return false
	}
	u, perr := time.Parse(time.RFC3339Nano, rec.Unconfirmed)
	return perr == nil && u.Equal(at)
}
