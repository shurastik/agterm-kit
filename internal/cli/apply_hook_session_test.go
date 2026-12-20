package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// sessionHook runs `agk apply hook session <args...>` and returns its stdout.
func sessionHook(t *testing.T, args ...string) string {
	t.Helper()
	h := newHarness(t, true)
	h.env.Stdin = strings.NewReader("")
	if code := h.env.Main(context.Background(), append([]string{"apply", "hook", "session"}, args...)); code != 0 {
		t.Fatalf("hook session %q: exit %d", args, code)
	}
	if h.err.Len() != 0 {
		t.Fatalf("hook session %q: stderr %q", args, h.err)
	}
	return h.out.String()
}

func sessionHookRun(t *testing.T) (string, applyState) {
	t.Helper()
	dir := hookRunDir(t, 1)
	w := config.Worker{Harness: "pi", Provider: config.Ollama, Model: "m"}
	st := applyState{Worker: w, Change: "c", Session: "OLD", Notes: "/tmp/notes.md", FreshSessions: true}
	if err := rundir.WriteJSON(dir, workerFile, st); err != nil {
		t.Fatal(err)
	}
	return dir, st
}

func readSessionState(t *testing.T, dir string) applyState {
	t.Helper()
	var st applyState
	if have, err := rundir.ReadJSON(dir, workerFile, &st); err != nil || !have {
		t.Fatalf("read worker.json: %v", err)
	}
	return st
}

func TestSessionHookRewritesOnlyTheSession(t *testing.T) {
	dir, st := sessionHookRun(t)
	if out := sessionHook(t, dir, "SESS-NEW-1_2-3"); out != "" {
		t.Errorf("stdout = %q", out)
	}
	got := readSessionState(t, dir)
	if got.Session != "SESS-NEW-1_2-3" {
		t.Errorf("session = %q", got.Session)
	}
	if got.Change != st.Change || got.Notes != st.Notes || got.FreshSessions != st.FreshSessions || got.Worker.Model != st.Worker.Model {
		t.Errorf("other fields changed: %+v", got)
	}
}

func TestSessionHookRefusesInvalidIds(t *testing.T) {
	for _, id := range []string{"", "has space", "slash/id", "dot.id", "semi;colon"} {
		dir, _ := sessionHookRun(t)
		if out := sessionHook(t, dir, id); out != "" {
			t.Errorf("stdout = %q for %q", out, id)
		}
		if got := readSessionState(t, dir); got.Session != "OLD" {
			t.Errorf("session = %q for %q", got.Session, id)
		}
	}
}

func TestSessionHookMissingRunDirChangesNothing(t *testing.T) {
	h := newHarness(t, true)
	h.env.Stdin = strings.NewReader("")
	if code := h.env.Main(context.Background(), []string{"apply", "hook", "session", filepath.Join(t.TempDir(), "nowhere"), "SESS-NEW"}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if h.err.Len() != 0 {
		t.Fatalf("stderr %q", h.err)
	}
}

func TestSessionHookMissingWorkerFileChangesNothing(t *testing.T) {
	dir := hookRunDir(t, 1)
	if out := sessionHook(t, dir, "SESS-NEW"); out != "" {
		t.Errorf("stdout = %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, workerFile)); !os.IsNotExist(err) {
		t.Error("worker.json must not be created")
	}
}

func TestSessionHookWrongArgCount(t *testing.T) {
	if out := sessionHook(t, "only-one-arg"); out != "" {
		t.Errorf("stdout = %q", out)
	}
	if out := sessionHook(t, "a", "b", "c"); out != "" {
		t.Errorf("stdout = %q", out)
	}
}
