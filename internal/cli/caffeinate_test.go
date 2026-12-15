package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCaffeinatePathResolution checks the constructor's resolution of the
// macOS caffeinate path: present and executable, or empty.
func TestCaffeinatePathResolution(t *testing.T) {
	if got := caffeinatePath(func(string) bool { return true }); got != "/usr/bin/caffeinate" {
		t.Errorf("present and executable: got %q", got)
	}
	if got := caffeinatePath(func(string) bool { return false }); got != "" {
		t.Errorf("missing or not executable: got %q", got)
	}
}

// companionCmd runs a start command in agterm mode with the given caffeinate
// path and returns the companion command, with the repo root replaced by
// "ROOT".
func companionCmd(t *testing.T, caffeinate string, setup func(h *tenv, root string), args ...string) string {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	h := newHarness(t, true)
	h.env.Caffeinate = caffeinate
	h.env.RepoRoot = func(context.Context, string) (string, error) { return root, nil }
	if setup != nil {
		setup(h, root)
	}
	h.ctl.WaitStatus = "active"
	if code := h.env.Main(context.Background(), args); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	for _, c := range h.ctl.Calls {
		if c.Method == "NewCompanion" {
			return strings.ReplaceAll(c.Args[2], root, "ROOT")
		}
	}
	t.Fatal("no companion started")
	return ""
}

// TestApplyStartCompanionUnderCaffeinate checks that, with the caffeinate
// path set, agk apply start starts the companion with '/usr/bin/caffeinate'
// '-i' followed by exactly the command it would start with the field empty.
func TestApplyStartCompanionUnderCaffeinate(t *testing.T) {
	const prefix = "'/usr/bin/caffeinate' '-i' "
	for _, tc := range []struct {
		name  string
		args  []string
		setup func(h *tenv, root string)
	}{
		{"claude", []string{"apply", "start", "add-auth"}, nil},
		{"codex", []string{"apply", "start", "--applier", "codex:gpt-5.5", "add-auth"}, nil},
		{"pi", []string{"apply", "start", "add-auth"}, func(h *tenv, root string) {
			h.drivers["pi"] = &fakeDriver{name: "pi"}
			if err := os.WriteFile(filepath.Join(root, ".agk.toml"), []byte(piToml), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{"provider-u-variables", []string{"apply", "start", "--applier", "claude@ollama:inkling-2-mini", "add-auth"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := companionCmd(t, "", tc.setup, tc.args...)
			set := companionCmd(t, "/usr/bin/caffeinate", tc.setup, tc.args...)
			if set != prefix+base {
				t.Fatalf("with caffeinate: %q\nwant: %q", set, prefix+base)
			}
		})
	}
}

// TestReviewStartCompanionUnderCaffeinate checks that, with the caffeinate
// path set, agk review start starts the companion with '/usr/bin/caffeinate'
// '-i' followed by exactly the command it would start with the field empty.
func TestReviewStartCompanionUnderCaffeinate(t *testing.T) {
	const prefix = "'/usr/bin/caffeinate' '-i' "
	for _, tc := range []struct {
		name  string
		args  []string
		setup func(h *tenv, root string)
	}{
		{"diff-codex", []string{"review", "start"}, func(h *tenv, root string) {
			scriptScope(h, root)
		}},
		{"diff-claude", []string{"review", "start", "--reviewer", "claude:claude-opus-5-5"}, func(h *tenv, root string) {
			scriptScope(h, root)
		}},
		{"change-codex", []string{"review", "start", "--change", "add-auth"}, func(h *tenv, root string) {
			scriptPlan(h, root)
		}},
		{"change-claude", []string{"review", "start", "--change", "add-auth", "--reviewer", "claude:claude-opus-5-5"}, func(h *tenv, root string) {
			scriptPlan(h, root)
		}},
		{"diff-provider-u-variables", []string{"review", "start", "--reviewer", "claude@ollama:inkling-2-mini"}, func(h *tenv, root string) {
			scriptScope(h, root)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := companionCmd(t, "", tc.setup, tc.args...)
			set := companionCmd(t, "/usr/bin/caffeinate", tc.setup, tc.args...)
			if set != prefix+base {
				t.Fatalf("with caffeinate: %q\nwant: %q", set, prefix+base)
			}
		})
	}
}
