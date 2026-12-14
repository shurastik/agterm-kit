package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/internal/harness"
)

const windowPair = "CLAUDE_CODE_AUTO_COMPACT_WINDOW=120000"

func TestApplyStartClaudeCompanionCarriesTheContextBudget(t *testing.T) {
	for name, args := range map[string]struct{ toml string }{
		"native": {"[applier]\nmax_context = 120000\n"},
		"ollama": {"[applier]\nprovider = \"ollama\"\nmodel = \"m\"\nmax_context = 120000\n"},
	} {
		h := newHarness(t, true)
		root := repoWith(t, h, args.toml)
		h.ctl.WaitStatus = "active"
		if code := runApply(h, "start", "add-auth"); code != 0 {
			t.Fatalf("%s: exit %d: %s", name, code, h.err)
		}
		if cmd := h.ctl.Calls[0].Args[2]; !strings.HasPrefix(cmd, "env ") || !strings.Contains(cmd, "'"+windowPair+"' 'claude'") {
			t.Errorf("%s: cmd = %q", name, cmd)
		}
		if w := readApplyState(t, applyDir(root)).Worker; w.MaxContext != 120000 {
			t.Errorf("%s: worker.json max_context = %d", name, w.MaxContext)
		}
	}
}

func TestReviewStartClaudeCompanionCarriesTheContextBudget(t *testing.T) {
	h := newHarness(t, true)
	root := repoWith(t, h, "[reviewer]\nharness = \"claude\"\nmax_context = 120000\n")
	scriptScope(h, root)
	if code := h.env.ReviewStart(context.Background(), nil); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if cmd := h.ctl.Calls[0].Args[2]; !strings.Contains(cmd, "'"+windowPair+"' 'claude'") {
		t.Errorf("cmd = %q", cmd)
	}
}

// execDrivers replaces the fake drivers with the real ones over a fake exec,
// and returns the environment and argv of every process they ran.
func execDrivers(h *tenv, stdout string) (envs, argvs *[][]string) {
	envs, argvs = &[][]string{}, &[][]string{}
	run := func(_ context.Context, name string, args []string, _ string, env []string, _ io.Reader, out io.Writer) error {
		*envs = append(*envs, env)
		*argvs = append(*argvs, append([]string{name}, args...))
		io.WriteString(out, stdout)
		return nil
	}
	h.env.Driver = func(name string) (harness.Driver, error) {
		return harness.New(name, harness.Runtime{Exec: run, Environ: func() []string { return nil }, Now: time.Now})
	}
	return envs, argvs
}

const claudeDone = `{"type":"result","result":"ok","structured_output":{"verdict":"approve","summary":"ok","findings":[],"next_steps":[]}}` + "\n"

func TestInlineTurnsCarryTheContextBudget(t *testing.T) {
	h := newHarness(t, false)
	root := repoWith(t, h, "[applier]\nmax_context = 120000\n\n[reviewer]\nharness = \"claude\"\nmax_context = 120000\n")
	scriptScope(h, root)
	envs, _ := execDrivers(h, claudeDone)
	runApply(h, "start", "add-auth")
	note := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(note, []byte("fix it"), 0o644); err != nil {
		t.Fatal(err)
	}
	runApply(h, "send", applyDir(root), note)
	h.env.ReviewStart(context.Background(), nil)
	if len(*envs) != 3 {
		t.Fatalf("turns = %d: %s", len(*envs), h.err)
	}
	for i, env := range *envs {
		if !slices.Contains(env, windowPair) {
			t.Errorf("turn %d env = %q", i, env)
		}
	}
}

func TestInlineCodexReviewCarriesTheContextBudget(t *testing.T) {
	h := newHarness(t, false)
	root := repoWith(t, h, "[reviewer]\nharness = \"codex\"\nmax_context = 100000\nextra_args = [\"--extra\"]\n")
	scriptScope(h, root)
	_, argvs := execDrivers(h, "")
	h.env.ReviewStart(context.Background(), nil)
	if len(*argvs) != 1 {
		t.Fatalf("turns = %v: %s", *argvs, h.err)
	}
	argv := (*argvs)[0]
	at := slices.Index(argv, "model_auto_compact_token_limit=100000")
	if argv[0] != "codex" || argv[1] != "exec" || at < 0 || argv[at-1] != "-c" || at < slices.Index(argv, "--extra") {
		t.Errorf("argv = %q", argv)
	}
}
