package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/review"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// piGitRun is piHookRun in a real repository with one commit, so the hook can
// fingerprint the working tree that holds the run.
func piGitRun(t *testing.T) (dir, root string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir = piHookRun(t, 1, 80000)
	root, err := rundir.Root(dir, rundir.Applies)
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, root, "init", "-q", "-b", "main")
	gitT(t, root, "config", "user.name", "t")
	gitT(t, root, "config", "user.email", "t@t")
	gitT(t, root, "config", "commit.gpgsign", "false")
	writeT(t, root, "a.go", "package a\n")
	writeT(t, root, ".gitignore", ".agk/\n")
	commitT(t, root, "init")
	return dir, root
}

// compactedWith runs one compaction hook with fp as the tree fingerprint.
func compactedWith(t *testing.T, fp func(context.Context, string) (string, error), dir string, turns int, chars int64) string {
	t.Helper()
	h := newHarness(t, true)
	h.env.Stdin = strings.NewReader("")
	h.env.TreeFingerprint = fp
	args := []string{"apply", "hook", "compaction", dir, strconv.Itoa(turns), strconv.FormatInt(chars, 10), kickoffOf(dir, 1)}
	if code := h.env.Main(context.Background(), args); code != 0 {
		t.Fatalf("hook compaction: exit %d", code)
	}
	if h.err.Len() != 0 {
		t.Fatalf("hook compaction: stderr %q", h.err)
	}
	return h.out.String()
}

func lastRecordTree(t *testing.T, dir string) string {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(readRecords(t, dir, 1)), "\n")
	var rec apply.Compaction
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &rec); err != nil {
		t.Fatal(err)
	}
	return rec.Tree
}

func TestCompactionHookRecordsTree(t *testing.T) {
	dir, root := piGitRun(t)
	compactedWith(t, review.TreeFingerprint, dir, 9, 8846)
	want, err := review.TreeFingerprint(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if got := lastRecordTree(t, dir); got == "" || got != want {
		t.Errorf("tree = %q, want %q", got, want)
	}
}

func TestCompactionHookNoProgressStopsTheRound(t *testing.T) {
	dir, _ := piGitRun(t)
	for i, turns := range []int{9, 10} {
		if out := compactedWith(t, review.TreeFingerprint, dir, turns, int64(8846+i*2000)); out != "" {
			t.Fatalf("record %d printed %q", i+1, out)
		}
	}
	if out := compactedWith(t, review.TreeFingerprint, dir, 8, 13810); out != "stop\n" {
		t.Fatalf("stdout = %q, want stop", out)
	}
	b, err := os.ReadFile(filepath.Join(rundir.RoundDir(dir, 1), apply.CompactionLoopFile))
	if err != nil || strings.TrimSpace(string(b)) != `{"rule":"no-progress"}` {
		t.Errorf("marker = %q, %v", b, err)
	}
	if err := os.WriteFile(filepath.Join(dir, CompanionFile), []byte("C-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, true)
	h.ctl.WaitStatus = "completed"
	if code := runApply(h, "wait", dir); code != 0 {
		t.Fatalf("wait exit %d, stderr %q", code, h.err)
	}
	if got := strings.TrimSpace(h.out.String()); got != `{"status":"blocked","round":1,"reason":"compaction-loop","problem":"stopped in a compaction loop (no-progress)","fresh":true}` {
		t.Errorf("wait = %s", got)
	}
}

func TestCompactionHookEditBetweenCompactionsIsProgress(t *testing.T) {
	dir, root := piGitRun(t)
	compactedWith(t, review.TreeFingerprint, dir, 9, 8846)
	compactedWith(t, review.TreeFingerprint, dir, 10, 10846)
	writeT(t, root, "a.go", "package a // edited\n")
	if out := compactedWith(t, review.TreeFingerprint, dir, 8, 13810); out != "" {
		t.Errorf("stdout = %q", out)
	}
	if loopMarked(dir, 1) {
		t.Error("marker written after an edit")
	}
}

func TestCompactionHookNotesAreNotProgress(t *testing.T) {
	dir, _ := piGitRun(t)
	compactedWith(t, review.TreeFingerprint, dir, 9, 8846)
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("decisions\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	compactedWith(t, review.TreeFingerprint, dir, 10, 10846)
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("more decisions\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := compactedWith(t, review.TreeFingerprint, dir, 8, 13810); out != "stop\n" {
		t.Errorf("stdout = %q, want stop", out)
	}
}

func TestCompactionHookWithoutFingerprint(t *testing.T) {
	// not a git repository: the real fingerprint fails
	dir := piHookRun(t, 1, 80000)
	for range 3 {
		if out := compactedWith(t, review.TreeFingerprint, dir, 9, 8846); out != "" {
			t.Fatalf("stdout = %q", out)
		}
	}
	if strings.Contains(readRecords(t, dir, 1), "tree") || loopMarked(dir, 1) {
		t.Errorf("records = %q, marker %v", readRecords(t, dir, 1), loopMarked(dir, 1))
	}

	// an injected failure
	dir2, _ := piGitRun(t)
	failing := func(context.Context, string) (string, error) { return "", errors.New("boom") }
	for range 3 {
		if out := compactedWith(t, failing, dir2, 9, 8846); out != "" {
			t.Fatalf("stdout = %q", out)
		}
	}
	if strings.Contains(readRecords(t, dir2, 1), "tree") || loopMarked(dir2, 1) {
		t.Errorf("records = %q, marker %v", readRecords(t, dir2, 1), loopMarked(dir2, 1))
	}
}
