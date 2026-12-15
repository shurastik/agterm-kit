package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/agterm/agtermtest"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

const contextFilesStep = "Read every file under `contextFiles`"

func promptOf(t *testing.T, dir string, k int) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(rundir.RoundDir(dir, k), "prompt.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func sendFixNote(t *testing.T, h *tenv, dir string) {
	t.Helper()
	note := filepath.Join(t.TempDir(), "findings.md")
	if err := os.WriteFile(note, []byte("fix it"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}, {Status: "active"}}
	if code := runApply(h, "send", dir, note); code != 0 {
		t.Fatalf("send exit %d: %s", code, h.err)
	}
}

func TestApplyStartPiRecordsTheNotesFile(t *testing.T) {
	h, root := piHarness(t, true, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	notes := filepath.Join(dir, "notes.md")
	if got := readApplyState(t, dir).Notes; got != notes || !filepath.IsAbs(got) {
		t.Errorf("notes = %q, want %q", got, notes)
	}
	if b, err := os.ReadFile(filepath.Join(dir, rulesFile)); err != nil || !strings.Contains(string(b), notes) {
		t.Errorf("rules do not name the notes file: %v", err)
	}
	p := promptOf(t, dir, 1)
	if strings.Contains(p, contextFilesStep) || !strings.Contains(p, notes) {
		t.Errorf("round 1 prompt = %q", p)
	}
	if exists(notes) {
		t.Error("agk created the notes file")
	}

	writeReport(t, dir, 1, doneReport)
	h.ctl.WaitStatus = ""
	sendFixNote(t, h, dir)
	if p := promptOf(t, dir, 2); !strings.Contains(p, "read your notes file `"+notes+"` first") {
		t.Errorf("round 2 prompt = %q", p)
	}
}

func TestApplySendPiRunWithoutNotesKeepsTheOldFixPrompt(t *testing.T) {
	h, root := piHarness(t, true, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	st := readApplyState(t, dir)
	st.Notes = "" // a run started by an older agk
	if err := rundir.WriteJSON(dir, workerFile, st); err != nil {
		t.Fatal(err)
	}
	writeReport(t, dir, 1, doneReport)
	h.ctl.WaitStatus = ""
	sendFixNote(t, h, dir)
	if p := promptOf(t, dir, 2); strings.Contains(p, "notes.md") || strings.Contains(p, "notes file") {
		t.Errorf("round 2 prompt = %q", p)
	}
}

func TestApplyStartOtherHarnessesRecordNoNotes(t *testing.T) {
	h := newHarness(t, true)
	root := repoWith(t, h, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	if b, _ := os.ReadFile(filepath.Join(dir, "worker.json")); strings.Contains(string(b), "notes") {
		t.Errorf("worker.json = %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, rulesFile)); string(b) != apply.Rules() {
		t.Error("claude rules changed")
	}
	if p := promptOf(t, dir, 1); !strings.Contains(p, contextFilesStep) || strings.Contains(p, "notes") {
		t.Errorf("claude round 1 prompt = %q", p)
	}
}
