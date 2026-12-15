package review

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func treeFP(t *testing.T, dir string) string {
	t.Helper()
	s, err := TreeFingerprint(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 64 {
		t.Fatalf("fingerprint = %q, want 64 hex digits", s)
	}
	return s
}

func TestTreeFingerprintStableOnUnchangedTree(t *testing.T) {
	dir := gitRepo(t)
	wantSame(t, "two calls", treeFP(t, dir), treeFP(t, dir))
}

func TestTreeFingerprintFollowsWorkingTree(t *testing.T) {
	dir := gitRepo(t)
	base := treeFP(t, dir)

	write(t, dir, "a.go", "package a // edited\n")
	edited := treeFP(t, dir)
	wantDifferent(t, "edit of a tracked file", base, edited)

	write(t, dir, "new.go", "package a\n")
	added := treeFP(t, dir)
	wantDifferent(t, "untracked file", edited, added)

	if err := os.Remove(filepath.Join(dir, "a.go")); err != nil {
		t.Fatal(err)
	}
	wantDifferent(t, "deleted tracked file", added, treeFP(t, dir))
}

func TestTreeFingerprintChangesOnCommitWithCleanTree(t *testing.T) {
	dir := gitRepo(t)
	write(t, dir, "b.go", "package a\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "b")
	before := treeFP(t, dir)
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "empty")
	wantDifferent(t, "commit moving HEAD", before, treeFP(t, dir))
}

func TestTreeFingerprintIgnoresAgkAndIgnoredFiles(t *testing.T) {
	dir := gitRepo(t)
	write(t, dir, ".gitignore", "*.log\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "ignore")
	before := treeFP(t, dir)
	write(t, dir, ".agk/applies/x/notes.md", "notes\n")
	wantSame(t, "file under .agk", before, treeFP(t, dir))
	write(t, dir, "debug.log", "noise\n")
	wantSame(t, "ignored file", before, treeFP(t, dir))
}

func TestTreeFingerprintNoCommit(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "a.go", "package a\n")
	if s, err := TreeFingerprint(context.Background(), dir); err == nil {
		t.Errorf("fingerprint %q in a repository without a commit, want an error", s)
	}
}
