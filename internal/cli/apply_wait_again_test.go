package cli

import (
	"encoding/json"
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

// Tests of a repeated `agk apply wait` on a needs-human it already reported.

type nhRecord struct {
	Reason string `json:"reason"`
	Turn   string `json:"turn"`
	Report string `json:"report_sha256"`
	Status string `json:"status"`
}

func readNH(t *testing.T, dir string, k int) (nhRecord, bool) {
	t.Helper()
	var rec nhRecord
	have, err := rundir.ReadJSON(rundir.RoundDir(dir, k), "needs-human.json", &rec)
	if err != nil {
		t.Fatal(err)
	}
	return rec, have
}

// again resets the harness's output and recorded calls for the next wait.
func again(h *tenv) {
	h.out.Reset()
	h.err.Reset()
	h.ctl.Calls = nil
	h.ctl.CtxErrs = nil
	h.ctl.Deadlines = nil
	h.ctl.WaitSeq = nil
	h.ctl.OnWait = nil
}

func TestNeedsHumanIsRecorded(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped})
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}}
	if got := waitOut(t, h, dir); got != `{"status":"needs-human","round":1,"reason":"no-report"}` {
		t.Fatalf("stdout = %s", got)
	}
	rec, have := readNH(t, dir, 1)
	if !have || rec.Reason != "no-report" || rec.Turn != string(apply.Turn{Round: 1, State: apply.TurnStopped}.Marshal()) || rec.Report != "" {
		t.Fatalf("needs-human.json = %+v (%v)", rec, have)
	}
}

func TestOtherOutcomesAreNotRecorded(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeReport(t, dir, 1, doneReport)
	waitOut(t, h, dir)
	if _, have := readNH(t, dir, 1); have {
		t.Fatal("a done outcome wrote needs-human.json")
	}
}

func TestRepeatedWaitOnAnOpenPromptWaitsUntilItIsAnswered(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnRunning})
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Err: agterm.ErrTimeout}, {Status: "blocked"}}
	if got := waitOut(t, h, dir); got != `{"status":"needs-human","round":1,"reason":"permission"}` {
		t.Fatalf("first wait = %s", got)
	}
	again(h)
	n := 0
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Err: agterm.ErrTimeout}, {Err: agterm.ErrTimeout}, {Status: "active"}}
	h.ctl.OnWait = func() {
		if n++; n == 4 { // the user answered; the applier works and reports
			writeReport(t, dir, 1, doneReport)
		}
	}
	got := waitOut(t, h, dir)
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("second wait = %s", got)
	}
	want := append(repeat("active,completed,idle 5s", 3), "blocked 5s")
	if !eqStrings(waitCalls(h), want) {
		t.Fatalf("waits = %v, want %v", waitCalls(h), want)
	}
}

func TestRepeatedWaitOnAnUnchangedQuestionDecidesAtTheTimeout(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped})
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}}
	waitOut(t, h, dir)
	again(h)
	got := waitOut(t, h, dir, "--timeout", "20")
	if got != `{"status":"needs-human","round":1,"reason":"no-report"}` {
		t.Fatalf("second wait = %s", got)
	}
	want := append(repeat("blocked 5s", 4), statusCheckCall) // a recorded stop: only turn.json or a prompt wakes the wait
	if !eqStrings(waitCalls(h), want) {
		t.Fatalf("waits = %v, want %v", waitCalls(h), want)
	}
	if _, have := readNH(t, dir, 1); !have {
		t.Fatal("the repeated outcome lost its record")
	}
}

func TestRepeatedWaitFollowsANewTurn(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped})
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}}
	waitOut(t, h, dir)
	again(h)
	n := 0
	h.ctl.OnWait = func() {
		if n++; n == 2 { // the user answered the question: a new turn
			writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnRunning})
		}
	}
	got := waitOut(t, h, dir, "--timeout", "60")
	if got != `{"status":"running","round":1}` {
		t.Fatalf("second wait = %s", got)
	}
	calls := waitCalls(h)
	if len(calls) != 12 || calls[0] != "blocked 5s" || calls[len(calls)-1] != "blocked 5s" {
		t.Fatalf("waits = %v: the new turn should be followed to the timeout", calls)
	}
}

func TestRepeatedWaitWithoutARecordOrOfAnotherRoundDecidesAtOnce(t *testing.T) {
	for name, prep := range map[string]func(h *tenv, dir string){
		"no record": func(h *tenv, dir string) {},
		"record of another round": func(h *tenv, dir string) {
			rundir.WriteJSON(rundir.RoundDir(dir, 1), "needs-human.json", nhRecord{Reason: "no-report", Turn: string(apply.Turn{Round: 2, State: apply.TurnStopped}.Marshal())})
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, dir := hookedWait(t, 2)
			writeTurn(t, dir, apply.Turn{Round: 2, State: apply.TurnStopped})
			prep(h, dir)
			got := waitOut(t, h, dir)
			if got != `{"status":"needs-human","round":2,"reason":"no-report"}` {
				t.Fatalf("stdout = %s", got)
			}
			if !eqStrings(waitCalls(h), []string{statusCheckCall}) {
				t.Fatalf("waits = %v", waitCalls(h))
			}
		})
	}
}

func TestRepeatedWaitOnAnInvalidReportWaitsForARewrite(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeReport(t, dir, 1, "nope")
	if got := waitOut(t, h, dir); got != `{"status":"needs-human","round":1,"reason":"invalid-report"}` {
		t.Fatalf("first wait = %s", got)
	}
	rec, _ := readNH(t, dir, 1)
	if len(rec.Report) != 64 {
		t.Fatalf("record = %+v: want the report's sha256", rec)
	}
	again(h)
	n := 0
	h.ctl.OnWait = func() {
		if n++; n == 3 {
			writeReport(t, dir, 1, doneReport)
		}
	}
	got := waitOut(t, h, dir)
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("second wait = %s", got)
	}
}

func TestRepeatedWaitOnANewPromptIsPermissionAtOnce(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped})
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}}
	waitOut(t, h, dir)
	again(h)
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Err: agterm.ErrTimeout}, {Status: "blocked"}}
	got := waitOut(t, h, dir)
	if got != `{"status":"needs-human","round":1,"reason":"permission"}` {
		t.Fatalf("second wait = %s", got)
	}
}

func TestRepeatedWaitWithoutTurnState(t *testing.T) {
	h, dir := hookedWaitOneShot(t, 1)
	setTurnHooks(t, dir, false) // a codex-like run: the status decides
	h.ctl.WaitStatus = "idle"
	h.ctl.WaitErr = nil
	if got := waitOut(t, h, dir); got != `{"status":"needs-human","round":1,"reason":"no-report"}` {
		t.Fatalf("first wait = %s", got)
	}
	if rec, have := readNH(t, dir, 1); !have || rec.Turn != "" {
		t.Fatalf("record = %+v (%v)", rec, have)
	}
	again(h)
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "active"}, {Status: "blocked"}}
	got := waitOut(t, h, dir)
	if got != `{"status":"needs-human","round":1,"reason":"permission"}` {
		t.Fatalf("second wait = %s", got)
	}
	want := []string{"active,blocked 1h0m0s", "completed,blocked,idle 1h0m0s"}
	if !eqStrings(waitCalls(h), want) {
		t.Fatalf("waits = %v, want %v", waitCalls(h), want)
	}
}

func TestRepeatedWaitWithoutTurnStateDecidesAtTheTimeout(t *testing.T) {
	h, dir := hookedWait(t, 1)
	setTurnHooks(t, dir, false)
	h.ctl.WaitStatus = "idle"
	h.ctl.WaitErr = nil
	waitOut(t, h, dir)
	again(h)
	h.ctl.WaitStatus, h.ctl.WaitErr = "idle", nil
	h.ctl.WaitSeq = repeatWait(agtermtest.WaitResult{Err: agterm.ErrTimeout}, 2)
	got := waitOut(t, h, dir, "--timeout", "10")
	if got != `{"status":"needs-human","round":1,"reason":"no-report"}` {
		t.Fatalf("second wait = %s", got)
	}
	if calls := waitCalls(h); len(calls) < 3 || calls[0] != "active,blocked 5s" {
		t.Fatalf("waits = %v", calls)
	}
}

func repeatWait(r agtermtest.WaitResult, n int) []agtermtest.WaitResult {
	out := make([]agtermtest.WaitResult, n)
	for i := range out {
		out[i] = r
	}
	return out
}

func TestNeedsHumanRecordFileName(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped})
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}}
	waitOut(t, h, dir)
	b, err := os.ReadFile(filepath.Join(rundir.RoundDir(dir, 1), "needs-human.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil || len(m) != 4 {
		t.Fatalf("needs-human.json = %s", b)
	}
}

// A native applier's status stays active after its turn ended; nothing but
// turn.json or the report says that the applier works again.
func TestRepeatedWaitWithALaggingActiveStatusWaitsForTheTimeout(t *testing.T) {
	h, dir := hookedWait(t, 2)
	writeTurn(t, dir, apply.Turn{Round: 2, State: apply.TurnStopped})
	h.ctl.WaitStatus, h.ctl.WaitErr = "active", nil
	if got := waitOut(t, h, dir); got != `{"status":"needs-human","round":2,"reason":"no-report"}` {
		t.Fatalf("first wait = %s", got)
	}
	again(h)
	// agterm answers a wait on [blocked] only when the status is blocked
	h.ctl.WaitStatus, h.ctl.WaitErr = "", agterm.ErrTimeout
	n := 0
	h.ctl.OnWait = func() { n++ }
	got := waitOut(t, h, dir, "--timeout", "60")
	if got != `{"status":"needs-human","round":2,"reason":"no-report"}` {
		t.Fatalf("second wait = %s", got)
	}
	if n < 12 {
		t.Fatalf("returned after %d waits: the second wait did not wait for the timeout", n)
	}
	for _, c := range waitCalls(h)[:12] {
		if c != "blocked 5s" {
			t.Fatalf("waits = %v: a recorded stop is not ended by the status turning active", waitCalls(h))
		}
	}
}

func TestRepeatedAPIErrorWithALaggingActiveStatus(t *testing.T) {
	r := newRetryRig(t)
	r.retriesFile(8, t0.Add(-time.Hour))
	r.fail(t0)
	r.script = func(until []string, _ time.Duration) (string, error, bool) {
		return "", agterm.ErrTimeout, true
	}
	want := `{"status":"needs-human","round":3,"reason":"api-error"}`
	if got := r.wait(); got != want {
		t.Fatalf("first wait = %s", got)
	}
	r.h.ctl.Calls = nil
	got := r.wait("--timeout", "60")
	if got != want {
		t.Fatalf("second wait = %s", got)
	}
	if len(waitCalls(r.h)) < 12 {
		t.Fatalf("waits = %v: the second wait must last the timeout", waitCalls(r.h))
	}
}

func TestRepeatedWaitWithoutTurnStateIgnoresALaggingActive(t *testing.T) {
	h, dir := hookedWait(t, 1)
	setTurnHooks(t, dir, false)
	h.ctl.WaitStatus, h.ctl.WaitErr = "active", nil
	if got := waitOut(t, h, dir); !strings.Contains(got, "needs-human") && !strings.Contains(got, "running") {
		t.Fatalf("first wait = %s", got)
	}
	// seen `active` when the record was written: the status turning active is no news
	if rec, have := readNH(t, dir, 1); have && rec.Status == "active" {
		again(h)
		h.ctl.WaitStatus, h.ctl.WaitErr = "", agterm.ErrTimeout
		waitOut(t, h, dir, "--timeout", "20")
		for _, c := range waitCalls(h) {
			if strings.HasPrefix(c, "active") {
				t.Fatalf("waits = %v: waited for active although it was already active", waitCalls(h))
			}
		}
	}
}

// An invalid report on a run without turn state, the status staying active:
// the record holds the real status, so the second wait does not take the
// existing active for the applier working again.
func TestRepeatedInvalidReportWithAStatusStuckOnActiveWithoutTurnState(t *testing.T) {
	h, dir := hookedWait(t, 1)
	setTurnHooks(t, dir, false)
	writeReport(t, dir, 1, "nope")
	h.ctl.WaitStatus, h.ctl.WaitErr = "active", nil
	want := `{"status":"needs-human","round":1,"reason":"invalid-report"}`
	if got := waitOut(t, h, dir); got != want {
		t.Fatalf("first wait = %s", got)
	}
	if rec, _ := readNH(t, dir, 1); rec.Status != "active" {
		t.Fatalf("record status = %q, want the real one (active)", rec.Status)
	}
	again(h)
	h.ctl.WaitStatus, h.ctl.WaitErr = "active", nil
	if got := waitOut(t, h, dir, "--timeout", "20"); got != want {
		t.Fatalf("second wait = %s", got)
	}
	if n := len(waitCalls(h)); n < 4 {
		t.Fatalf("waits = %v: the second wait returned at once", waitCalls(h))
	}
}

// A prompt opens in the last slice of a repeated wait, and the applier's report
// is on disk by then: the report decides, not a permission needs-human.
func TestRepeatedWaitBlockedSliceWithAReportOnDisk(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped})
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}}
	waitOut(t, h, dir)
	again(h)
	h.ctl.OnWait = func() { writeReport(t, dir, 1, doneReport) }
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "blocked"}}
	got := waitOut(t, h, dir)
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("second wait = %s", got)
	}
}

// The grace wait after the status turned active sees blocked while the report landed.
func TestRepeatedWaitGraceSliceBlockedWithAReportOnDisk(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnRunning})
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Err: agterm.ErrTimeout}, {Status: "blocked"}}
	if got := waitOut(t, h, dir); !strings.Contains(got, `"reason":"permission"`) {
		t.Fatalf("first wait = %s", got)
	}
	again(h)
	n := 0
	h.ctl.OnWait = func() {
		if n++; n == 2 {
			writeReport(t, dir, 1, doneReport)
		}
	}
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "active"}, {Status: "blocked"}}
	got := waitOut(t, h, dir)
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("second wait = %s", got)
	}
}

// An invalid report is rewritten (valid) while the status query of the first
// wait runs: the fresh report decides and no needs-human is recorded.
func TestInvalidReportRewrittenDuringTheStatusQuery(t *testing.T) {
	h, dir := hookedWait(t, 1)
	writeReport(t, dir, 1, "nope")
	h.ctl.OnWait = func() { writeReport(t, dir, 1, doneReport) }
	h.ctl.WaitStatus, h.ctl.WaitErr = "completed", nil
	got := waitOut(t, h, dir)
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("stdout = %s", got)
	}
	if _, have := readNH(t, dir, 1); have {
		t.Fatal("needs-human.json was written for a valid report")
	}
}
