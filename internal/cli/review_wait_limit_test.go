package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// Tests of `agk review wait` on a reviewer stopped by a usage limit, on the
// scripted clock of limitClock.

const (
	codexLimitAt728 = "• Let me look at the diff.\n\n■ You’ve hit your usage limit. Upgrade to Pro (https://chatgpt.com/explore/pro), visit https://chatgpt.com/\nsettings/usage to purchase more credits or try again at 7:28 PM.\n\n\n› Ask Codex to do anything\n\n  GPT-6.2 Sol high · Context 27% left · …\n"
	codexIdleBox    = "\n\n› Ask Codex to do anything\n\n  GPT-6.2 Sol high · Context 27% left · …\n"
	badOutput       = `{"verdict":"maybe"}`
)

type reviewLimitRig struct {
	t   *testing.T
	h   *tenv
	c   *limitClock
	dir string
}

// newReviewLimit is an interactive review whose round 1 started at 18:26, seen
// by a wait at now.
func newReviewLimit(t *testing.T, harnessName string, now time.Time) *reviewLimitRig {
	t.Helper()
	h := newHarness(t, true)
	r := &reviewLimitRig{t: t, h: h, c: newLimitClock(h, now), dir: idir(t)}
	pollSlice = 5 * time.Second
	if harnessName != config.Codex {
		if err := rundir.WriteJSON(r.dir, workerFile, reviewState{Worker: config.Worker{Harness: harnessName}, Base: "main", Interactive: true}); err != nil {
			t.Fatal(err)
		}
		r.c.status = "completed"
	}
	r.startedAt(1, limitT0.Add(-4*time.Minute))
	return r
}

func (r *reviewLimitRig) startedAt(k int, at time.Time) {
	r.t.Helper()
	if err := os.Chtimes(filepath.Join(rundir.RoundDir(r.dir, k), "prompt.md"), at, at); err != nil {
		r.t.Fatal(err)
	}
}

// claudeLimit writes what the reviewer's failed hook records.
func (r *reviewLimitRig) claudeLimit(failed, resets time.Time) {
	r.t.Helper()
	rec := limitHitRecord{FailedAt: failed.UTC().Format(time.RFC3339Nano)}
	if !resets.IsZero() {
		rec.ResetsAt = resets.Format(time.RFC3339)
	}
	if err := rundir.WriteJSON(r.dir, limitHitFile, rec); err != nil {
		r.t.Fatal(err)
	}
}

func (r *reviewLimitRig) wait(args ...string) string {
	r.t.Helper()
	r.h.out.Reset()
	r.h.err.Reset()
	if code := runWait(r.h, append([]string{r.dir}, args...)...); code != 0 {
		r.t.Fatalf("exit %d: %s", code, r.h.err)
	}
	return strings.TrimSpace(r.h.out.String())
}

func (r *reviewLimitRig) want(got, want string) {
	r.t.Helper()
	if got != want {
		r.t.Fatalf("stdout = %s, want %s\nstderr: %s", got, want, r.h.err)
	}
}

func (r *reviewLimitRig) nothingTyped() {
	r.t.Helper()
	if len(r.c.typed) != 0 {
		r.t.Fatalf("typed %q", r.c.typed)
	}
}

// untouched: no fix-up, no recorded outcome.
func (r *reviewLimitRig) untouched() {
	r.t.Helper()
	rd := rundir.RoundDir(r.dir, 1)
	for _, f := range []string{"result.json", "fixup-1.md", "fixup-3.md"} {
		if exists(filepath.Join(rd, f)) {
			r.t.Fatalf("%s written", f)
		}
	}
	r.nothingTyped()
}

func (r *reviewLimitRig) line() string {
	return limitLine(r.dir, 1) + "\r"
}

func (r *reviewLimitRig) textCalls() int {
	n := 0
	for _, c := range r.c.Calls {
		if c.Method == "Text" {
			n++
		}
	}
	return n
}

const running728 = `{"status":"running","round":1,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`

var reset728 = limitT0.Add(58 * time.Minute)

func TestReviewWaitCodexLimitWaitsForTheReset(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.TextOut = codexLimitAt728
	r.want(r.wait("--timeout", "60"), running728)
	r.untouched()
	if !strings.Contains(r.h.err.String(), "2026-12-24T19:28:00+02:00") {
		t.Fatalf("stderr = %q", r.h.err)
	}
}

func TestReviewWaitCodexOldLimitFurtherUpIsNoOutput(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.TextOut = strings.Replace(codexLimitAt728, "› Ask", "• Which of the two did you mean?\n\n› Ask", 1)
	r.want(r.wait(), `{"status":"needs-human","round":1,"reason":"no-output"}`)
}

func TestReviewWaitCodexQuotedLimitIsNoOutput(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.TextOut = "• The screen said:\n  ■ You’ve hit your usage limit. … try again at 7:28 PM." + codexIdleBox
	r.want(r.wait(), `{"status":"needs-human","round":1,"reason":"no-output"}`)
}

func TestReviewWaitCodexLimitWithInvalidOutputGetsNoFixup(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.TextOut = codexLimitAt728
	writeOut(t, r.dir, 1, badOutput)
	r.want(r.wait("--timeout", "60"), running728)
	r.untouched()
}

func TestReviewWaitCodexLimitOnASettledScreen(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.status = "active"
	r.c.TextOut = codexLimitAt728
	writeOut(t, r.dir, 1, badOutput)
	r.want(r.wait("--timeout", "30"), running728)
	r.untouched()
	if n, err := readFixups(rundir.RoundDir(r.dir, 1)); err != nil || n != 0 {
		t.Fatalf("fix-ups = %d %v", n, err)
	}
}

// After the reset the line goes into the settled reviewer whose status never
// left active.
func TestReviewWaitCodexSettledLimitIsContinued(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.status = "active"
	r.c.TextOut = codexLimitAt728
	writeOut(t, r.dir, 1, badOutput)
	r.c.onType = func(string) { writeOut(t, r.dir, 1, approve) }
	got := r.wait("--timeout", "7200")
	r.want(got, `{"status":"completed","round":1,"findings":0,"verdict":"approve"}`)
	if len(r.c.typed) != 1 || r.c.typed[0] != r.line() {
		t.Fatalf("typed %q", r.c.typed)
	}
}

func TestReviewWaitLimitAfterTheLastFixup(t *testing.T) {
	for _, harnessName := range []string{config.Codex, config.Claude} {
		r := newReviewLimit(t, harnessName, limitT0)
		if harnessName == config.Codex {
			r.c.TextOut = codexLimitAt728
		} else {
			r.claudeLimit(limitT0, reset728)
		}
		writeOut(t, r.dir, 1, badOutput)
		rd := rundir.RoundDir(r.dir, 1)
		if err := writeFixups(rd, 2); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fixupStartedFile(rd, 2), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		r.want(r.wait("--timeout", "60"), running728)
		r.untouched()
	}
}

func TestReviewWaitClaudeLimitWaitsForTheReset(t *testing.T) {
	r := newReviewLimit(t, config.Claude, limitT0)
	r.claudeLimit(limitT0, limitT0.Add(130*time.Minute))
	r.want(r.wait("--timeout", "60"), `{"status":"running","round":1,"reason":"limit","resets_at":"2026-12-24T20:40:00+02:00"}`)
	r.untouched()
	if r.textCalls() != 0 {
		t.Fatal("a claude reviewer's limit is read from its record, not the screen")
	}
}

func TestReviewWaitCompletedCodexStatusReadsNoScreen(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.status = "completed"
	r.c.TextOut = codexLimitAt728
	r.want(r.wait(), `{"status":"needs-human","round":1,"reason":"no-output"}`)
	if n := r.textCalls(); n != 0 {
		t.Fatalf("%d screen reads", n)
	}
}

// The round started at 18:26 and the wait comes at 21:00: the reset has passed
// at 19:28, it is not tomorrow's.
func TestReviewWaitCodexMessageReadAfterTheReset(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0.Add(150*time.Minute))
	r.c.TextOut = codexLimitAt728
	r.c.onType = func(string) { writeOut(t, r.dir, 1, approve) }
	r.want(r.wait(), `{"status":"completed","round":1,"findings":0,"verdict":"approve"}`)
	if len(r.c.typed) != 1 || r.c.typed[0] != r.line() {
		t.Fatalf("typed %q", r.c.typed)
	}
	if waited := r.c.typeAt[0].Sub(limitT0.Add(150 * time.Minute)); waited > time.Minute {
		t.Fatalf("typed after %v", waited)
	}
}

// A line that never starts leaves the same message on the screen: the reset
// stays 19:28, two more lines follow 10 minutes apart, then the user is needed.
func TestReviewWaitSameCodexMessageAfterALateLine(t *testing.T) {
	start := limitT0.Add(150 * time.Minute) // 21:00
	r := newReviewLimit(t, config.Codex, start)
	r.c.TextOut = codexLimitAt728
	r.c.onType = func(string) { r.c.status = "idle" }
	r.want(r.wait("--timeout", "3600"), `{"status":"needs-human","round":1,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`)
	var lines []time.Duration
	for i, s := range r.c.typed {
		if s == r.line() {
			lines = append(lines, r.c.typeAt[i].Sub(start))
		}
	}
	if len(lines) != limitLines {
		t.Fatalf("typed %q", r.c.typed)
	}
	for i := 1; i < len(lines); i++ {
		if gap := lines[i] - lines[i-1]; gap < 10*time.Minute || gap > 11*time.Minute {
			t.Fatalf("lines at %v", lines)
		}
	}
	if len(r.c.typed) > 2*limitLines {
		t.Fatalf("typed %q", r.c.typed)
	}
}

func TestReviewWaitCodexContinuedAfterTheReset(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.TextOut = codexLimitAt728
	r.c.onType = func(string) { writeOut(t, r.dir, 1, threeFindings) }
	r.want(r.wait("--timeout", "7200"), completedResult)
	if len(r.c.typed) != 1 || r.c.typed[0] != r.line() || !r.c.typeAt[0].Equal(reset728.Add(3*time.Minute)) {
		t.Fatalf("typed %q at %v", r.c.typed, r.c.typeAt)
	}
	if !strings.Contains(r.h.err.String(), "line 1") {
		t.Fatalf("stderr = %q", r.h.err)
	}
}

func TestReviewWaitClaudeContinuedAfterTheReset(t *testing.T) {
	r := newReviewLimit(t, config.Claude, limitT0)
	r.claudeLimit(limitT0, reset728)
	r.c.onType = func(string) {
		// The turn-start hook removes the record.
		if err := os.Remove(filepath.Join(r.dir, limitHitFile)); err != nil {
			t.Fatal(err)
		}
		writeOut(t, r.dir, 1, threeFindings)
	}
	r.want(r.wait("--timeout", "7200"), completedResult)
	if len(r.c.typed) != 1 || r.c.typed[0] != r.line() {
		t.Fatalf("typed %q", r.c.typed)
	}
}

// The user types into the reviewer two days before the weekly reset.
func TestReviewWaitLimitLiftedEarly(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.TextOut = "■ You’ve hit your usage limit. … or try again at Dec 27th, 2026 2:13 AM." + codexIdleBox
	r.c.onSleep = func() {
		if r.c.now.Sub(limitT0) >= time.Hour {
			r.c.status, r.c.onSleep = "active", func() { writeOut(t, r.dir, 1, threeFindings) }
		}
	}
	r.want(r.wait("--timeout", "300000"), completedResult)
	r.nothingTyped()
}

func TestReviewWaitLimitWithoutAResetTime(t *testing.T) {
	r := newReviewLimit(t, config.Codex, limitT0)
	r.c.TextOut = "■ You’ve hit your usage limit. Upgrade to Plus or try again later." + codexIdleBox
	r.want(r.wait(), `{"status":"needs-human","round":1,"reason":"limit"}`)
	r.untouched()
}

func TestReviewWaitLimitPermissionPrompt(t *testing.T) {
	r := newReviewLimit(t, config.Claude, limitT0)
	r.claudeLimit(limitT0, reset728)
	// The prompt opens while the wait holds for the reset.
	r.c.Fake.OnWait = func() {
		last := r.c.Calls[len(r.c.Calls)-1]
		if last.Args[1] == "blocked,active" {
			r.c.status = "blocked"
		}
	}
	r.want(r.wait(), `{"status":"needs-human","round":1,"reason":"permission"}`)
}

func TestReviewWaitLimitCompanionClosed(t *testing.T) {
	r := newReviewLimit(t, config.Claude, limitT0)
	r.claudeLimit(limitT0, reset728)
	r.c.onSleep = func() { r.c.gone = true }
	r.c.status = "completed"
	r.want(r.wait(), `{"status":"cancelled","round":1}`)
}

// ---- proof of a start that was never seen ----

// round2 makes round 2 current, sent at 18:28 and never seen active.
func (r *reviewLimitRig) round2() {
	r.t.Helper()
	if err := initRound(r.dir, 2, "PROMPT 2", "", ""); err != nil {
		r.t.Fatal(err)
	}
	r.startedAt(2, limitT0.Add(-2*time.Minute))
}

const running728r2 = `{"status":"running","round":2,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`

func TestReviewWaitLimitRecordProvesTheRoundStarted(t *testing.T) {
	r := newReviewLimit(t, config.Claude, limitT0)
	r.round2()
	r.claudeLimit(limitT0.Add(-time.Minute), reset728)
	r.want(r.wait("--timeout", "60"), running728r2)
	if !roundStarted(r.dir, 2) {
		t.Fatal("the round's start must be recorded")
	}
}

func TestReviewWaitOlderLimitRecordProvesNothing(t *testing.T) {
	r := newReviewLimit(t, config.Claude, limitT0)
	r.round2()
	r.claudeLimit(limitT0.Add(-3*time.Minute), reset728)
	r.want(r.wait("--timeout", "60"), `{"status":"running","round":2}`)
	if roundStarted(r.dir, 2) {
		t.Fatal("the round has not started")
	}
}

func TestReviewWaitLimitRecordProvesTheFixupStarted(t *testing.T) {
	for name, tc := range map[string]struct {
		failed time.Duration
		want   string
	}{
		"newer record": {-time.Minute, running728},
		"older record": {-3 * time.Minute, `{"status":"running","round":1}`},
	} {
		r := newReviewLimit(t, config.Claude, limitT0)
		writeOut(t, r.dir, 1, badOutput)
		rd := rundir.RoundDir(r.dir, 1)
		fix := fixupFile(rd, 1)
		if err := os.WriteFile(fix, []byte("fix"), 0o644); err != nil {
			t.Fatal(err)
		}
		sent := limitT0.Add(-2 * time.Minute)
		if err := os.Chtimes(fix, sent, sent); err != nil {
			t.Fatal(err)
		}
		if err := writeFixups(rd, 1); err != nil {
			t.Fatal(err)
		}
		r.claudeLimit(limitT0.Add(tc.failed), reset728)
		if got := r.wait("--timeout", "60"); got != tc.want {
			t.Errorf("%s: stdout = %s, want %s", name, got, tc.want)
		}
		if exists(fixupStartedFile(rd, 1)) != (tc.want == running728) {
			t.Errorf("%s: fix-up started marker = %v", name, exists(fixupStartedFile(rd, 1)))
		}
	}
}

// ---- waiting again ----

const needs728 = `{"status":"needs-human","round":1,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`

// spent is a claude reviewer that was asked three times and is still stopped.
func spentLimit(t *testing.T) *reviewLimitRig {
	t.Helper()
	r := newReviewLimit(t, config.Claude, limitT0.Add(150*time.Minute))
	r.claudeLimit(limitT0, reset728)
	writeLimitRecord(r.dir, 1, limitRecordOf(reset728, limitT0, limitLines, limitT0.Add(100*time.Minute)))
	return r
}

func TestReviewWaitAgainOnALimitHolds(t *testing.T) {
	for name, output := range map[string]string{"no file": "", "invalid file": badOutput} {
		r := spentLimit(t)
		if output != "" {
			writeOut(t, r.dir, 1, output)
		}
		r.want(r.wait(), needs728)
		var rec reviewNeedsHuman
		if have, err := rundir.ReadJSON(rundir.RoundDir(r.dir, 1), needsHumanFile, &rec); err != nil || !have || rec.Reason != "limit" {
			t.Fatalf("%s: needs-human.json = %+v %v", name, rec, err)
		}
		if (rec.Output != "") != (output != "") {
			t.Fatalf("%s: output hash = %q", name, rec.Output)
		}
		before := r.c.now
		r.want(r.wait("--timeout", "60"), needs728)
		if got := r.c.now.Sub(before); got < time.Minute {
			t.Fatalf("%s: printed again after %v", name, got)
		}
		r.nothingTyped()
	}
}

func TestReviewWaitAgainOnALimitEndsWhenTheFileChanges(t *testing.T) {
	r := spentLimit(t)
	writeOut(t, r.dir, 1, badOutput)
	r.want(r.wait(), needs728)
	before := r.c.now
	r.c.onSleep = func() {
		if r.c.now.Sub(before) >= 30*time.Second {
			writeOut(t, r.dir, 1, threeFindings)
		}
	}
	r.want(r.wait(), completedResult)
	if got := r.c.now.Sub(before); got < 30*time.Second || got > time.Minute {
		t.Fatalf("returned after %v", got)
	}
}

// Only the reason limit looks past an output file.
func TestReviewWaitAgainOtherReasonsIgnoreAnOutputFile(t *testing.T) {
	for _, reason := range []string{"no-output", "permission"} {
		r := newReviewLimit(t, config.Claude, limitT0)
		writeOut(t, r.dir, 1, threeFindings)
		if err := rundir.WriteJSON(rundir.RoundDir(r.dir, 1), needsHumanFile, reviewNeedsHuman{Reason: reason, Status: "completed"}); err != nil {
			t.Fatal(err)
		}
		r.want(r.wait(), completedResult)
		if !r.c.now.Equal(limitT0) {
			t.Fatalf("%s: waited %v", reason, r.c.now.Sub(limitT0))
		}
	}
}

func TestReviewWaitOutcomeOrder(t *testing.T) {
	b, err := json.Marshal(waitOutcome{Status: "running", Round: 6, Reason: "limit", ResetsAt: "2026-12-24T19:28:00+02:00"})
	if err != nil || string(b) != `{"status":"running","round":6,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}` {
		t.Fatalf("%s %v", b, err)
	}
}
