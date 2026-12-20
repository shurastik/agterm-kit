package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/agterm/agtermtest"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

func freshNote(t *testing.T, body string) string {
	t.Helper()
	note := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(note, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return note
}

func TestApplySendFreshCompanion(t *testing.T) {
	h := newHarness(t, true)
	dir := startedPiApply(t, h, 3)
	note := freshNote(t, "fix it")
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}, {Status: "active"}}
	h.out.Reset()
	if code := runApply(h, "send", "--fresh", dir, note); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	prompt := filepath.Join(dir, "rounds", "4", "prompt.md")
	p, err := os.ReadFile(prompt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(p), "add-auth") || !strings.Contains(string(p), "fix it") ||
		!strings.Contains(string(p), filepath.Join(dir, "rounds", "4", apply.ReportFile)) {
		t.Fatalf("prompt = %q", p)
	}
	if !exists(filepath.Join(dir, "rounds", "4", "fresh")) {
		t.Error("no fresh marker")
	}
	if k, _ := rundir.Round(dir); k != 4 {
		t.Fatalf("round = %d", k)
	}
	assertCalls(t, h.ctl,
		agtermtest.Call{Method: "Wait", Args: []string{"C-1", "completed,blocked,idle", "10m0s"}},
		agtermtest.Call{Method: "Type", Args: []string{"C-1", "/agk-fresh " + prompt + "\r"}},
		agtermtest.Call{Method: "Wait", Args: []string{"C-1", "active", "10s"}},
		agtermtest.Call{Method: "Rename", Args: []string{"C-1", "add-auth · pi-apply r4"}},
	)
	if h.out.String() != `{"round":4,"started":true}`+"\n" {
		t.Fatalf("stdout = %q", h.out)
	}
}

func TestApplySendFreshOutsideAgterm(t *testing.T) {
	h, root := piHarness(t, false, "")
	// Distinct session ids per call, so the fresh round's id is identifiable.
	fresh := 0
	h.env.NewSessionID = func() string {
		fresh++
		return fmt.Sprintf("SESS-%d", fresh)
	}
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("start exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	session := readApplyState(t, dir).Session
	note := freshNote(t, "fix it")
	h.out.Reset()
	if code := runApply(h, "send", "--fresh", dir, note); code != 0 {
		t.Fatalf("send exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"round":2}`+"\n" {
		t.Errorf("stdout = %q", h.out)
	}
	pi := h.drivers["pi"]
	if len(pi.headless) != 2 {
		t.Fatalf("headless turns = %d", len(pi.headless))
	}
	turn := pi.headless[1]
	if turn.Session == session {
		t.Errorf("the fresh round must not resume %s", session)
	}
	if turn.Resume {
		t.Error("the fresh round must not resume")
	}
	if s := readApplyState(t, dir).Session; s != turn.Session || s == session {
		t.Errorf("worker.json session = %q, want the fresh id %q", s, turn.Session)
	}
	if !exists(filepath.Join(dir, "rounds", "2", "fresh")) {
		t.Error("no fresh marker")
	}
}

func TestApplySendFreshRefusesNonPi(t *testing.T) {
	h := newHarness(t, true)
	dir := startedApply(t, h, 1)
	note := freshNote(t, "fix it")
	if code := runApply(h, "send", "--fresh", dir, note); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "--fresh needs a pi applier") {
		t.Errorf("stderr = %q", h.err)
	}
	if k, _ := rundir.Round(dir); k != 1 || exists(filepath.Join(dir, "rounds", "2")) {
		t.Fatalf("no round may be recorded: %d", k)
	}
	for _, call := range h.ctl.Calls {
		if call.Method == "Type" {
			t.Fatal("nothing may be typed")
		}
	}
}

func TestApplySendFreshRefusesRunWithoutFreshSessions(t *testing.T) {
	h := newHarness(t, true)
	dir := startedPiApply(t, h, 1)
	// Drop fresh_sessions: a run started by an earlier agk.
	b, err := os.ReadFile(filepath.Join(dir, workerFile))
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]any
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	delete(st, "fresh_sessions")
	nb, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, workerFile), nb, 0o644); err != nil {
		t.Fatal(err)
	}
	note := freshNote(t, "fix it")
	if code := runApply(h, "send", "--fresh", dir, note); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "does not support fresh sessions") {
		t.Errorf("stderr = %q", h.err)
	}
	if k, _ := rundir.Round(dir); k != 1 || exists(filepath.Join(dir, "rounds", "2")) {
		t.Fatalf("no round may be recorded: %d", k)
	}
	for _, call := range h.ctl.Calls {
		if call.Method == "Type" {
			t.Fatal("nothing may be typed")
		}
	}
}

func TestApplySendFreshBusyRefuses(t *testing.T) {
	h := newHarness(t, true)
	dir := startedPiApply(t, h, 3)
	note := freshNote(t, "fix it")
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Err: agterm.ErrTimeout}}
	h.out.Reset()
	if code := runApply(h, "send", "--fresh", dir, note, "--timeout", "30"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "busy") {
		t.Errorf("stderr = %q", h.err)
	}
	if k, _ := rundir.Round(dir); k != 3 || exists(filepath.Join(dir, "rounds", "4")) {
		t.Fatalf("no round may be recorded: %d", k)
	}
	for _, call := range h.ctl.Calls {
		if call.Method == "Type" {
			t.Fatal("nothing may be typed")
		}
	}
}
