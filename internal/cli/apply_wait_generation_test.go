package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/harness"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// writeGenerationMarker writes round k's generation loop marker.
func writeGenerationMarker(t *testing.T, dir string, k int, rule, tail string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(rundir.RoundDir(dir, k), apply.GenerationLoopFile), []byte(`{"rule":"`+rule+`","tail":"`+tail+`"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestApplyWaitGenerationLoop(t *testing.T) {
	t.Run("first loop", func(t *testing.T) {
		h := newHarness(t, true)
		dir := startedApply(t, h, 2)
		setTurnHooks(t, dir, false)
		writeReport(t, dir, 1, doneReport)
		writeGenerationMarker(t, dir, 2, "timeout", "the tail")
		h.ctl.WaitStatus = "completed"
		if code := runApply(h, "wait", dir); code != 0 {
			t.Fatalf("exit %d: %s", code, h.err)
		}
		want := `{"status":"blocked","round":2,"reason":"generation-loop","problem":"stopped in a generation loop (timeout); end of the response:the tail"}`
		if got := strings.TrimSpace(h.out.String()); got != want {
			t.Errorf("stdout = %q", got)
		}
	})
	t.Run("report wins", func(t *testing.T) {
		h := newHarness(t, true)
		dir := startedApply(t, h, 1)
		setTurnHooks(t, dir, false)
		writeGenerationMarker(t, dir, 1, "timeout", "the tail")
		writeReport(t, dir, 1, doneReport)
		h.ctl.WaitStatus = "completed"
		if code := runApply(h, "wait", dir); code != 0 {
			t.Fatalf("exit %d: %s", code, h.err)
		}
		if got := strings.TrimSpace(h.out.String()); !strings.Contains(got, `"status":"done"`) {
			t.Errorf("stdout = %q", got)
		}
	})
	t.Run("compaction loop wins", func(t *testing.T) {
		h := newHarness(t, true)
		dir := startedApply(t, h, 1)
		setTurnHooks(t, dir, false)
		writeLoopMarker(t, dir, 1)
		writeGenerationMarker(t, dir, 1, "timeout", "the tail")
		h.ctl.WaitStatus = "completed"
		if code := runApply(h, "wait", dir); code != 0 {
			t.Fatalf("exit %d: %s", code, h.err)
		}
		if got := strings.TrimSpace(h.out.String()); !strings.Contains(got, `"reason":"compaction-loop"`) {
			t.Errorf("stdout = %q", got)
		}
	})
	t.Run("second loop in a row", func(t *testing.T) {
		h := newHarness(t, true)
		dir := startedPiApply(t, h, 2)
		setTurnHooks(t, dir, false)
		writeGenerationMarker(t, dir, 1, "timeout", "tail one")
		writeGenerationMarker(t, dir, 2, "repeat", "the tail")
		h.ctl.WaitStatus = "completed"
		if code := runApply(h, "wait", dir); code != 0 {
			t.Fatalf("exit %d: %s", code, h.err)
		}
		want := `{"status":"blocked","round":2,"reason":"generation-loop","problem":"stopped in a generation loop (repeat); end of the response:the tail","fresh":true}`
		if got := strings.TrimSpace(h.out.String()); got != want {
			t.Errorf("stdout = %q", got)
		}
	})
	t.Run("fresh round in the streak", func(t *testing.T) {
		h := newHarness(t, true)
		dir := startedPiApply(t, h, 2)
		setTurnHooks(t, dir, false)
		writeGenerationMarker(t, dir, 1, "timeout", "tail one")
		writeGenerationMarker(t, dir, 2, "repeat", "the tail")
		if err := os.WriteFile(filepath.Join(rundir.RoundDir(dir, 2), "fresh"), []byte(""), 0o644); err != nil {
			t.Fatal(err)
		}
		h.ctl.WaitStatus = "completed"
		if code := runApply(h, "wait", dir); code != 0 {
			t.Fatalf("exit %d: %s", code, h.err)
		}
		if got := strings.TrimSpace(h.out.String()); got != `{"status":"needs-human","round":2,"reason":"generation-loop"}` {
			t.Errorf("stdout = %q", got)
		}
	})
	t.Run("fresh round with a compaction loop", func(t *testing.T) {
		h := newHarness(t, true)
		dir := startedPiApply(t, h, 1)
		setTurnHooks(t, dir, false)
		writeLoopMarker(t, dir, 1)
		if err := os.WriteFile(filepath.Join(rundir.RoundDir(dir, 1), "fresh"), []byte(""), 0o644); err != nil {
			t.Fatal(err)
		}
		h.ctl.WaitStatus = "completed"
		if code := runApply(h, "wait", dir); code != 0 {
			t.Fatalf("exit %d: %s", code, h.err)
		}
		if got := strings.TrimSpace(h.out.String()); got != `{"status":"needs-human","round":1,"reason":"compaction-loop"}` {
			t.Errorf("stdout = %q", got)
		}
	})
}

func inlineGenerationRound(t *testing.T, h *tenv, i int) {
	t.Helper()
	pi := h.drivers["pi"]
	for len(pi.errs) <= i {
		pi.errs = append(pi.errs, nil)
	}
	pi.errs[i] = errAborted
	pi.onHeadless = func(tr harness.Turn) {
		if len(pi.headless)-1 != i {
			return
		}
		if err := os.WriteFile(filepath.Join(tr.Dir, apply.GenerationLoopFile), []byte(`{"rule":"timeout","tail":"the tail"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestApplyInlinePiGenerationLoopStart(t *testing.T) {
	h, root := piHarness(t, false, "")
	inlineGenerationRound(t, h, 0)
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("start exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	h.out.Reset()
	if code := runApply(h, "wait", dir); code != 0 {
		t.Fatalf("wait exit %d: %s", code, h.err)
	}
	want := `{"status":"blocked","round":1,"reason":"generation-loop","problem":"stopped in a generation loop (timeout); end of the response:the tail"}`
	if got := strings.TrimSpace(h.out.String()); got != want {
		t.Errorf("wait = %q", got)
	}
}
