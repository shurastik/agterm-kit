package cli

// The wait for a usage limit, shared by both waits: a worker that stopped on
// its subscription's limit is neither asking a question nor failing. agk waits
// until the limit resets and, when the worker does not continue by itself,
// types one line that asks it to.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/fsx"
	"github.com/shurastik/agterm-kit/internal/limit"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// limitFile is the round's record of a usage limit: the reset agk waits for and
// the lines it typed, so that a later wait carries on from them.
const limitFile = "limit.json"

// reasonLimit marks a running or needs-human outcome of a usage limit.
const reasonLimit = apply.ReasonLimit

const (
	// limitGrace is how long after the reset the line is typed: it covers
	// Claude Code's own continuation and the message's rounding to minutes.
	limitGrace = 3 * time.Minute
	// limitPause separates two lines of one limit, and limitLines bounds them.
	limitPause = 10 * time.Minute
	limitLines = 3
)

type limitRecord struct {
	ResetsAt string `json:"resets_at"`           // RFC 3339
	SeenAt   string `json:"seen_at"`             // when agk saw this reset first
	Lines    int    `json:"lines"`               // lines typed for this limit
	LastLine string `json:"last_line,omitempty"` // when the latest one was typed
}

// limitState is limitRecord with its times read; a missing time is zero.
type limitState struct {
	resetsAt, seenAt, lastLine time.Time
	lines                      int
}

func readLimitState(dir string, k int) limitState {
	var rec limitRecord
	if have, err := rundir.ReadJSON(rundir.RoundDir(dir, k), limitFile, &rec); err != nil || !have {
		return limitState{}
	}
	at := func(s string) time.Time {
		t, _ := time.Parse(time.RFC3339Nano, s)
		return t
	}
	return limitState{resetsAt: at(rec.ResetsAt), seenAt: at(rec.SeenAt), lastLine: at(rec.LastLine), lines: max(rec.Lines, 0)}
}

func writeLimitRecord(dir string, k int, rec limitRecord) {
	_ = rundir.WriteJSON(rundir.RoundDir(dir, k), limitFile, rec)
}

func writeLimitState(dir string, k int, s limitState) {
	rec := limitRecord{ResetsAt: s.resetsAt.Format(time.RFC3339), SeenAt: s.seenAt.Format(time.RFC3339Nano), Lines: s.lines}
	if !s.lastLine.IsZero() {
		rec.LastLine = s.lastLine.Format(time.RFC3339Nano)
	}
	writeLimitRecord(dir, k, rec)
}

// limitHit is a usage limit that stopped the round's turn.
type limitHit struct{ ResetsAt time.Time } // zero: not readable

// codexHit reads the reset of codex's limit message on the screen. The screen
// does not say when the message was printed and may be read hours later, so a
// time of day alone needs an anchor: the recorded reset when it names the same
// time, else the latest of the round's start, the last limit seen and the last
// line typed, after which this message was printed.
func (e *Env) codexHit(dir string, k int, msg string) limitHit {
	local := e.Now().Location()
	rec := readLimitState(dir, k)
	var after time.Time
	if fi, err := os.Stat(filepath.Join(rundir.RoundDir(dir, k), "prompt.md")); err == nil {
		after = fi.ModTime()
	}
	for _, t := range []time.Time{rec.seenAt, rec.lastLine} {
		if t.After(after) {
			after = t
		}
	}
	if after.IsZero() {
		after = e.Now()
	}
	at, dated, ok := limit.ResetTime(msg, after, local)
	if !ok {
		return limitHit{}
	}
	if !dated && !rec.resetsAt.IsZero() {
		if r := rec.resetsAt.In(local); r.Hour() == at.Hour() && r.Minute() == at.Minute() {
			return limitHit{r}
		}
	}
	return limitHit{at}
}

// limitWatch is one wait's view of a worker stopped on a usage limit.
type limitWatch struct {
	worker    workerRole
	companion string
	dir       string // run directory
	round     int
	// current re-reads the limit from disk or screen: does one still hold?
	current func(context.Context) (limitHit, bool)
	// done reports that the round moved on: its report or output is there, or
	// its turn state changed.
	done func() bool
	// until are the statuses that end the wait: blocked, plus those that say the
	// worker moved.
	until []string
	opts  *typeOpts // turn.json evidence of a hooked applier
	// settle types into a codex worker seen limited while its status is still
	// active; its evidence is that the limit still holds.
	settle *settler
	// announced is the reset this wait already said it waits for.
	announced time.Time
}

// limitOutcome is what a wait prints for a usage limit.
type limitOutcome struct {
	status, reason string
	resetsAt       string // RFC 3339, with reason "limit" when a reset is known
	agentStatus    string // the agent status a needs-human decided on
}

// limitLine is the line that asks a worker to continue. It is not the round's
// kickoff line on purpose: reading a large round prompt again would spend the
// fresh limit.
func limitLine(dir string, k int) string {
	return fmt.Sprintf("The usage limit has reset. Continue round %d where you stopped, do not repeat finished work. The instructions are in %s",
		k, filepath.Join(rundir.RoundDir(dir, k), "prompt.md"))
}

// waitLimit waits, up to left, on a round whose turn a usage limit stopped: for
// the worker to move by itself and, limitGrace after the reset, types the line
// that asks it to continue. A nil outcome means "go on": the caller decides the
// round again, with rest of the budget.
func (e *Env) waitLimit(ctx context.Context, w *limitWatch, hit limitHit, left time.Duration) (out *limitOutcome, rest time.Duration, err error) {
	if hit.ResetsAt.IsZero() {
		return e.limitNeedsUser(ctx, w, "", left)
	}
	resets := hit.ResetsAt.Format(time.RFC3339)
	running := &limitOutcome{status: "running", reason: reasonLimit, resetsAt: resets}
	cancelled := &limitOutcome{status: "cancelled"}
	prompt := &limitOutcome{status: "needs-human", reason: "permission", agentStatus: "blocked"}

	rec := readLimitState(w.dir, w.round)
	switch {
	case rec.resetsAt.IsZero() || (hit.ResetsAt.After(rec.resetsAt) && hit.ResetsAt.After(rec.lastLine)):
		rec = limitState{resetsAt: hit.ResetsAt, seenAt: e.Now()}
		writeLimitState(w.dir, w.round, rec)
	case !hit.ResetsAt.Equal(rec.resetsAt):
		// The same limit for the count of lines, with another reset: a later
		// read of its message is counted from now.
		rec.resetsAt, rec.seenAt = hit.ResetsAt, e.Now()
		writeLimitState(w.dir, w.round, rec)
	}
	due := hit.ResetsAt.Add(limitGrace)
	if !rec.lastLine.IsZero() && rec.lastLine.Add(limitPause).After(due) {
		due = rec.lastLine.Add(limitPause)
	}

	deadline := e.Now().Add(left)
	spend := func() { left = max(min(left, deadline.Sub(e.Now())), 0) }
	for e.Now().Before(due) {
		if left <= 0 {
			return running, 0, nil
		}
		if e.Now().Before(hit.ResetsAt) && !w.announced.Equal(hit.ResetsAt) {
			w.announced = hit.ResetsAt
			fmt.Fprintf(e.Stderr, "agk: the %s hit its usage limit; waiting for the reset at %s\n", w.worker.name, resets)
		}
		// The clock is checked between the slices too: a host may have slept.
		span := min(left, due.Sub(e.Now()))
		status, werr, found, unused := e.waitChange(ctx, w.companion, w.until, span, func() bool {
			return w.done() || !e.Now().Before(due)
		})
		left -= span - unused
		switch {
		case errors.Is(werr, agterm.ErrGone):
			return cancelled, 0, nil
		case werr != nil && !errors.Is(werr, agterm.ErrTimeout):
			return nil, 0, fmt.Errorf("wait for %s %s: %v", w.worker.name, w.companion, werr)
		}
		spend()
		switch {
		case w.done():
			return nil, left, nil
		case werr != nil || found:
		case status == "blocked":
			return prompt, left, nil
		case slices.Contains(w.until, status):
			return nil, left, nil // the worker works again
		}
	}
	if rec.lines >= limitLines {
		// The third line had its limitPause and the worker is still stopped.
		return e.limitNeedsUser(ctx, w, resets, left)
	}
	if left <= 0 {
		return running, 0, nil
	}
	return e.typeContinue(ctx, w, hit, rec, left, running, cancelled, prompt)
}

// limitNeedsUser is needs-human for a limit that agk cannot wait out. It may be
// reached without a wait, so it first looks whether the round moved on, and at
// the companion: turn.json says neither that it is gone nor that it asks for a
// permission.
func (e *Env) limitNeedsUser(ctx context.Context, w *limitWatch, resets string, left time.Duration) (*limitOutcome, time.Duration, error) {
	if w.done() {
		return nil, left, nil
	}
	status, err := e.currentStatus(ctx, w.companion)
	switch {
	case err != nil: // only a gone companion
		return &limitOutcome{status: "cancelled"}, 0, nil
	case status == "blocked":
		return &limitOutcome{status: "needs-human", reason: "permission", agentStatus: "blocked"}, left, nil
	}
	return &limitOutcome{status: "needs-human", reason: reasonLimit, resetsAt: resets}, left, nil
}

// typeContinue types the continue line, once the worker's turn is over and no
// prompt is open, if the same limit still holds then.
func (e *Env) typeContinue(ctx context.Context, w *limitWatch, hit limitHit, rec limitState, left time.Duration,
	running, cancelled, prompt *limitOutcome) (*limitOutcome, time.Duration, error) {
	var opts typeOpts
	if w.opts != nil {
		opts = *w.opts
	}
	typed := false
	opts.guard = func() bool {
		if w.done() {
			return false
		}
		now, ok := w.current(ctx)
		typed = ok && now.ResetsAt.Equal(hit.ResetsAt) // the line goes out right after this check
		return typed
	}
	if w.settle != nil {
		w.settle.reset()
	}
	n := rec.lines + 1
	t0 := e.Now()
	_, err := e.typeWhenIdleIf(ctx, w.worker, w.companion, limitLine(w.dir, w.round), fmt.Sprintf("continue line %d", n), left, time.Time{}, w.settle, &opts)
	left = max(left-e.Now().Sub(t0), 0)
	if typed {
		rec.lines, rec.lastLine = n, e.Now()
		writeLimitState(w.dir, w.round, rec)
		fmt.Fprintf(e.Stderr, "agk: the usage limit has reset; asked the %s to continue (line %d of %d)\n", w.worker.name, n, limitLines)
	}
	var ie *idleError
	switch {
	case errors.As(err, &ie) && errors.Is(ie.kind, errGuard):
		return nil, left, nil
	case errors.As(err, &ie) && errors.Is(ie.kind, agterm.ErrGone):
		return cancelled, left, nil
	case errors.As(err, &ie) && errors.Is(ie.kind, errPrompt):
		return prompt, left, nil
	case errors.As(err, &ie) && errors.Is(ie.kind, agterm.ErrTimeout):
		return running, left, nil
	}
	return nil, left, err
}

// reviewLimit is the usage limit that stopped the reviewer's turn of round k:
// for codex the one screen ends with, for claude the one its hook recorded.
func (e *Env) reviewLimit(run reviewRun, k int, screen string) (limitHit, bool) {
	switch run.state.Worker.Harness {
	case config.Codex:
		msg, ok := limit.CodexScreen(screen)
		if !ok {
			return limitHit{}, false
		}
		return e.codexHit(run.dir, k, msg), true
	case config.Claude:
		hit, _, ok := readLimitHit(run.dir)
		return hit, ok
	}
	return limitHit{}, false
}

// readLimitHit reads the claude reviewer's limit record: the limit and when the
// turn failed on it.
func readLimitHit(dir string) (hit limitHit, failedAt time.Time, ok bool) {
	var rec limitHitRecord
	if have, err := rundir.ReadJSON(dir, limitHitFile, &rec); err != nil || !have {
		return limitHit{}, time.Time{}, false
	}
	failedAt, err := time.Parse(time.RFC3339Nano, rec.FailedAt)
	if err != nil {
		return limitHit{}, time.Time{}, false
	}
	hit.ResetsAt, _ = time.Parse(time.RFC3339, rec.ResetsAt) // zero: not readable
	return hit, failedAt, true
}

// reviewLimitWatch is the limitWatch of a reviewer's round k. settled says the
// reviewer was seen limited while its status is still active.
func (e *Env) reviewLimitWatch(ctx context.Context, run reviewRun, k int, companion string, settled bool) *limitWatch {
	codex := run.state.Worker.Harness == config.Codex
	screen := func(ctx context.Context) (string, error) {
		if !codex {
			return "", nil
		}
		return e.Ctl.Text(ctx, companion, settleLines)
	}
	w := &limitWatch{
		worker: reviewerWorker, companion: companion, dir: run.dir, round: k,
		current: func(ctx context.Context) (limitHit, bool) {
			s, err := screen(ctx)
			if err != nil {
				return limitHit{}, false
			}
			return e.reviewLimit(run, k, s)
		},
		done: func() bool {
			raw, exists, err := readOutput(outputPath(run.dir, k))
			return err == nil && exists && validOutput(raw)
		},
		until: []string{"blocked", "active"},
	}
	if settled {
		// The status already reads active: only the turn's end, the round's
		// output or a screen that moved on say that the reviewer works again.
		w.until = []string{"blocked", "completed", "idle"}
		w.settle = newSettler("its output file", func() bool {
			_, ok := w.current(ctx)
			return ok
		})
		written := w.done
		w.done = func() bool {
			if written() {
				return true
			}
			s, err := screen(ctx)
			if err != nil {
				return false // an unreadable screen says nothing
			}
			_, ok := limit.CodexScreen(s)
			return !ok
		}
	}
	return w
}

// limitProvesStart records the start of round k, or of its pending fix-up, when
// the claude reviewer's limit record is newer than the prompt: a turn that
// fails within a second can go from active to completed unseen.
func limitProvesStart(dir string, k, fixups int) {
	rd := rundir.RoundDir(dir, k)
	prompt := filepath.Join(rd, "prompt.md")
	switch {
	case fixups > 0 && !fileExists(fixupStartedFile(rd, fixups)):
		prompt = fixupFile(rd, fixups)
	case roundStarted(dir, k):
		return
	}
	_, failedAt, ok := readLimitHit(dir)
	if !ok {
		return
	}
	if fi, err := os.Stat(prompt); err != nil || !failedAt.After(fi.ModTime()) {
		return
	}
	markStarted(dir, k)
	if fixups > 0 {
		_ = fsx.ReplaceFile(fixupStartedFile(rd, fixups), nil, 0o644)
	}
}

// applyLimitOutcome prints what waitLimit decided for the applier's round.
func (e *Env) applyLimitOutcome(run applyRun, out *limitOutcome) int {
	return e.emitApply(run, apply.Outcome{Status: out.status, Round: run.round, Reason: out.reason, ResetsAt: out.resetsAt}, out.agentStatus)
}

// hookedLimitWatch is the limitWatch of an applier with turn-state hooks whose
// turn state reads raw: only the turn state or the report say that it works
// again, its agent status is not trusted.
func hookedLimitWatch(run applyRun, companion string, raw []byte) *limitWatch {
	moved := func() bool { return changedSince(run.dir, run.round, raw) }
	return &limitWatch{
		worker: applierWorker, companion: companion, dir: run.dir, round: run.round,
		current: func(context.Context) (limitHit, bool) {
			_, t, ok := readTurnOf(run.dir, run.round)
			return limitHit{t.LimitResetsAt}, ok && t.LimitHit()
		},
		done:  moved,
		until: []string{"blocked"},
		opts: &typeOpts{
			over:    func() bool { return turnOver(run.dir, run.round) },
			started: moved,
		},
	}
}

// codexLimitWatch is the limitWatch of a codex applier: its screen says whether
// the limit still holds, its report or an active status that it works again.
func (e *Env) codexLimitWatch(run applyRun, companion string) *limitWatch {
	return &limitWatch{
		worker: applierWorker, companion: companion, dir: run.dir, round: run.round,
		current: func(ctx context.Context) (limitHit, bool) {
			screen, err := e.Ctl.Text(ctx, companion, settleLines)
			if err != nil {
				return limitHit{}, false
			}
			msg, ok := limit.CodexScreen(screen)
			if !ok {
				return limitHit{}, false
			}
			return e.codexHit(run.dir, run.round, msg), true
		},
		done:  func() bool { return fileExists(reportPath(run.dir, run.round)) },
		until: []string{"blocked", "active"},
	}
}
