package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/apply"
)

// A native claude applier's agent status can stay `active` after its turn
// ended (the user's status hooks do not run on StopFailure, and can lag on a
// normal stop): turn.json decides that the turn is over.

func sendNote(t *testing.T, h *tenv, dir string, args ...string) (code int) {
	t.Helper()
	msg := filepath.Join(t.TempDir(), "note.md")
	os.WriteFile(msg, []byte("a note"), 0o644)
	h.out.Reset()
	h.err.Reset()
	return runApply(h, append([]string{"send", dir, msg}, args...)...)
}

// lagging is a harness whose status stays active whatever is asked for.
func laggingSend(t *testing.T, tn apply.Turn) (*tenv, string) {
	t.Helper()
	h := newHarness(t, true)
	dir := startedApply(t, h, 1)
	pollSlice = 5 * time.Second
	h.ctl.WaitStatus = "active"
	writeTurn(t, dir, tn)
	return h, dir
}

func TestSendAfterFailedTurnWithAStatusStuckOnActive(t *testing.T) {
	for name, tn := range map[string]apply.Turn{
		"failed":     {Round: 1, State: apply.TurnStopped, FailedAt: t0},
		"not failed": {Round: 1, State: apply.TurnStopped},
	} {
		t.Run(name, func(t *testing.T) {
			h, dir := laggingSend(t, tn)
			h.ctl.OnType = func(_, text string) {
				if strings.Contains(text, "rounds/2/prompt.md") {
					writeTurn(t, dir, apply.Turn{Round: 2, State: apply.TurnRunning}) // the kickoff hook
				}
			}
			if code := sendNote(t, h, dir, "--timeout", "30"); code != 0 {
				t.Fatalf("exit %d: %s", code, h.err)
			}
			if got := h.out.String(); got != `{"round":2,"started":true}`+"\n" {
				t.Fatalf("stdout = %q", got)
			}
			if n := countCalls(h, "Type"); n != 1 {
				t.Fatalf("Type calls = %d", n)
			}
		})
	}
}

func countCalls(h *tenv, method string) int {
	n := 0
	for _, c := range h.ctl.Calls {
		if c.Method == method {
			n++
		}
	}
	return n
}

func TestSendWithAStuckStatusAndAnUnsentLineIsNotStarted(t *testing.T) {
	h, dir := laggingSend(t, apply.Turn{Round: 1, State: apply.TurnStopped})
	if code := sendNote(t, h, dir, "--timeout", "30"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if got := h.out.String(); got != `{"round":2,"started":false}`+"\n" {
		t.Fatalf("stdout = %q", got)
	}
	if !strings.Contains(h.err.String(), "did not report round 2 as started") {
		t.Fatalf("stderr = %q", h.err)
	}
}

func TestSendWhileTheTurnRunsIsBusy(t *testing.T) {
	h, dir := laggingSend(t, apply.Turn{Round: 1, State: apply.TurnRunning})
	h.ctl.WaitStatus, h.ctl.WaitErr = "", agterm.ErrTimeout
	if code := sendNote(t, h, dir, "--timeout", "30"); code != 1 {
		t.Fatalf("exit %d, want 1: %s", code, h.out)
	}
	if !strings.Contains(h.err.String(), "busy") || countCalls(h, "Type") != 0 {
		t.Fatalf("stderr = %q, typed %d", h.err, countCalls(h, "Type"))
	}
}

func TestSendWithAPromptOpenRefusesEvenAfterARecordedStop(t *testing.T) {
	h, dir := laggingSend(t, apply.Turn{Round: 1, State: apply.TurnStopped})
	h.ctl.WaitStatus = "blocked"
	if code := sendNote(t, h, dir, "--timeout", "30"); code != 1 {
		t.Fatalf("exit %d, want 1: %s", code, h.out)
	}
	if !strings.Contains(h.err.String(), "permission prompt") || countCalls(h, "Type") != 0 {
		t.Fatalf("stderr = %q", h.err)
	}
}

func TestSendWithAGoneCompanionAfterARecordedStop(t *testing.T) {
	h, dir := laggingSend(t, apply.Turn{Round: 1, State: apply.TurnStopped})
	h.ctl.WaitStatus, h.ctl.WaitErr = "", agterm.ErrGone
	if code := sendNote(t, h, dir); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(h.err.String(), "gone") || countCalls(h, "Type") != 0 {
		t.Fatalf("stderr = %q", h.err)
	}
}

// the retry: the status stays active the whole time

func TestRetryWithAStatusStuckOnActive(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.script = func(until []string, _ time.Duration) (string, error, bool) {
		switch strings.Join(until, ",") {
		case "blocked":
			return "", agterm.ErrTimeout, true
		}
		return "active", nil, true // every status query, the start wait included
	}
	r.h.ctl.OnType = func(_, text string) {
		r.typed = append(r.typed, text)
		r.typeAt = append(r.typeAt, r.now)
		writeTurn(t, r.dir, apply.Turn{Round: 3, State: apply.TurnRunning}) // the kickoff hook
	}
	n := 0
	oldScript := r.script
	r.script = func(until []string, d time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "blocked" {
			if len(r.typed) > 0 {
				if n++; n == 2 {
					writeReport(t, r.dir, 3, doneReport)
				}
			}
		}
		return oldScript(until, d)
	}
	got := r.wait()
	if !strings.Contains(got, `"status":"done"`) {
		t.Fatalf("stdout = %s", got)
	}
	r.wantTyped(1)
}

func TestRetryWithAStatusStuckOnActiveAndNoEvidenceIsApiError(t *testing.T) {
	r := newRetryRig(t)
	r.fail(t0)
	r.script = func(until []string, _ time.Duration) (string, error, bool) {
		if strings.Join(until, ",") == "blocked" {
			return "", agterm.ErrTimeout, true
		}
		return "active", nil, true
	}
	got := r.wait()
	if want := `{"status":"needs-human","round":3,"reason":"api-error"}`; got != want {
		t.Fatalf("stdout = %s, want %s", got, want)
	}
	r.wantTyped(1)
}

// The turn is still running when send starts; its StopFailure lands while send
// waits, and the status stays active.
func TestSendSeesAStopRecordedWhileItWaits(t *testing.T) {
	h, dir := laggingSend(t, apply.Turn{Round: 1, State: apply.TurnRunning})
	h.ctl.WaitStatus, h.ctl.WaitErr = "", agterm.ErrTimeout
	n := 0
	h.ctl.OnWait = func() {
		if n++; n == 3 {
			writeTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped, FailedAt: t0})
		}
	}
	if code := sendNote(t, h, dir, "--timeout", "30"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if countCalls(h, "Type") != 1 || !strings.Contains(h.out.String(), `"round":2`) {
		t.Fatalf("stdout %q, typed %d", h.out, countCalls(h, "Type"))
	}
	if n > 8 {
		t.Fatalf("%d waits: send did not stop at the recorded end", n)
	}
}
