package harness

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/shurastik/agterm-kit/internal/config"
)

const windowVar = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"

func TestWorkerEnvClaudeContextBudget(t *testing.T) {
	native := config.Worker{Harness: config.Claude, MaxContext: 120000}
	if got := WorkerEnv(native); !slices.Equal(got.Set, []string{windowVar + "=120000"}) || len(got.Unset) != 0 {
		t.Fatalf("native = %+v", got)
	}
	onOllama := claudeOllama("m")
	onOllama.MaxContext = 120000
	got := WorkerEnv(onOllama)
	if !slices.Contains(got.Set, windowVar+"=120000") || !slices.Contains(got.Set, "ANTHROPIC_BASE_URL=http://gpu:11434") {
		t.Fatalf("ollama = %+v", got)
	}
	// it overrides the caller's value
	env := got.Apply([]string{"PATH=/bin", windowVar + "=999999"})
	if slices.Contains(env, windowVar+"=999999") || !slices.Contains(env, windowVar+"=120000") || !slices.Contains(env, "PATH=/bin") {
		t.Fatalf("env = %q", env)
	}
}

func TestWorkerEnvWithoutBudgetOrOtherHarness(t *testing.T) {
	// no max_context: nothing is set, and the caller's variable stays
	env := WorkerEnv(config.Worker{Harness: config.Claude}).Apply([]string{windowVar + "=200000"})
	if !slices.Equal(env, []string{windowVar + "=200000"}) {
		t.Fatalf("env = %q", env)
	}
	for _, h := range []string{config.Codex, config.Pi} {
		if got := WorkerEnv(config.Worker{Harness: h, MaxContext: 60000}); len(got.Set) != 0 || len(got.Unset) != 0 {
			t.Errorf("%s = %+v", h, got)
		}
	}
}

func TestHeadlessAndInlineReviewTurnsCarryTheContextBudget(t *testing.T) {
	w := config.Worker{Harness: config.Claude, MaxContext: 120000}
	f := &fakeExec{stdout: `{"type":"result","result":"ok","structured_output":{}}` + "\n"}
	d := NewClaude(testRuntime(f))
	var term bytes.Buffer
	turn := Turn{Worker: w, Root: "/repo", Dir: t.TempDir(), Log: "x.log", Prompt: "P"}
	for name, run := range map[string]func() error{
		"headless": func() error {
			_, err := d.Headless(context.Background(), turn, ApplierFiles{}, &term)
			return err
		},
		"review": func() error {
			_, err := d.Review(context.Background(), turn, &term)
			return err
		},
	} {
		f.env = nil
		if err := run(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Contains(f.env, windowVar+"=120000") {
			t.Errorf("%s env = %q", name, f.env)
		}
	}
}

const compactLimit = "model_auto_compact_token_limit=60000"

// wantLimit checks that argv carries the codex compaction limit once, after
// the user's extra argument.
func wantLimit(t *testing.T, name string, argv []string) {
	t.Helper()
	at, extra := slices.Index(argv, compactLimit), slices.Index(argv, "--extra")
	if at < 1 || argv[at-1] != "-c" || extra < 0 || at < extra {
		t.Errorf("%s argv = %q", name, argv)
	}
}

func TestCodexContextBudgetArgv(t *testing.T) {
	c := NewCodex(Runtime{})
	for _, provider := range []string{"", config.Ollama} {
		w := config.Worker{Harness: config.Codex, Provider: provider, Model: "m", MaxContext: 60000, ExtraArgs: []string{"--extra"}}
		turn := Turn{Worker: w, Root: "/repo"}
		resume := turn
		resume.Resume, resume.Session = true, "T-1"
		for name, argv := range map[string][]string{
			"applier":  c.Interactive(w, "/repo", ApplierFiles{}, "", "kick"),
			"reviewer": c.InteractiveReviewer(w, "/repo", "/out", ReviewerFiles{}, "", "kick"),
			"exec":     codexArgs(turn, "read-only"),
			"resume":   codexArgs(resume, "read-only"),
		} {
			wantLimit(t, name+" "+provider, argv)
		}
		// exec-level options precede the resume subcommand
		if argv := codexArgs(resume, "read-only"); slices.Index(argv, compactLimit) > slices.Index(argv, "resume") {
			t.Errorf("resume argv = %q", argv)
		}
	}
	w := config.Worker{Harness: config.Codex, Model: "m"}
	for name, argv := range map[string][]string{
		"applier":  c.Interactive(w, "/repo", ApplierFiles{}, "", "kick"),
		"reviewer": c.InteractiveReviewer(w, "/repo", "/out", ReviewerFiles{}, "", "kick"),
		"exec":     codexArgs(Turn{Worker: w, Root: "/repo"}, "read-only"),
	} {
		for _, a := range argv {
			if bytes.Contains([]byte(a), []byte("model_auto_compact_token_limit")) {
				t.Errorf("%s argv = %q", name, argv)
			}
		}
	}
}
