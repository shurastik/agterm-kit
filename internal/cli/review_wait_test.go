package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/agterm/agtermtest"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

const (
	completedResult = `{"status":"completed","round":1,"findings":3,"verdict":"needs-attention"}`
	blockedResult   = `{"status":"blocked","round":1,"reason":"codex failed","findings":0}`
)

// waitDir makes a (non-interactive) run dir with an optional companion file
// and result.json.
func waitDir(t *testing.T, companion, result string) string {
	t.Helper()
	_, dir := runDir(t)
	if companion != "" {
		if err := os.WriteFile(filepath.Join(dir, "companion"), []byte(companion), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if result != "" {
		writeResultFile(t, dir, result)
	}
	return dir
}

func writeResultFile(t *testing.T, dir, result string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(rundir.RoundDir(dir, 1), "result.json"), []byte(result+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runWait(h *tenv, args ...string) int {
	return h.env.Main(context.Background(), append([]string{"review", "wait"}, args...))
}

func assertCalls(t *testing.T, f *agtermtest.Fake, want ...agtermtest.Call) {
	t.Helper()
	if len(want) == 0 && len(f.Calls) == 0 {
		return
	}
	if !reflect.DeepEqual(f.Calls, want) {
		t.Fatalf("calls = %v, want %v", f.Calls, want)
	}
}

// idir makes an interactive review at round 1 with companion C-1, out/
// and schema.json, as `review start` leaves it. The round counts as started.
func idir(t *testing.T) string {
	t.Helper()
	_, dir := runDir(t)
	if err := rundir.WriteJSON(dir, workerFile, reviewState{Worker: config.Worker{Harness: config.Codex}, Base: "main", Interactive: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "companion"), []byte("C-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareOut(dir); err != nil {
		t.Fatal(err)
	}
	markStarted(dir, 1)
	return dir
}

func writeOut(t *testing.T, dir string, k int, content string) {
	t.Helper()
	if err := os.WriteFile(outputPath(dir, k), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noStatus fails when agk set the reviewer companion's agent status: it
// belongs to the harness.
func noStatus(t *testing.T, h *tenv) {
	t.Helper()
	for _, c := range h.ctl.Calls {
		if c.Method == "Status" {
			t.Fatalf("agk set an agent status: %v", h.ctl.Calls)
		}
	}
}

func infos(h *tenv) []string {
	var out []string
	for _, c := range h.ctl.Calls {
		if c.Method == "Info" {
			out = append(out, c.Args[1])
		}
	}
	return out
}

func typed(h *tenv) []string {
	var out []string
	for _, c := range h.ctl.Calls {
		if c.Method == "Type" {
			out = append(out, c.Args[1])
		}
	}
	return out
}

func mainWait(timeout string) agtermtest.Call {
	return agtermtest.Call{Method: "Wait", Args: []string{"C-1", "completed,blocked,idle", timeout}}
}

func TestReviewWaitValidOutputMidTurnCompletes(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitStatus, h.ctl.WaitErr = "", agterm.ErrTimeout // the turn keeps running
	h.ctl.OnWait = func() { writeOut(t, dir, 1, threeFindings) }
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != completedResult+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	rd := rundir.RoundDir(dir, 1)
	assertResult(t, rd, "completed", 3)
	if !exists(filepath.Join(rd, "review.json")) {
		t.Fatal("review.json missing")
	}
	assertCalls(t, h.ctl,
		mainWait("30m0s"),
		agtermtest.Call{Method: "Info", Args: []string{"C-1", "codex r1: **3** findings (^[1 high](color: \"orange\"))", "0"}},
	)
	noStatus(t, h)
}

func TestReviewWaitValidOutputAlreadyThereNeedsNoWait(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, approve)
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"completed","round":1,"findings":0,"verdict":"approve"}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	// agterm may have reset a completed status: waiting would hang.
	if got := h.ctl.Methods(); !reflect.DeepEqual(got, []string{"Info"}) {
		t.Fatalf("calls = %v", h.ctl.Calls)
	}
	if got := infos(h); len(got) != 1 || got[0] != `codex r1: ^[approve](color: "green"), no findings` {
		t.Fatalf("infos = %q", got)
	}
}

func TestReviewWaitCompletedTurnWithValidOutput(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitStatus = "completed"
	h.ctl.OnWait = func() { writeOut(t, dir, 1, threeFindings) }
	if code := runWait(h, dir); code != 0 || h.out.String() != completedResult+"\n" {
		t.Fatalf("exit %d stdout %q stderr %q", code, h.out, h.err)
	}
	noStatus(t, h)
}

func TestReviewWaitInvalidOutputGetsOneFixupThenCompletes(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	rd := rundir.RoundDir(dir, 1)
	h.ctl.WaitSeq = []agtermtest.WaitResult{
		{Status: "completed"}, // the turn ends with an invalid file
		{Status: "idle"},      // typeWhenIdle: the turn is over
		{Status: "active"},    // the fix-up turn starts
	}
	h.ctl.OnType = func(_, _ string) { writeOut(t, dir, 1, threeFindings) }
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != completedResult+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	fix := filepath.Join(rd, "fixup-1.md")
	if got := typed(h); !reflect.DeepEqual(got, []string{"Read " + fix + " and follow it.\r"}) {
		t.Fatalf("typed = %q", got)
	}
	p := readFile(t, fix)
	if !strings.Contains(p, "verdict") || !strings.Contains(p, outputPath(dir, 1)) || !strings.Contains(p, filepath.Join(dir, "schema.json")) {
		t.Fatalf("fix-up prompt = %q", p)
	}
	if readFile(t, filepath.Join(rd, "fixups")) != "1\n" || !exists(fix+".started") {
		t.Fatal("the attempt and its start must be recorded")
	}
	noStatus(t, h)
}

// A fix-up line that codex keeps unsent in its input box gets one Enter of its
// own, and the attempt is recorded as started once active arrives.
func TestReviewWaitFixupLineNotPickedUpGetsOneEnter(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	rd := rundir.RoundDir(dir, 1)
	fix := filepath.Join(rd, "fixup-1.md")
	h.ctl.TextOut = "› Read " + fix + " and\n  follow it.\n" // the composer still holds the line
	h.ctl.WaitSeq = []agtermtest.WaitResult{
		{Status: "completed"},    // the turn ends with an invalid file
		{Status: "idle"},         // typeWhenIdle: the turn is over
		{Err: agterm.ErrTimeout}, // the first wait: the line is not picked up
		{Status: "idle"},         // current status
		{Status: "active"},       // the Enter submits it
	}
	h.ctl.OnType = func(_, text string) {
		if text == "\r" {
			writeOut(t, dir, 1, threeFindings)
		}
	}
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != completedResult+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := typed(h); !reflect.DeepEqual(got, []string{"Read " + fix + " and follow it.\r", "\r"}) {
		t.Fatalf("typed = %q: the line, then one Enter alone", got)
	}
	if !exists(fixupStartedFile(rd, 1)) || !roundStarted(dir, 1) {
		t.Fatal("the fix-up must be recorded as started once active arrives")
	}
	if h.err.Len() != 0 {
		t.Fatalf("stderr = %q: a recovered fix-up warns about nothing", h.err)
	}
	noStatus(t, h)
}

func TestReviewWaitThreeInvalidOutputsBlockTheRound(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	const bad = `{"verdict":"maybe"}`
	writeOut(t, dir, 1, bad)
	rd := rundir.RoundDir(dir, 1)
	h.ctl.WaitStatus = "completed" // every turn ends at once; every fix-up turn starts
	h.ctl.WaitSeq = []agtermtest.WaitResult{
		{Status: "completed"},                                       // turn 1 over
		{Status: "idle"}, {Status: "active"}, {Status: "completed"}, // fix-up 1 typed, started, over
		{Status: "idle"}, {Status: "active"}, // fix-up 2 typed, started
	}
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	want := `{"status":"blocked","round":1,"reason":"invalid review output","findings":0}` + "\n"
	if h.out.String() != want {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := len(typed(h)); got != 2 {
		t.Fatalf("fix-ups typed = %d, want 2", got)
	}
	if readFile(t, filepath.Join(rd, "output.json")) != bad {
		t.Fatal("the raw output must be kept")
	}
	if exists(filepath.Join(rd, "review.json")) {
		t.Fatal("review.json must not be written")
	}
	assertResult(t, rd, "blocked", 0)
	if got := infos(h); !reflect.DeepEqual(got, []string{"codex r1: invalid review output"}) {
		t.Fatalf("infos = %q", got)
	}
	noStatus(t, h)
}

func TestReviewWaitInvalidFileOutlastingTimeoutGivesRunning(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict": "needs-att`) // half written, the turn keeps running
	pollSlice = 5 * 1e9
	h.ctl.WaitErr = agterm.ErrTimeout
	runningScreen(h) // a codex turn shows its timer: the screen never settles
	if code := runWait(h, dir, "--timeout", "12"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":1}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := h.ctl.Methods(); !reflect.DeepEqual(got, []string{"Text", "Wait", "Text", "Wait", "Text", "Wait", "Text"}) {
		t.Fatalf("calls = %v", h.ctl.Calls)
	}
	if exists(filepath.Join(rundir.RoundDir(dir, 1), "result.json")) || len(typed(h)) != 0 {
		t.Fatal("nothing may be recorded or typed")
	}
}

func TestReviewWaitNoOutputNeedsHuman(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitStatus = "completed"
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"needs-human","round":1,"reason":"no-output"}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if exists(filepath.Join(rundir.RoundDir(dir, 1), "result.json")) {
		t.Fatal("no result.json for needs-human")
	}
	noStatus(t, h)
}

func TestReviewWaitPermissionNeedsHuman(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitStatus = "blocked"
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"needs-human","round":1,"reason":"permission"}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if exists(filepath.Join(rundir.RoundDir(dir, 1), "result.json")) {
		t.Fatal("no result.json for needs-human")
	}
	assertCalls(t, h.ctl, mainWait("30m0s"))
}

func TestReviewWaitSecondWaitAfterNeedsHumanCompletes(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitStatus = "completed"
	runWait(h, dir)
	if !strings.Contains(h.out.String(), "needs-human") {
		t.Fatalf("stdout = %q", h.out)
	}
	// The user talks the reviewer into writing its review.
	h.out.Reset()
	h.ctl.Calls = nil
	writeOut(t, dir, 1, threeFindings)
	if code := runWait(h, dir); code != 0 || h.out.String() != completedResult+"\n" {
		t.Fatalf("exit %d stdout %q", code, h.out)
	}
	assertResult(t, rundir.RoundDir(dir, 1), "completed", 3)
}

// fixup1Unconfirmed makes a run whose fix-up 1 was typed without `active`
// being seen afterwards, over an invalid file.
func fixup1Unconfirmed(t *testing.T, content string) (dir string) {
	t.Helper()
	dir = idir(t)
	writeOut(t, dir, 1, content)
	rd := rundir.RoundDir(dir, 1)
	if err := os.WriteFile(filepath.Join(rd, "fixups"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rd, "fixup-1.md"), []byte("fix"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

var activeBlocked = func(timeout string) agtermtest.Call {
	return agtermtest.Call{Method: "Wait", Args: []string{"C-1", "active,blocked", timeout}}
}

func TestReviewWaitUnconfirmedFixupTypesNoSecondOne(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	// The first wait types fix-up 1; its handshake times out.
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}, {Status: "idle"}, {Err: agterm.ErrTimeout}}
	h.ctl.WaitErr = agterm.ErrTimeout
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":1}`+"\n" || len(typed(h)) != 1 {
		t.Fatalf("stdout %q typed %q", h.out, typed(h))
	}
	rd := rundir.RoundDir(dir, 1)
	if exists(filepath.Join(rd, "fixup-1.md.started")) {
		t.Fatal("an unconfirmed fix-up must not be marked started")
	}
	// A new wait sees the old `completed` and the unchanged file: no second
	// fix-up, it waits for `active` and gives running at the timeout.
	h.out.Reset()
	h.ctl.Calls = nil
	h.ctl.WaitErr = agterm.ErrTimeout
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":1}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	assertCalls(t, h.ctl, activeBlocked("1m0s"))
	if exists(filepath.Join(rd, "result.json")) {
		t.Fatal("no outcome may be recorded")
	}
	noStatus(t, h)
}

func TestReviewWaitUnconfirmedFixupThenActiveOpensTheGate(t *testing.T) {
	h := newHarness(t, true)
	dir := fixup1Unconfirmed(t, `{"verdict":"maybe"}`)
	h.ctl.WaitSeq = []agtermtest.WaitResult{
		{Status: "active"},                   // the fix-up turn starts (gate opens)
		{Status: "completed"},                // and ends with the file still invalid
		{Status: "idle"}, {Status: "active"}, // fix-up 2 typed and started
		{Status: "completed"}, // fix-up 2 turn over, still invalid
	}
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	rd := rundir.RoundDir(dir, 1)
	if !exists(filepath.Join(rd, "fixup-1.md.started")) {
		t.Fatal("fix-up 1 must be marked started once active is seen")
	}
	if got := len(typed(h)); got != 1 || !exists(filepath.Join(rd, "fixup-2.md")) {
		t.Fatalf("typed %d, want exactly fix-up 2", got)
	}
	if !strings.Contains(h.out.String(), `"status":"blocked"`) {
		t.Fatalf("stdout = %q", h.out)
	}
}

func TestReviewWaitHalfRewrittenFileAfterUnconfirmedFixup(t *testing.T) {
	h := newHarness(t, true)
	dir := fixup1Unconfirmed(t, `{"verdict":"maybe"}`)
	pollSlice = 5 * 1e9
	h.ctl.WaitErr = agterm.ErrTimeout
	n := 0
	h.ctl.OnWait = func() {
		switch n++; n {
		case 1:
			writeOut(t, dir, 1, `{"verdict":"needs-attention","summ`) // half-rewritten
		case 2:
			writeOut(t, dir, 1, threeFindings)
		}
	}
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != completedResult+"\n" || len(typed(h)) != 0 {
		t.Fatalf("stdout %q typed %q", h.out, typed(h))
	}
	assertCalls(t, h.ctl, activeBlocked("5s"), activeBlocked("5s"),
		agtermtest.Call{Method: "Info", Args: []string{"C-1", "codex r1: **3** findings (^[1 high](color: \"orange\"))", "0"}})
}

func TestReviewWaitPermissionDuringUnconfirmedFixup(t *testing.T) {
	h := newHarness(t, true)
	dir := fixup1Unconfirmed(t, `{"verdict":"maybe"}`)
	h.ctl.WaitStatus = "blocked"
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"needs-human","round":1,"reason":"permission"}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if len(typed(h)) != 0 || exists(filepath.Join(rundir.RoundDir(dir, 1), "result.json")) {
		t.Fatal("nothing may be typed or recorded")
	}
}

func TestReviewWaitFixupRefusedIsTakenBack(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}, {Status: "blocked"}} // a prompt opens before typing
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"needs-human","round":1,"reason":"permission"}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	rd := rundir.RoundDir(dir, 1)
	if n, _ := readFixups(rd); n != 0 || exists(filepath.Join(rd, "fixup-1.md")) || len(typed(h)) != 0 {
		t.Fatalf("a refused fix-up must leave no trace (count %d)", n)
	}
}

func TestReviewWaitCancelledAndRunning(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitErr = agterm.ErrGone
	if code := runWait(h, dir); code != 0 || h.out.String() != `{"status":"cancelled","round":1}`+"\n" {
		t.Fatalf("exit %d stdout %q", code, h.out)
	}
	h = newHarness(t, true)
	h.ctl.WaitErr = agterm.ErrTimeout
	if code := runWait(h, dir, "--timeout", "60"); code != 0 || h.out.String() != `{"status":"running","round":1}`+"\n" {
		t.Fatalf("exit %d stdout %q", code, h.out)
	}
	assertCalls(t, h.ctl, mainWait("1m0s"))
}

func TestReviewWaitInfoLineHoldsNoReviewerText(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	evil := strings.Replace(threeFindings, `"title":"a"`, `"title":"\u001b]52;c;ZXZpbA==\u0007 clipboard"`, 1)
	writeOut(t, dir, 1, evil)
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	for _, s := range append(infos(h), h.out.String(), h.err.String()) {
		if strings.ContainsAny(s, "\x1b\x07") || strings.Contains(s, "clipboard") {
			t.Fatalf("reviewer text leaked: %q", s)
		}
	}
}

func TestReviewWaitRoundStartGate(t *testing.T) {
	// Round 1 whose start was never confirmed: a fresh session's idle must not
	// read as "turn over"; the wait begins at active, then waits for the end.
	h := newHarness(t, true)
	dir := idir(t)
	os.Remove(filepath.Join(rundir.RoundDir(dir, 1), startedFile))
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "active"}, {Status: "completed"}}
	h.ctl.OnWait = func() {
		if len(h.ctl.Calls) == 2 {
			writeOut(t, dir, 1, threeFindings)
		}
	}
	if code := runWait(h, dir); code != 0 || h.out.String() != completedResult+"\n" {
		t.Fatalf("exit %d stdout %q stderr %q", code, h.out, h.err)
	}
	if !roundStarted(dir, 1) {
		t.Fatal("seeing active confirms the round")
	}
	assertCalls(t, h.ctl,
		agtermtest.Call{Method: "Wait", Args: []string{"C-1", "active,blocked,completed", "30m0s"}},
		mainWait("30m0s"),
		agtermtest.Call{Method: "Info", Args: []string{"C-1", "codex r1: **3** findings (^[1 high](color: \"orange\"))", "0"}},
	)
}

// After `review send`, the companion may still show round 1's completed: the
// wait must not take it for round 2's outcome.
func TestReviewWaitSecondRoundIgnoresTheLastRoundsStatus(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, threeFindings)
	writeResultFile(t, dir, completedResult)
	rd, _ := rundir.MakeRound(dir, 2)
	os.WriteFile(filepath.Join(rd, "prompt.md"), []byte("R2"), 0o644)
	rundir.SetRound(dir, 2)
	h.ctl.WaitErr = agterm.ErrTimeout
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":2}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	assertCalls(t, h.ctl, activeBlocked("1m0s"))
}

func TestReviewWaitOtherWaitErrorExits1(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitErr = errors.New("socket refused")
	if code := runWait(h, dir); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if h.out.Len() != 0 || !strings.Contains(h.err.String(), "socket refused") {
		t.Fatalf("stdout %q stderr %q", h.out, h.err)
	}
}

func TestReviewWaitResultAlreadyThere(t *testing.T) {
	for name, res := range map[string]string{"completed": completedResult, "blocked": blockedResult} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, true)
			dir := idir(t)
			writeResultFile(t, dir, res)
			if code := runWait(h, dir); code != 0 || h.out.String() != res+"\n" {
				t.Fatalf("exit %d stdout %q", code, h.out)
			}
			assertCalls(t, h.ctl) // result.json decides: no wait
		})
	}
}

// 5.3: a run started by an older agk (companion, no interactive flag).
func TestReviewWaitOlderRunWithResult(t *testing.T) {
	h := newHarness(t, true)
	dir := waitDir(t, "C-1\n", completedResult)
	if code := runWait(h, dir); code != 0 || h.out.String() != completedResult+"\n" {
		t.Fatalf("exit %d stdout %q", code, h.out)
	}
	assertCalls(t, h.ctl)
}

func TestReviewWaitOlderRunWithoutResult(t *testing.T) {
	h := newHarness(t, true)
	dir := waitDir(t, "C-1\n", "")
	if code := runWait(h, dir); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if h.out.Len() != 0 || !strings.Contains(h.err.String(), "older agk") || !strings.Contains(h.err.String(), "new review") {
		t.Fatalf("stdout %q stderr %q", h.out, h.err)
	}
	assertCalls(t, h.ctl) // no Ctl wait call
}

func TestReviewWaitInline(t *testing.T) {
	// Outside agterm too: the inline path never touches agterm.
	h := newHarness(t, false)
	dir := waitDir(t, "", completedResult)
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != completedResult+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	assertCalls(t, h.ctl)
}

func TestReviewWaitInlineWithoutResult(t *testing.T) {
	h := newHarness(t, true)
	dir := waitDir(t, "", "")
	if code := runWait(h, dir); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if h.out.Len() != 0 || h.err.Len() == 0 {
		t.Fatalf("stdout %q stderr %q", h.out, h.err)
	}
	assertCalls(t, h.ctl)
}

func TestReviewWaitRejectsBadInput(t *testing.T) {
	cases := map[string]struct {
		companion, result string
		args              func(dir string) []string
	}{
		"no args":            {args: func(string) []string { return nil }},
		"two dirs":           {args: func(d string) []string { return []string{d, d} }},
		"not a run dir":      {args: func(d string) []string { return []string{filepath.Dir(d)} }},
		"missing dir":        {args: func(d string) []string { return []string{d + "-gone"} }},
		"zero timeout":       {args: func(d string) []string { return []string{d, "--timeout", "0"} }},
		"negative timeout":   {args: func(d string) []string { return []string{d, "--timeout", "-5"} }},
		"word timeout":       {args: func(d string) []string { return []string{d, "--timeout", "soon"} }},
		"empty companion":    {companion: "\n", args: func(d string) []string { return []string{d} }},
		"two-word companion": {companion: "C-1 C-2\n", args: func(d string) []string { return []string{d} }},
		"flag companion":     {companion: "--undoable\n", args: func(d string) []string { return []string{d} }},
		"bad result json":    {companion: "C-1\n", result: "nope", args: func(d string) []string { return []string{d} }},
		"unknown status":     {companion: "C-1\n", result: `{"status":"done"}`, args: func(d string) []string { return []string{d} }},
		"flat run dir":       {companion: "C-1\n", args: func(d string) []string { os.Remove(filepath.Join(d, rundir.RoundFile)); return []string{d} }},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, true)
			dir := waitDir(t, c.companion, c.result)
			if code := runWait(h, c.args(dir)...); code != 1 {
				t.Fatalf("exit %d, want 1 (stderr %q)", code, h.err)
			}
			if h.out.Len() != 0 || h.err.Len() == 0 {
				t.Fatalf("stdout %q stderr %q", h.out, h.err)
			}
			assertCalls(t, h.ctl)
		})
	}
}

func TestReviewHelpListsWait(t *testing.T) {
	h := newHarness(t, true)
	h.env.Main(context.Background(), []string{"review", "--help"})
	h.env.Main(context.Background(), []string{"--help"})
	if strings.Count(h.out.String(), "agk review wait <run-dir>") != 2 {
		t.Fatalf("help = %q", h.out)
	}
}

// A lost info-line update is retried, and the outcome is on disk regardless.
func TestReviewWaitRetriesInfoAndRecordsResult(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, threeFindings)
	h.ctl.InfoErr = errors.New("socket hiccup")
	if code := runWait(h, dir); code != 0 || h.out.String() != completedResult+"\n" {
		t.Fatalf("exit %d stdout %q", code, h.out)
	}
	if got := len(infos(h)); got != 3 {
		t.Fatalf("info attempts = %d, want 3", got)
	}
	assertResult(t, rundir.RoundDir(dir, 1), "completed", 3)
	noStatus(t, h)
}

// ticking makes h.env.Now a controllable clock and every scripted Wait cost
// the time it was asked to wait when it times out, or cost(call) otherwise.
func ticking(t *testing.T, h *tenv, cost func(timeout time.Duration, err error) time.Duration) *time.Time {
	t.Helper()
	now := time.Date(2026, 11, 5, 10, 0, 0, 0, time.Local)
	h.env.Now = func() time.Time { return now }
	waits := 0
	h.ctl.OnWait = func() {
		c := h.ctl.Calls[len(h.ctl.Calls)-1]
		d, err := time.ParseDuration(c.Args[2])
		if err != nil {
			t.Fatal(err)
		}
		var werr error
		if waits < len(h.ctl.WaitSeq) {
			werr = h.ctl.WaitSeq[0].Err // OnWait runs before the pop
		} else {
			werr = h.ctl.WaitErr
		}
		waits++
		now = now.Add(cost(d, werr))
	}
	return &now
}

func waitCost(d time.Duration, err error) time.Duration {
	if errors.Is(err, agterm.ErrTimeout) {
		return d
	}
	return 0
}

// One deadline for the whole wait: a finished turn with invalid output and a
// fix-up that never shows `active` must not run past --timeout.
func TestReviewWaitFixupHandshakeIsCappedByTheDeadline(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}, {Status: "idle"}, {Err: agterm.ErrTimeout}}
	h.ctl.WaitErr = agterm.ErrTimeout
	now := ticking(t, h, waitCost)
	start := *now
	if code := runWait(h, dir, "--timeout", "1"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":1}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if spent := now.Sub(start); spent > time.Second {
		t.Fatalf("the wait spent %v of a 1 s budget", spent)
	}
	for _, c := range h.ctl.Calls {
		if c.Method == "Wait" {
			if d, _ := time.ParseDuration(c.Args[2]); d > time.Second {
				t.Fatalf("a wait asked for %v: %v", d, c)
			}
		}
	}
	if len(typed(h)) != 1 {
		t.Fatalf("typed = %q", typed(h))
	}
}

// A status wait that took time leaves less for the next one.
func TestReviewWaitSuccessfulWaitsSpendTheBudget(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	os.Remove(filepath.Join(rundir.RoundDir(dir, 1), startedFile))
	// The first wait returns `active` after 40 s.
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "active"}}
	h.ctl.WaitErr = agterm.ErrTimeout
	n := 0
	ticking(t, h, func(d time.Duration, err error) time.Duration {
		if n++; n == 1 {
			return 40 * time.Second
		}
		return waitCost(d, err)
	})
	if code := runWait(h, dir, "--timeout", "100"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	assertCalls(t, h.ctl,
		agtermtest.Call{Method: "Wait", Args: []string{"C-1", "active,blocked,completed", "1m40s"}},
		mainWait("1m0s"),
	)
	if h.out.String() != `{"status":"running","round":1}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
}

// stuckSlices scripts a reviewer whose status never leaves active with 5 s
// slices: every Wait times out unless WaitSeq says otherwise.
func stuckSlices(h *tenv) {
	pollSlice = 5 * time.Second
	h.ctl.WaitErr = agterm.ErrTimeout
}

func TestReviewWaitCodexFixupFromSettledScreenWhenStatusStuck(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	rd := rundir.RoundDir(dir, 1)
	fix := filepath.Join(rd, "fixup-1.md")
	stuckSlices(h)
	h.ctl.TextOut = "idle composer\n› \n"
	h.ctl.WaitSeq = []agtermtest.WaitResult{
		{Err: agterm.ErrTimeout}, // wait step: the output file is there after one slice
		{Err: agterm.ErrTimeout}, // typeWhenIdle: one more slice to confirm the screen
		{Status: "active"},       // status check before the warning
		{Status: "active"},       // the fix-up turn starts
	}
	h.ctl.OnType = func(_, _ string) { writeOut(t, dir, 1, threeFindings) }
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != completedResult+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := typed(h); !reflect.DeepEqual(got, []string{"Read " + fix + " and follow it.\r"}) {
		t.Fatalf("typed = %q", got)
	}
	for _, want := range []string{"the reviewer C-1 still reports active", "its output file is on disk", "treating its turn as over"} {
		if !strings.Contains(h.err.String(), want) {
			t.Errorf("stderr lacks %q: %q", want, h.err)
		}
	}
	if readFile(t, filepath.Join(rd, "fixups")) != "1\n" || !exists(fixupStartedFile(rd, 1)) {
		t.Fatal("the attempt and its start must be recorded")
	}
	noStatus(t, h)
}

// runningScreen makes every screen read differ from the one before, the way a
// running codex turn's `Working (Ns …)` timer does.
func runningScreen(h *tenv) {
	n := 0
	h.ctl.OnText = func() { n++; h.ctl.TextOut = fmt.Sprintf("Working (%ds • esc to interrupt)\n", n*5) }
}

func TestReviewWaitCodexNoFixupIntoRunningTurn(t *testing.T) {
	cases := map[string]func(h *tenv){
		"screen still changing": func(h *tenv) {
			runningScreen(h)
		},
		"codex dialog": func(h *tenv) {
			h.ctl.TextOut = "Review these hooks?\n  Press Enter to confirm\n"
		},
		"screen cannot be read": func(h *tenv) { h.ctl.TextErr = errors.New("boom") },
	}
	for name, script := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, true)
			dir := idir(t)
			writeOut(t, dir, 1, `{"verdict":"maybe"}`)
			stuckSlices(h)
			script(h)
			if code := runWait(h, dir, "--timeout", "30"); code != 0 {
				t.Fatalf("exit %d: %s", code, h.err)
			}
			if h.out.String() != `{"status":"running","round":1}`+"\n" {
				t.Fatalf("stdout = %q", h.out)
			}
			if got := typed(h); len(got) != 0 {
				t.Fatalf("typed = %q: no fix-up into a running turn", got)
			}
			if exists(filepath.Join(rundir.RoundDir(dir, 1), "fixup-1.md")) {
				t.Fatal("no fix-up may be recorded")
			}
		})
	}
}

// The fallback needs an output file to judge: with none, a codex reviewer
// whose status is stuck keeps waiting, and its screen is never read.
func TestReviewWaitCodexNoOutputFileReadsNoScreen(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	stuckSlices(h)
	h.ctl.TextOut = "idle composer\n"
	if code := runWait(h, dir, "--timeout", "30"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":1}`+"\n" || textReads(h) != 0 || len(typed(h)) != 0 {
		t.Fatalf("stdout %q, %d screen reads, typed %q", h.out, textReads(h), typed(h))
	}
}

func TestReviewWaitClaudeReviewerKeepsStatusRule(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	if err := rundir.WriteJSON(dir, workerFile, reviewState{Worker: config.Worker{Harness: config.Claude}, Base: "main", Interactive: true}); err != nil {
		t.Fatal(err)
	}
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	stuckSlices(h)
	h.ctl.TextOut = "idle composer\n"
	if code := runWait(h, dir, "--timeout", "30"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":1}`+"\n" || textReads(h) != 0 || len(typed(h)) != 0 {
		t.Fatalf("stdout %q, %d screen reads, typed %q", h.out, textReads(h), typed(h))
	}
}

// Slow screen reads spend the wait's deadline too: with 5 s slices, 1 s reads
// and a 12 s wait, the settled screen is found only after the budget is gone,
// so no fix-up is typed and the wait gives running.
func TestReviewWaitCodexSlowScreenReadsReachTheDeadline(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	stuckSlices(h)
	h.ctl.TextOut = "idle composer\n"
	c := withClock(h)
	c.waits = []time.Duration{5 * time.Second, 5 * time.Second, 5 * time.Second, 5 * time.Second}
	for range 20 {
		c.texts = append(c.texts, time.Second)
	}
	if code := runWait(h, dir, "--timeout", "12"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":1}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := typed(h); len(got) != 0 {
		t.Fatalf("typed = %q: no fix-up after the deadline", got)
	}
	if exists(filepath.Join(rundir.RoundDir(dir, 1), "fixup-1.md")) {
		t.Fatal("no fix-up may be recorded")
	}
}

// Codex reviewer idle confirmed by its screen: the status alone does not
// count as the end of the turn.
func TestReviewWaitCodexIdleMidTurnCompletesOnValidOutput(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	pollSlice = 5 * time.Second
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "idle"}}
	h.ctl.WaitErr = agterm.ErrTimeout
	runningScreen(h)
	n := 0
	h.ctl.OnWait = func() {
		n++
		if n >= 3 {
			writeOut(t, dir, 1, threeFindings)
		}
	}
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != completedResult+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	noStatus(t, h)
}

func TestReviewWaitCodexIdleWithWorkingMarkerStaysRunning(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	pollSlice = 5 * time.Second
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "idle"}}
	h.ctl.WaitErr = agterm.ErrTimeout
	h.ctl.TextOut = "Working (5s • esc to interrupt)\n"
	if code := runWait(h, dir, "--timeout", "12"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":1}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := typed(h); len(got) != 0 {
		t.Fatalf("typed = %q: no fix-up into a running turn", got)
	}
}

func TestReviewWaitCodexIdleWithStillCleanScreenNeedsHuman(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	pollSlice = 5 * time.Second
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "idle"}}
	h.ctl.WaitErr = agterm.ErrTimeout
	h.ctl.TextOut = "idle composer\n"
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"needs-human","round":1,"reason":"no-output"}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if exists(filepath.Join(rundir.RoundDir(dir, 1), "result.json")) {
		t.Fatal("no result.json for needs-human")
	}
	noStatus(t, h)
}

func TestReviewWaitCodexCompletedDecidesWithoutScreenRead(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitStatus = "completed"
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"needs-human","round":1,"reason":"no-output"}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := textReads(h); got != 0 {
		t.Fatalf("screen reads = %d: a completed status decides without a screen", got)
	}
}

func TestReviewWaitCodexIdleWithUnreadableScreenNeedsHuman(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	pollSlice = 5 * time.Second
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "idle"}}
	h.ctl.WaitErr = agterm.ErrTimeout
	h.ctl.TextErr = errors.New("boom")
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"needs-human","round":1,"reason":"no-output"}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
}

func TestReviewWaitClaudeIdleNeedsHumanWithoutScreenRead(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	if err := rundir.WriteJSON(dir, workerFile, reviewState{Worker: config.Worker{Harness: config.Claude}, Base: "main", Interactive: true}); err != nil {
		t.Fatal(err)
	}
	h.ctl.WaitStatus = "idle"
	h.ctl.TextOut = "idle composer\n"
	if code := runWait(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"needs-human","round":1,"reason":"no-output"}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := textReads(h); got != 0 {
		t.Fatalf("screen reads = %d: a claude reviewer's idle decides on the status", got)
	}
}

func TestReviewWaitCodexIdleWithInvalidOutputGetsFixup(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	rd := rundir.RoundDir(dir, 1)
	fix := filepath.Join(rd, "fixup-1.md")
	pollSlice = 5 * time.Second
	h.ctl.WaitSeq = []agtermtest.WaitResult{
		{Status: "idle"},         // the turn ends with an invalid file
		{Err: agterm.ErrTimeout}, // the confirmation wait, slice 1
		{Err: agterm.ErrTimeout}, // the confirmation wait, slice 2
		{Status: "idle"},         // typeWhenIdle: the turn is over
		{Status: "active"},       // the fix-up turn starts
	}
	h.ctl.TextOut = "idle composer\n"
	h.ctl.OnType = func(_, _ string) { writeOut(t, dir, 1, threeFindings) }
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != completedResult+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := typed(h); !reflect.DeepEqual(got, []string{"Read " + fix + " and follow it.\r"}) {
		t.Fatalf("typed = %q", got)
	}
	if !exists(fix + ".started") {
		t.Fatal("the fix-up must be recorded as started")
	}
	noStatus(t, h)
}

func TestReviewWaitCodexIdleWithChangingScreenCompletesOnValidOutput(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	writeOut(t, dir, 1, `{"verdict":"maybe"}`)
	pollSlice = 5 * time.Second
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "idle"}}
	h.ctl.WaitErr = agterm.ErrTimeout
	runningScreen(h)
	n := 0
	h.ctl.OnWait = func() {
		n++
		if n >= 3 {
			writeOut(t, dir, 1, threeFindings)
		}
	}
	if code := runWait(h, dir, "--timeout", "60"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != completedResult+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
	if got := typed(h); len(got) != 0 {
		t.Fatalf("typed = %q: no fix-up into a running turn", got)
	}
	noStatus(t, h)
}

// A screen read that the deadline cuts short confirms nothing: running, not
// a needs-human.
func TestReviewWaitCodexIdleHungScreenReadGivesRunning(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	pollSlice = 600 * time.Millisecond
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "idle"}}
	h.ctl.WaitErr = agterm.ErrTimeout
	h.ctl.TextBlocks = true
	if code := runWait(h, dir, "--timeout", "1"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"status":"running","round":1}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
}

// Repeated review wait on an unchanged needs-human.

const (
	noOutput         = `{"status":"needs-human","round":1,"reason":"no-output"}` + "\n"
	permissionPrompt = `{"status":"needs-human","round":1,"reason":"permission"}` + "\n"
)

// reviewNH runs the first wait of a review whose status is status, which has to
// print want and record it, and prepares h for the repeated wait: 5 s slices
// that all time out unless WaitSeq says otherwise.
func reviewNH(t *testing.T, status, want string) (*tenv, string) {
	t.Helper()
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitStatus = status
	h.ctl.TextErr = errors.New("boom") // an idle counts at once
	if status == "idle" {
		h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "idle"}, {Err: agterm.ErrTimeout}}
		pollSlice = 5 * time.Second
	}
	if code := runWait(h, dir); code != 0 || h.out.String() != want {
		t.Fatalf("first wait: exit %d stdout %q stderr %q", code, h.out, h.err)
	}
	again(h)
	pollSlice = 5 * time.Second
	h.ctl.TextErr = nil
	h.ctl.WaitStatus, h.ctl.WaitErr = "", agterm.ErrTimeout
	return h, dir
}

// timeouts is n waits that time out, then the given answers.
func timeouts(n int, then ...agtermtest.WaitResult) []agtermtest.WaitResult {
	return append(repeatWait(agtermtest.WaitResult{Err: agterm.ErrTimeout}, n), then...)
}

func rewait(t *testing.T, h *tenv, dir, want string, args ...string) {
	t.Helper()
	if code := runWait(h, append([]string{dir}, args...)...); code != 0 || h.out.String() != want {
		t.Fatalf("exit %d stdout %q stderr %q, want %q", code, h.out, h.err, want)
	}
}

func TestReviewNeedsHumanIsRecorded(t *testing.T) {
	for _, c := range []struct{ status, want, reason string }{
		{"completed", noOutput, "no-output"},
		{"idle", noOutput, "no-output"},
		{"blocked", permissionPrompt, "permission"},
	} {
		t.Run(c.status, func(t *testing.T) {
			_, dir := reviewNH(t, c.status, c.want)
			want := fmt.Sprintf(`{"reason":%q,"status":%q}`, c.reason, c.status)
			got := strings.Join(strings.Fields(readFile(t, filepath.Join(rundir.RoundDir(dir, 1), "needs-human.json"))), "")
			if got != want {
				t.Fatalf("needs-human.json = %s, want %s", got, want)
			}
		})
	}
}

func TestReviewWaitOtherOutcomesAreNotRecorded(t *testing.T) {
	h := newHarness(t, true)
	dir := idir(t)
	h.ctl.WaitErr = agterm.ErrTimeout
	rewait(t, h, dir, `{"status":"running","round":1}`+"\n")
	if _, have := readNH(t, dir, 1); have {
		t.Fatal("a running outcome wrote needs-human.json")
	}
}

func TestReviewRepeatedWaitOnAnUnansweredQuestionLastsTheTimeout(t *testing.T) {
	h, dir := reviewNH(t, "completed", noOutput)
	h.ctl.WaitSeq = timeouts(12, agtermtest.WaitResult{Status: "completed"})
	rewait(t, h, dir, noOutput, "--timeout", "60")
	calls := waitCalls(h)
	if len(calls) != 13 {
		t.Fatalf("waits = %v, want 12 slices and one decision", calls)
	}
	for _, c := range calls[:12] {
		if c != "active,blocked 5s" {
			t.Fatalf("waits = %v", calls)
		}
	}
}

// The user visited the companion (idle): the decision after the timeout still
// needs the screen, so it gets the time to read it twice.
func TestReviewRepeatedWaitOnACodexIdleDecidesAfterTheTimeout(t *testing.T) {
	cases := map[string]struct {
		screen func(h *tenv)
		want   string
	}{
		"still screen":    {func(h *tenv) { h.ctl.TextOut = "idle composer\n" }, noOutput},
		"changing screen": {runningScreen, `{"status":"running","round":1}` + "\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h, dir := reviewNH(t, "idle", noOutput)
			c.screen(h)
			h.ctl.WaitSeq = timeouts(12, agtermtest.WaitResult{Status: "idle"})
			rewait(t, h, dir, c.want, "--timeout", "60")
			if n := len(waitCalls(h)); n < 14 {
				t.Fatalf("waits = %v", waitCalls(h))
			}
		})
	}
}

func TestReviewRepeatedWaitFollowsAResumedReviewer(t *testing.T) {
	h, dir := reviewNH(t, "completed", noOutput)
	h.ctl.WaitSeq = timeouts(1, agtermtest.WaitResult{Status: "active"})
	n := 0
	h.ctl.OnWait = func() {
		if n++; n == 4 {
			writeOut(t, dir, 1, threeFindings)
		}
	}
	rewait(t, h, dir, completedResult+"\n")
	if n != 4 {
		t.Fatalf("waits = %v", waitCalls(h))
	}
}

// A resumed reviewer ends the recorded situation: a question it asks later is
// news, not the one already reported.
func TestReviewWaitAfterAResumedTurnReportsANewQuestionAtOnce(t *testing.T) {
	h, dir := reviewNH(t, "completed", noOutput)
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "active"}}
	rewait(t, h, dir, `{"status":"running","round":1}`+"\n", "--timeout", "10")
	again(h)
	h.ctl.WaitStatus, h.ctl.WaitErr = "completed", nil
	rewait(t, h, dir, noOutput)
	if got := waitCalls(h); len(got) != 1 {
		t.Fatalf("waits = %v", got)
	}
}

func TestReviewRepeatedWaitWithOutputOnDiskCompletesAtOnce(t *testing.T) {
	h, dir := reviewNH(t, "completed", noOutput)
	writeOut(t, dir, 1, threeFindings)
	rewait(t, h, dir, completedResult+"\n")
	if got := waitCalls(h); len(got) != 0 {
		t.Fatalf("waits = %v", got)
	}
}

func TestReviewRepeatedWaitOutputAppearsWhileHolding(t *testing.T) {
	h, dir := reviewNH(t, "completed", noOutput)
	n := 0
	h.ctl.OnWait = func() {
		if n++; n == 3 {
			writeOut(t, dir, 1, threeFindings)
		}
	}
	rewait(t, h, dir, completedResult+"\n")
	if n != 3 {
		t.Fatalf("waits = %v", waitCalls(h))
	}
}

func TestReviewRepeatedWaitOnANewPromptIsPermissionAtOnce(t *testing.T) {
	h, dir := reviewNH(t, "completed", noOutput)
	h.ctl.WaitSeq = timeouts(1, agtermtest.WaitResult{Status: "blocked"})
	rewait(t, h, dir, permissionPrompt)
	if got := waitCalls(h); len(got) != 2 {
		t.Fatalf("waits = %v", got)
	}
	if rec, _ := readNH(t, dir, 1); rec.Reason != "permission" || rec.Status != "blocked" {
		t.Fatalf("record = %+v: the new prompt is the last printed outcome", rec)
	}
}

func TestReviewRepeatedWaitOnAnOpenPromptWaitsUntilItIsAnswered(t *testing.T) {
	h, dir := reviewNH(t, "blocked", permissionPrompt)
	h.ctl.WaitSeq = timeouts(2, agtermtest.WaitResult{Status: "active"})
	n := 0
	h.ctl.OnWait = func() {
		if n++; n == 4 {
			writeOut(t, dir, 1, threeFindings)
		}
	}
	rewait(t, h, dir, completedResult+"\n")
	if got := waitCalls(h)[0]; got != "active,completed,idle 5s" {
		t.Fatalf("waits = %v", waitCalls(h))
	}
}

func TestReviewRepeatedWaitCompanionGone(t *testing.T) {
	h, dir := reviewNH(t, "completed", noOutput)
	h.ctl.WaitErr = agterm.ErrGone
	rewait(t, h, dir, `{"status":"cancelled","round":1}`+"\n")
}

// An active that was already there when the record was written is no news.
func TestReviewRepeatedWaitIgnoresALaggingActive(t *testing.T) {
	h, dir := reviewNH(t, "completed", noOutput)
	if err := rundir.WriteJSON(rundir.RoundDir(dir, 1), "needs-human.json", map[string]string{"reason": "no-output", "status": "active"}); err != nil {
		t.Fatal(err)
	}
	rewait(t, h, dir, `{"status":"running","round":1}`+"\n", "--timeout", "10")
	for _, c := range waitCalls(h) {
		if strings.HasPrefix(c, "active") {
			t.Fatalf("waits = %v", waitCalls(h))
		}
	}
}

func TestReviewWaitWithoutARecordOfTheRoundDecidesAtOnce(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"no record": func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(rundir.RoundDir(dir, 1), "needs-human.json")); err != nil {
				t.Fatal(err)
			}
		},
		"record of round 1, now round 2": func(t *testing.T, dir string) {
			if _, err := rundir.MakeRound(dir, 2); err != nil {
				t.Fatal(err)
			}
			if err := rundir.SetRound(dir, 2); err != nil {
				t.Fatal(err)
			}
			markStarted(dir, 2)
		},
	}
	for name, prep := range cases {
		t.Run(name, func(t *testing.T) {
			h, dir := reviewNH(t, "completed", noOutput)
			prep(t, dir)
			h.ctl.WaitStatus, h.ctl.WaitErr = "completed", nil
			if code := runWait(h, dir); code != 0 || !strings.Contains(h.out.String(), `"reason":"no-output"`) {
				t.Fatalf("exit %d stdout %q", code, h.out)
			}
			if got := waitCalls(h); len(got) != 1 || !strings.HasPrefix(got[0], "completed,blocked,idle") {
				t.Fatalf("waits = %v", got)
			}
		})
	}
}

// The reviewer finished and its companion was closed within one Wait of the
// hold: the output file decides first, as in the normal wait.
func TestReviewRepeatedWaitGoneWithOutputOnDisk(t *testing.T) {
	cases := map[string]struct{ output, want string }{
		"valid":   {threeFindings, completedResult + "\n"},
		"invalid": {`{"verdict":"maybe"}`, `{"status":"cancelled","round":1}` + "\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h, dir := reviewNH(t, "completed", noOutput)
			h.ctl.WaitErr = agterm.ErrGone
			h.ctl.OnWait = func() { writeOut(t, dir, 1, c.output) }
			rewait(t, h, dir, c.want)
			if got := typed(h); len(got) != 0 {
				t.Fatalf("typed = %q: no fix-up into a closed companion", got)
			}
			rd := rundir.RoundDir(dir, 1)
			if name == "valid" {
				assertResult(t, rd, "completed", 3)
			} else if exists(filepath.Join(rd, "result.json")) || exists(filepath.Join(rd, "fixup-1.md")) {
				t.Fatal("nothing may be recorded for a cancelled round")
			}
		})
	}
}

// The companion goes with next to nothing left of the timeout: the decision
// after the hold is still the one of a closed companion, not running.
func TestReviewRepeatedWaitGoneAtTheEndOfTheBudget(t *testing.T) {
	for name, c := range map[string]struct{ output, want string }{
		"valid":   {threeFindings, completedResult + "\n"},
		"invalid": {`{"verdict":"maybe"}`, `{"status":"cancelled","round":1}` + "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			h, dir := reviewNH(t, "completed", noOutput)
			clock := withClock(h)
			clock.texts = []time.Duration{200 * time.Millisecond}
			pollSlice = 4900 * time.Millisecond
			h.ctl.WaitSeq = timeouts(1) // 100 ms are left
			h.ctl.WaitErr = agterm.ErrGone
			n := 0
			h.ctl.OnWait = func() {
				if n++; n == 2 {
					writeOut(t, dir, 1, c.output)
				}
			}
			rewait(t, h, dir, c.want, "--timeout", "5")
			if got := typed(h); len(got) != 0 {
				t.Fatalf("typed = %q", got)
			}
		})
	}
}
