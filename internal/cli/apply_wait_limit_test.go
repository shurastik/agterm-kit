package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// Tests of `agk apply wait` on an applier stopped by a usage limit, on the
// scripted clock of limitClock.

type applyLimitRig struct {
	t   *testing.T
	h   *tenv
	c   *limitClock
	dir string
}

// newApplyLimit is a claude run with turn hooks at round 3 whose native applier
// keeps reading active after the failed turn.
func newApplyLimit(t *testing.T) *applyLimitRig {
	t.Helper()
	h, dir := hookedWait(t, 3)
	r := &applyLimitRig{t: t, h: h, c: newLimitClock(h, limitT0), dir: dir}
	r.c.status = "active"
	return r
}

// stopped records a turn of round 3 that a usage limit stopped at failed.
func (r *applyLimitRig) stopped(failed, resets time.Time) {
	r.t.Helper()
	writeTurn(r.t, r.dir, apply.Turn{Round: 3, State: apply.TurnStopped, FailedAt: failed, Limit: true, LimitResetsAt: resets})
}

func (r *applyLimitRig) running() {
	r.t.Helper()
	writeTurn(r.t, r.dir, apply.Turn{Round: 3, State: apply.TurnRunning})
}

func (r *applyLimitRig) wait(args ...string) string {
	r.t.Helper()
	r.h.out.Reset()
	r.h.err.Reset()
	return waitOut(r.t, r.h, r.dir, args...)
}

func (r *applyLimitRig) want(got, want string) {
	r.t.Helper()
	if got != want {
		r.t.Fatalf("stdout = %s, want %s\nstderr: %s", got, want, r.h.err)
	}
}

// wantLines checks that only continue lines were typed, at these times.
func (r *applyLimitRig) wantLines(at ...time.Time) {
	r.t.Helper()
	if len(r.c.typed) != len(at) {
		r.t.Fatalf("typed %q at %v, want %d lines", r.c.typed, r.c.typeAt, len(at))
	}
	for i, when := range at {
		if want := limitLine(r.dir, 3) + "\r"; r.c.typed[i] != want {
			r.t.Fatalf("typed %q, want %q", r.c.typed[i], want)
		}
		if d := r.c.typeAt[i].Sub(when); d < 0 || d > time.Minute {
			r.t.Fatalf("line %d typed at %v, want %v", i+1, r.c.typeAt[i], when)
		}
	}
}

const (
	running1928 = `{"status":"running","round":3,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`
	needs1928   = `{"status":"needs-human","round":3,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`
	done3       = `{"status":"done","round":3`
)

func TestApplyWaitLimitTimeoutBeforeTheReset(t *testing.T) {
	r := newApplyLimit(t)
	r.stopped(limitT0, reset728)
	r.want(r.wait("--timeout", "60"), running1928)
	r.wantLines()
	if !strings.Contains(r.h.err.String(), "2026-12-24T19:28:00+02:00") {
		t.Fatalf("stderr = %q", r.h.err)
	}
}

func TestApplyWaitWeeklyLimit(t *testing.T) {
	r := newApplyLimit(t)
	r.stopped(limitT0, limitT0.Add(72*time.Hour))
	pollSlice = time.Hour
	r.want(r.wait(), `{"status":"running","round":3,"reason":"limit","resets_at":"2026-12-27T18:30:00+02:00"}`)
	r.wantLines()
}

// The status stays active after the failed turn: only turn.json and the report
// end the wait.
func TestApplyWaitLimitContinuedByClaudeItself(t *testing.T) {
	r := newApplyLimit(t)
	r.stopped(limitT0, reset728)
	r.c.onSleep = func() {
		switch since := r.c.now.Sub(reset728); {
		case since >= 2*time.Minute:
			writeReport(t, r.dir, 3, doneReport)
		case since >= time.Minute:
			r.running()
		}
	}
	if got := r.wait("--timeout", "7200"); !strings.HasPrefix(got, done3) {
		t.Fatalf("stdout = %s", got)
	}
	r.wantLines()
}

func TestApplyWaitLimitContinuedAfterTheReset(t *testing.T) {
	r := newApplyLimit(t)
	r.stopped(limitT0, reset728)
	r.c.onType = func(string) {
		r.running()
		writeReport(t, r.dir, 3, doneReport)
	}
	if got := r.wait("--timeout", "7200"); !strings.HasPrefix(got, done3) {
		t.Fatalf("stdout = %s", got)
	}
	r.wantLines(reset728.Add(3 * time.Minute))
}

// A line that changes nothing: two more follow, then the user is needed, and
// waiting again waits.
func TestApplyWaitLimitThreeLinesThenTheUser(t *testing.T) {
	r := newApplyLimit(t)
	r.stopped(limitT0, reset728)
	r.want(r.wait("--timeout", "7200"), needs1928)
	first := reset728.Add(3 * time.Minute)
	r.wantLines(first, first.Add(10*time.Minute), first.Add(20*time.Minute))
	before := r.c.now
	r.want(r.wait("--timeout", "60"), needs1928)
	if got := r.c.now.Sub(before); got < time.Minute {
		t.Fatalf("printed again after %v", got)
	}
	if len(r.c.typed) != 3 {
		t.Fatalf("typed %q", r.c.typed)
	}
}

// turn.json says nothing about the companion, so before the user is called for a
// limit the wait looks at it: it may be closed or ask for a permission.
func TestApplyWaitLimitNeedsTheUserLooksAtTheCompanion(t *testing.T) {
	noReset := func(r *applyLimitRig) { r.stopped(limitT0, time.Time{}) }
	linesSpent := func(r *applyLimitRig) {
		resets := limitT0.Add(-time.Hour)
		r.stopped(resets.Add(-time.Hour), resets)
		writeLimitState(r.dir, 3, limitState{resetsAt: resets, seenAt: resets.Add(-time.Hour), lines: limitLines, lastLine: limitT0.Add(-20 * time.Minute)})
	}
	closed := func(c *limitClock) { c.gone = true }
	asks := func(c *limitClock) { c.status = "blocked" }
	const (
		cancelled  = `{"status":"cancelled","round":3}`
		permission = `{"status":"needs-human","round":3,"reason":"permission"}`
	)
	for _, tc := range []struct {
		name      string
		limit     func(*applyLimitRig)
		companion func(*limitClock)
		want      string
	}{
		{"no reset time, closed", noReset, closed, cancelled},
		{"no reset time, permission prompt", noReset, asks, permission},
		{"three lines spent, closed", linesSpent, closed, cancelled},
		{"three lines spent, permission prompt", linesSpent, asks, permission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newApplyLimit(t)
			tc.limit(r)
			tc.companion(r.c)
			r.want(r.wait("--timeout", "60"), tc.want)
			r.wantLines()
		})
	}
}

// The applier was asked once, worked for hours and hit the next limit.
func TestApplyWaitNextLimitInTheSameRound(t *testing.T) {
	r := newApplyLimit(t)
	r.stopped(limitT0, reset728)
	next := limitT0.Add(6 * time.Hour)
	r.c.onType = func(string) {
		if len(r.c.typed) == 1 {
			r.running()
			r.c.onSleep = func() {
				if r.c.now.After(limitT0.Add(5 * time.Hour)) {
					r.c.onSleep = nil
					r.stopped(r.c.now, next)
				}
			}
		}
	}
	pollSlice = 5 * time.Minute
	r.want(r.wait("--timeout", "36000"), `{"status":"needs-human","round":3,"reason":"limit","resets_at":"2026-12-25T00:30:00+02:00"}`)
	at := next.Add(3 * time.Minute)
	r.wantLines(reset728.Add(3*time.Minute), at, at.Add(10*time.Minute), at.Add(20*time.Minute))
}

func TestApplyWaitLimitWorkerStartsAtTheLastMoment(t *testing.T) {
	r := newApplyLimit(t)
	r.stopped(limitT0, limitT0.Add(-time.Hour))
	// The applier starts while its turn-over is checked, right before the line.
	r.c.Fake.OnWait = func() {
		r.c.Fake.OnWait = nil
		r.running()
	}
	r.want(r.wait("--timeout", "60"), `{"status":"running","round":3}`)
	r.wantLines()
}

// A limit is not an endpoint failure: the retry schedule neither runs nor
// counts it, and a later ordinary failure uses it as before.
func TestApplyWaitUsageLimitIsNotRetried(t *testing.T) {
	r := newApplyLimit(t)
	rd := rundir.RoundDir(r.dir, 3)
	if err := rundir.WriteJSON(rd, retriesFile, retryRecord{Retries: 2, Retried: limitT0.Add(-time.Hour).Format(time.RFC3339Nano)}); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, filepath.Join(rd, retriesFile))
	r.stopped(limitT0, limitT0.Add(4*time.Hour))
	r.c.onType = func(string) {
		// The same applier now fails on the endpoint.
		r.c.status = "idle"
		writeTurn(t, r.dir, apply.Turn{Round: 3, State: apply.TurnStopped, FailedAt: r.c.now})
		if readFile(t, filepath.Join(rd, retriesFile)) != before {
			t.Fatal("retries.json changed during the limit")
		}
		r.c.onType = func(string) { writeReport(t, r.dir, 3, doneReport) }
	}
	pollSlice = 5 * time.Minute
	got := r.wait("--timeout", "36000")
	if !strings.HasPrefix(got, done3) {
		t.Fatalf("stdout = %s\nstderr: %s", got, r.h.err)
	}
	if len(r.c.typed) != 2 || r.c.typed[0] != limitLine(r.dir, 3)+"\r" || r.c.typed[1] != kickoffOf(r.dir, 3)+"\r" {
		t.Fatalf("typed %q", r.c.typed)
	}
	if !strings.Contains(r.h.err.String(), "retry 3 after 4m0s") {
		t.Fatalf("stderr = %q", r.h.err)
	}
}

func TestApplyWaitLimitWithoutAResetTime(t *testing.T) {
	r := newApplyLimit(t)
	r.stopped(limitT0, time.Time{})
	r.want(r.wait(), `{"status":"needs-human","round":3,"reason":"limit"}`)
	r.wantLines()
}

func TestApplyWaitLimitPermissionAndClose(t *testing.T) {
	r := newApplyLimit(t)
	r.stopped(limitT0, reset728)
	r.c.status = "blocked"
	r.want(r.wait(), `{"status":"needs-human","round":3,"reason":"permission"}`)

	r = newApplyLimit(t)
	r.stopped(limitT0, reset728)
	r.c.gone = true
	r.want(r.wait(), `{"status":"cancelled","round":3}`)
}

// ---- codex applier: the limit is read from the screen ----

const codexLimit728 = `{"status":"running","round":1,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`

// newCodexLimit is a codex run at round 1, started at 18:26, whose applier is
// idle with screen on its companion.
func newCodexLimit(t *testing.T, screen string) *applyLimitRig {
	t.Helper()
	h := newHarness(t, true)
	dir := startedApply(t, h, 1)
	withHarness(t, dir, config.Codex)
	setTurnHooks(t, dir, false)
	r := &applyLimitRig{t: t, h: h, c: newLimitClock(h, limitT0), dir: dir}
	pollSlice = 5 * time.Second
	r.c.TextOut = screen
	markStarted(dir, 1)
	at := limitT0.Add(-4 * time.Minute)
	if err := os.Chtimes(filepath.Join(rundir.RoundDir(dir, 1), "prompt.md"), at, at); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestApplyWaitCodexLimitContinuesAndReports(t *testing.T) {
	r := newCodexLimit(t, codexLimitAt728)
	r.c.onType = func(string) { writeReport(t, r.dir, 1, doneReport) }
	got := r.wait("--timeout", "7200")
	if !strings.HasPrefix(got, `{"status":"done","round":1`) {
		t.Fatalf("stdout = %s\nstderr: %s", got, r.h.err)
	}
	if len(r.c.typed) != 1 || r.c.typed[0] != limitLine(r.dir, 1)+"\r" || !r.c.typeAt[0].Equal(reset728.Add(3*time.Minute)) {
		t.Fatalf("typed %q at %v", r.c.typed, r.c.typeAt)
	}
}

func TestApplyWaitCodexLimitLineThatDoesNotStart(t *testing.T) {
	r := newCodexLimit(t, codexLimitAt728)
	r.c.onType = func(string) { r.c.status = "idle" }
	r.want(r.wait("--timeout", "7200"), `{"status":"needs-human","round":1,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`)
	before := r.c.now
	r.want(r.wait("--timeout", "60"), `{"status":"needs-human","round":1,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`)
	if got := r.c.now.Sub(before); got < time.Minute {
		t.Fatalf("printed again after %v", got)
	}
}

func TestApplyWaitCodexLimitTimeout(t *testing.T) {
	r := newCodexLimit(t, codexLimitAt728)
	r.want(r.wait("--timeout", "60"), codexLimit728)
	if len(r.c.typed) != 0 {
		t.Fatalf("typed %q", r.c.typed)
	}
}

// The round was never seen active and ended on the limit: round 1 of a fresh
// session.
func TestApplyWaitCodexLimitInAnUnseenRound(t *testing.T) {
	r := newCodexLimit(t, codexLimitAt728)
	if err := os.Remove(filepath.Join(rundir.RoundDir(r.dir, 1), startedFile)); err != nil {
		t.Fatal(err)
	}
	r.want(r.wait("--timeout", "60"), `{"status":"running","round":1}`)
}

func TestApplyWaitCodexQuestionIsStillNoReport(t *testing.T) {
	r := newCodexLimit(t, "• Which of the two did you mean?"+codexIdleBox)
	r.want(r.wait(), `{"status":"needs-human","round":1,"reason":"no-report"}`)
}

// A limit is codex's and claude's alone: the screen of a pi applier or of a
// claude run without hooks says nothing.
func TestApplyWaitOtherRunsReadNoLimit(t *testing.T) {
	for _, harnessName := range []string{config.Pi, config.Claude} {
		r := newCodexLimit(t, codexLimitAt728)
		withHarness(t, r.dir, harnessName)
		r.want(r.wait(), `{"status":"needs-human","round":1,"reason":"no-report"}`)
		for _, c := range r.c.Calls {
			if c.Method == "Text" {
				t.Fatalf("%s: screen read", harnessName)
			}
		}
	}
}
