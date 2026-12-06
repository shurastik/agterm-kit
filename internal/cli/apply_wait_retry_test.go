package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/agterm/agtermtest"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// Tests of the retry of a failed turn in `agk apply wait`. The clock is the
// test's own: it moves only when a scripted Ctl.Wait times out, by the timeout
// it was given.

type retryRig struct {
	t   *testing.T
	h   *tenv
	dir string
	now time.Time
	// script answers a Wait before the default does: ok false falls through.
	script func(until []string, timeout time.Duration) (status string, err error, ok bool)
	typed  []string
	typeAt []time.Time
}

type scriptCtl struct {
	*agtermtest.Fake
	rig *retryRig
}

func (c *scriptCtl) Wait(ctx context.Context, target string, until []string, timeout time.Duration) (string, error) {
	status, err := c.Fake.Wait(ctx, target, until, timeout)
	if s, e, ok := c.rig.script(until, timeout); ok {
		status, err = s, e
	}
	if errors.Is(err, agterm.ErrTimeout) {
		c.rig.now = c.rig.now.Add(timeout)
	}
	return status, err
}

// idleScript: the applier's turn is over, a typed line starts a turn at once,
// every other wait times out.
func idleScript(until []string, _ time.Duration) (string, error, bool) {
	switch strings.Join(until, ",") {
	case "completed,blocked,idle":
		return "completed", nil, true
	case "active":
		return "active", nil, true
	case "active,completed,idle,blocked", "active,blocked":
		return "completed", nil, true
	}
	return "", nil, false
}

var t0 = time.Date(2026, 12, 6, 23, 0, 0, 0, time.UTC)

func newRetryRig(t *testing.T) *retryRig {
	t.Helper()
	h, dir := hookedWait(t, 3)
	r := &retryRig{t: t, h: h, dir: dir, now: t0, script: idleScript}
	h.env.Now = func() time.Time { return r.now }
	h.env.Ctl = &scriptCtl{Fake: h.ctl, rig: r}
	h.ctl.OnType = func(_, text string) {
		r.typed = append(r.typed, text)
		r.typeAt = append(r.typeAt, r.now)
	}
	return r
}

func (r *retryRig) fail(at time.Time) {
	r.t.Helper()
	writeTurn(r.t, r.dir, apply.Turn{Round: 3, State: apply.TurnStopped, FailedAt: at})
}

func (r *retryRig) retriesFile(n int, retried time.Time) {
	r.t.Helper()
	rec := map[string]any{"retries": n}
	if !retried.IsZero() {
		rec["retried"] = retried.UTC().Format(time.RFC3339Nano)
	}
	if err := rundir.WriteJSON(rundir.RoundDir(r.dir, 3), "retries.json", rec); err != nil {
		r.t.Fatal(err)
	}
}

type retriesRec struct {
	Retries     int    `json:"retries"`
	Retried     string `json:"retried"`
	Unconfirmed string `json:"unconfirmed"`
}

func (r *retryRig) readRetries() retriesRec {
	r.t.Helper()
	var rec retriesRec
	if have, err := rundir.ReadJSON(rundir.RoundDir(r.dir, 3), "retries.json", &rec); err != nil || !have {
		r.t.Fatalf("retries.json: %v %v", have, err)
	}
	return rec
}

func (r *retryRig) wait(args ...string) string {
	r.t.Helper()
	r.h.out.Reset()
	r.h.err.Reset()
	return waitOut(r.t, r.h, r.dir, args...)
}

func (r *retryRig) line() string { return kickoffOf(r.dir, 3) + "\r" }

func (r *retryRig) wantTyped(n int) {
	r.t.Helper()
	if len(r.typed) != n {
		r.t.Fatalf("typed %q, want %d lines", r.typed, n)
	}
	for _, s := range r.typed {
		if s != r.line() {
			r.t.Fatalf("typed %q, want %q", s, r.line())
		}
	}
}

const doneJSON3 = `{"status":"done","round":3,"progress":"7/7","summary":"all tasks, go test pass"}`

func TestRetryTypesTheKickoffAfterOneMinute(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.h.ctl.OnType = func(_, text string) {
		r.typed = append(r.typed, text)
		r.typeAt = append(r.typeAt, r.now)
		writeReport(t, r.dir, 3, doneReport)
	}
	got := r.wait()
	if !strings.Contains(got, `"status":"done"`) || !strings.Contains(got, `"round":3`) {
		t.Fatalf("stdout = %s", got)
	}
	r.wantTyped(1)
	if want := t0.Add(time.Minute); !r.typeAt[0].Equal(want) {
		t.Fatalf("typed at %v, want %v", r.typeAt[0], want)
	}
	if !strings.Contains(r.h.err.String(), "retry 1") {
		t.Fatalf("stderr = %q", r.h.err)
	}
	rec := r.readRetries()
	if rec.Retries != 1 || rec.Retried != t0.Format(time.RFC3339Nano) {
		t.Fatalf("retries.json = %+v", rec)
	}
}

func TestRetryPausesDoubleUpToThirtyMinutes(t *testing.T) {
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30, 30}
	for n, pause := range want {
		r := newRetryRig(t)
		r.retriesFile(n, t0.Add(-time.Hour))
		r.fail(t0)
		r.h.ctl.OnType = func(_, text string) {
			r.typed = append(r.typed, text)
			r.typeAt = append(r.typeAt, r.now)
			writeReport(t, r.dir, 3, doneReport)
		}
		r.wait("--timeout", "7200")
		r.wantTyped(1)
		if got := r.typeAt[0].Sub(t0); got != pause*time.Minute {
			t.Errorf("retry %d typed after %v, want %v", n+1, got, pause*time.Minute)
		}
		if rec := r.readRetries(); rec.Retries != n+1 {
			t.Errorf("retries after retry %d = %d", n+1, rec.Retries)
		}
	}
}

func TestRetryUsedUpIsApiError(t *testing.T) {
	r := newRetryRig(t)
	r.retriesFile(8, t0.Add(-time.Hour))
	r.fail(t0)
	got := r.wait()
	if want := `{"status":"needs-human","round":3,"reason":"api-error"}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(0)
}

func TestRetryTimeoutDuringThePause(t *testing.T) {
	r := newRetryRig(t)
	r.retriesFile(2, t0.Add(-time.Hour))
	r.fail(t0)
	got := r.wait("--timeout", "60")
	if want := `{"status":"running","round":3,"reason":"retry","retries":2}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(0)
}

func TestRetryNextWaitContinuesTheSchedule(t *testing.T) {
	r := newRetryRig(t)
	r.retriesFile(2, t0.Add(-time.Hour)) // the pause before retry 3 is 4 minutes
	r.fail(t0)
	r.wait("--timeout", "60")
	r.h.ctl.OnType = func(_, text string) {
		r.typed = append(r.typed, text)
		r.typeAt = append(r.typeAt, r.now)
		writeReport(t, r.dir, 3, doneReport)
	}
	r.wait()
	r.wantTyped(1)
	if got := r.typeAt[0].Sub(t0); got != 4*time.Minute {
		t.Fatalf("retry 3 typed %v after the failure, want 4m", got)
	}
}

func TestRetrySecondFailureSeenByALaterWait(t *testing.T) {
	r := newRetryRig(t)
	t1 := t0.Add(-time.Hour)
	r.retriesFile(1, t1)
	r.fail(t0) // a failure of the retry turn, T0 != the retried T1
	r.h.ctl.OnType = func(_, text string) {
		r.typed = append(r.typed, text)
		r.typeAt = append(r.typeAt, r.now)
		writeReport(t, r.dir, 3, doneReport)
	}
	r.wait()
	r.wantTyped(1)
	if got := r.typeAt[0].Sub(t0); got != 2*time.Minute {
		t.Fatalf("typed %v after its own failure, want 2m", got)
	}
	if rec := r.readRetries(); rec.Retries != 2 || rec.Retried != t0.Format(time.RFC3339Nano) {
		t.Fatalf("retries.json = %+v", rec)
	}
}

func TestRetryFailureAlreadyRetriedIsNotRetriedAgain(t *testing.T) {
	r := newRetryRig(t)
	r.retriesFile(1, t0)
	r.fail(t0)
	got := r.wait("--timeout", "30")
	if want := `{"status":"running","round":3,"reason":"retry","retries":1}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(0)
}

func TestRetryReportDuringThePauseCancelsIt(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	n := 0
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "blocked" {
			if n++; n == 3 {
				writeReport(t, r.dir, 3, doneReport)
			}
		}
		return idleScript(until, d)
	}
	got := r.wait()
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("stdout = %s", got)
	}
	r.wantTyped(0)
}

func TestRetryTurnChangeDuringThePauseCancelsIt(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	n := 0
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "blocked" {
			if n++; n == 3 {
				writeTurn(t, r.dir, apply.Turn{Round: 3, State: apply.TurnRunning})
			}
			return "", agterm.ErrTimeout, true
		}
		return idleScript(until, d)
	}
	got := r.wait("--timeout", "120")
	if want := `{"status":"running","round":3}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(0)
	// the pause was cut short at 15 s, the wait still lasts the whole timeout
	if got := r.now.Sub(t0); got != 120*time.Second {
		t.Fatalf("the wait lasted %v, want the full 120s timeout", got)
	}
}

func TestRetryTurnChangeBeforeTypingCancelsIt(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "active,completed,idle,blocked" {
			// the user resumed the applier while agk looked at the turn's end
			writeTurn(t, r.dir, apply.Turn{Round: 3, State: apply.TurnRunning})
			return "completed", nil, true
		}
		if strings.Join(until, ",") == "blocked" {
			return "", agterm.ErrTimeout, true
		}
		return idleScript(until, d)
	}
	got := r.wait("--timeout", "120")
	if want := `{"status":"running","round":3}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(0)
}

func TestRetryPermissionPromptDuringThePause(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	n := 0
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "blocked" {
			if n++; n == 4 {
				return "blocked", nil, true
			}
			return "", agterm.ErrTimeout, true
		}
		return idleScript(until, d)
	}
	got := r.wait()
	if want := `{"status":"needs-human","round":3,"reason":"permission"}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(0)
}

func TestRetryPromptWhenTheTurnIsOverTypesNothing(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "active,completed,idle,blocked" {
			return "blocked", nil, true
		}
		return idleScript(until, d)
	}
	got := r.wait()
	if want := `{"status":"needs-human","round":3,"reason":"permission"}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(0)
}

func TestRetryCompanionGoneDuringThePause(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	n := 0
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "blocked" {
			if n++; n == 2 {
				return "", agterm.ErrGone, true
			}
			return "", agterm.ErrTimeout, true
		}
		return idleScript(until, d)
	}
	got := r.wait()
	if want := `{"status":"cancelled","round":3}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(0)
}

func TestRetryCodexRunIsUnchanged(t *testing.T) {
	r := newRetryRig(t)
	setTurnHooks(t, r.dir, false) // a run without turn state: the status decides
	r.fail(t0)
	r.script = func(until []string, d time.Duration) (string, error, bool) { return "idle", nil, true }
	got := r.wait()
	if want := `{"status":"needs-human","round":3,"reason":"no-report"}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(0)
}

// the retry line is typed but the applier never reports active
func notStarted(until []string, d time.Duration) (string, error, bool) {
	if strings.Join(until, ",") == "active" || strings.Join(until, ",") == "active,blocked" {
		return "", agterm.ErrTimeout, true
	}
	return idleScript(until, d)
}

func TestRetryNotConfirmedIsApiError(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.script = notStarted
	want := `{"status":"needs-human","round":3,"reason":"api-error"}`
	if got := r.wait(); got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(1)
	// the unsent line is still there: a second wait ends in api-error again,
	// not in running/retry, and types nothing more
	if got := r.wait("--timeout", "20"); got != want {
		t.Fatalf("second wait = %s, want %s", got, want)
	}
	r.wantTyped(1)
	// a prompt that opens meanwhile is reported as such
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "active,completed,idle,blocked" {
			return "blocked", nil, true
		}
		return notStarted(until, d)
	}
	if got := r.wait("--timeout", "20"); got != `{"status":"needs-human","round":3,"reason":"permission"}` {
		t.Fatalf("third wait = %s", got)
	}
	// and a closed companion
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "active,completed,idle,blocked" {
			return "", agterm.ErrGone, true
		}
		return notStarted(until, d)
	}
	if got := r.wait("--timeout", "20"); got != `{"status":"cancelled","round":3}` {
		t.Fatalf("fourth wait = %s", got)
	}
	r.wantTyped(1)
}

func TestRetryNotConfirmedButFailedAgainRetriesOnItsOwnSchedule(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	var t2 time.Time
	first := true
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "active" && first {
			// the retry turn started and failed before agk saw it active
			first = false
			t2 = r.now
			r.fail(t2)
			return "", agterm.ErrTimeout, true
		}
		if strings.Join(until, ",") == "active" || strings.Join(until, ",") == "active,blocked" {
			if first {
				return "", agterm.ErrTimeout, true
			}
		}
		return idleScript(until, d)
	}
	r.h.ctl.OnType = func(_, text string) {
		r.typed = append(r.typed, text)
		r.typeAt = append(r.typeAt, r.now)
		if len(r.typed) == 2 {
			writeReport(t, r.dir, 3, doneReport)
		}
	}
	got := r.wait("--timeout", "7200")
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("stdout = %s", got)
	}
	r.wantTyped(2)
	if got := r.typeAt[1].Sub(t2); got != 2*time.Minute {
		t.Fatalf("retry 2 typed %v after T2, want 2m", got)
	}
	if rec := r.readRetries(); rec.Retries != 2 || rec.Retried != t2.Format(time.RFC3339Nano) {
		t.Fatalf("retries.json = %+v, T2 %v", rec, t2)
	}
}

func TestRetryNotConfirmedButReportWritten(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	first := true
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "active" && first {
			first = false
			writeReport(t, r.dir, 3, doneReport)
			return "", agterm.ErrTimeout, true
		}
		return notStarted(until, d)
	}
	got := r.wait()
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("stdout = %s", got)
	}
	r.wantTyped(1)
}

func TestRetryNotConfirmedWithAPromptOpenIsPermission(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		switch strings.Join(until, ",") {
		case "active", "active,blocked":
			return "", agterm.ErrTimeout, true
		case "active,completed,idle,blocked":
			return "blocked", nil, true
		}
		return idleScript(until, d)
	}
	got := r.wait()
	if want := `{"status":"needs-human","round":3,"reason":"permission"}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
}

func TestRetriesFileIsInTheRoundDir(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.script = notStarted
	r.wait()
	if _, err := os.Stat(filepath.Join(rundir.RoundDir(r.dir, 3), "retries.json")); err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	b, _ := os.ReadFile(filepath.Join(rundir.RoundDir(r.dir, 3), "retries.json"))
	if err := json.Unmarshal(b, &m); err != nil || len(m) != 3 { // retries, retried, unconfirmed
		t.Fatalf("retries.json = %s, %v", b, err)
	}
}

// The retry line never started and the first wait printed api-error. In the
// last slice of a second wait the retry turn starts and fails again at T2: the
// stale T1 must not be printed as api-error again.
func TestRetryUnconfirmedThenANewFailureInTheLastSlice(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.script = notStarted
	want := `{"status":"needs-human","round":3,"reason":"api-error"}`
	if got := r.wait(); got != want {
		t.Fatalf("first wait = %s", got)
	}
	recBefore, _ := readNH(t, r.dir, 3)
	var t2 time.Time
	n := 0
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "blocked" {
			if n++; n == 5 { // the closing 1 s slice after the 20 s hold
				t2 = r.now.Add(d)
				r.fail(t2)
			}
			return "", agterm.ErrTimeout, true
		}
		return notStarted(until, d)
	}
	got := r.wait("--timeout", "20")
	if w := `{"status":"running","round":3,"reason":"retry","retries":1}`; got != w {
		t.Fatalf("second wait = %s, want %s", got, w)
	}
	if rec, _ := readNH(t, r.dir, 3); rec != recBefore {
		t.Fatalf("needs-human.json = %+v, want it untouched (%+v): T2 was never reported", rec, recBefore)
	}
	// the next wait continues the schedule of T2: retry 2 two minutes after it
	r.script = idleScript
	r.h.ctl.OnType = func(_, text string) {
		r.typed = append(r.typed, text)
		r.typeAt = append(r.typeAt, r.now)
		writeReport(t, r.dir, 3, doneReport)
	}
	if got := r.wait(); !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("third wait = %s", got)
	}
	r.wantTyped(2)
	if d := r.typeAt[1].Sub(t2); d != 2*time.Minute {
		t.Fatalf("retry 2 typed %v after T2, want 2m", d)
	}
}

// A report that lands while the status is queried wins over api-error.
func TestRetryUnconfirmedThenAReportDuringTheStatusQuery(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.script = notStarted
	r.wait()
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "active,completed,idle,blocked" {
			writeReport(t, r.dir, 3, doneReport)
			return "completed", nil, true
		}
		return notStarted(until, d)
	}
	got := r.wait("--timeout", "20")
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("second wait = %s", got)
	}
}

// The very first wait: the retry line never started, and the report lands
// while the closing status query runs. done, and no needs-human record.
func TestRetryFirstUnconfirmedThenAReportDuringTheStatusQuery(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	q := 0
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		// the 1st status query after the line is the start confirmation's, the 2nd the closing one
		if strings.Join(until, ",") == "active,completed,idle,blocked" && len(r.typed) > 0 {
			if q++; q == 2 {
				writeReport(t, r.dir, 3, doneReport)
			}
			return "completed", nil, true
		}
		return notStarted(until, d)
	}
	got := r.wait()
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("stdout = %s", got)
	}
	if _, have := readNH(t, r.dir, 3); have {
		t.Fatal("needs-human.json was written for a round that is done")
	}
	if rec := r.readRetries(); rec.Unconfirmed != "" {
		t.Fatalf("retries.json = %+v: the retry was not unconfirmed", rec)
	}
}

// Same on the first wait: a new failure T2 lands during the closing status query.
func TestRetryFirstUnconfirmedThenANewFailureDuringTheStatusQuery(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	var t2 time.Time
	q := 0
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "active,completed,idle,blocked" && len(r.typed) > 0 {
			if q++; q == 2 { // the closing status query
				t2 = r.now
				r.fail(t2)
				// from here on the endpoint is back: a retry starts
				r.script = idleScript
				r.h.ctl.OnType = func(_, text string) {
					r.typed = append(r.typed, text)
					r.typeAt = append(r.typeAt, r.now)
					writeReport(t, r.dir, 3, doneReport)
				}
			}
			return "completed", nil, true
		}
		return notStarted(until, d)
	}
	got := r.wait("--timeout", "300")
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("stdout = %s: a new failure is retried, not api-error", got)
	}
	r.wantTyped(2)
	if d := r.typeAt[1].Sub(t2); d != 2*time.Minute {
		t.Fatalf("retry 2 typed %v after T2, want 2m", d)
	}
	if _, have := readNH(t, r.dir, 3); have {
		t.Fatal("needs-human.json was written")
	}
}
