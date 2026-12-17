package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoWith makes a repo root, points RepoRoot at it and writes .agk.toml.
func repoWith(t *testing.T, h *tenv, agkToml string) string {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	h.env.RepoRoot = func(context.Context, string) (string, error) { return root, nil }
	if agkToml != "" {
		if err := os.WriteFile(filepath.Join(root, ".agk.toml"), []byte(agkToml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type shownRole struct {
	Harness        string            `json:"harness"`
	Provider       *string           `json:"provider"`
	SandboxDomains *[]string         `json:"sandbox_domains"`
	Model          string            `json:"model"`
	Effort         string            `json:"effort"`
	ExtraArgs      []string          `json:"extra_args"`
	PermissionMode *string           `json:"permission_mode"`
	Worktree       *bool             `json:"worktree"`
	MaxContext     *int64            `json:"max_context"`
	Unsandboxed    *bool             `json:"unsandboxed"`
	GenerationTimeout *int64         `json:"generation_timeout"`
	Sources        map[string]string `json:"sources"`
}

func showConfig(t *testing.T, h *tenv, args ...string) map[string]shownRole {
	t.Helper()
	if code := h.env.Config(context.Background(), args); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	var got map[string]shownRole
	if err := json.Unmarshal(h.out.Bytes(), &got); err != nil {
		t.Fatalf("stdout %q: %v", h.out, err)
	}
	return got
}

func TestConfigDefaults(t *testing.T) {
	h := newHarness(t, false)
	got := showConfig(t, h)
	a, r := got["applier"], got["reviewer"]
	if a.Harness != "claude" || a.PermissionMode == nil || *a.PermissionMode != "auto" || a.Sources["harness"] != "default" {
		t.Fatalf("applier = %+v", a)
	}
	if r.Harness != "codex" || r.PermissionMode != nil || r.ExtraArgs == nil || len(r.ExtraArgs) != 0 {
		t.Fatalf("reviewer = %+v (extra_args must be [])", r)
	}
	if h.err.Len() != 0 {
		t.Fatalf("stderr = %q", h.err)
	}
	// "No configuration at all": no provider, empty sandbox_domains, source default
	if a.Provider == nil || *a.Provider != "" || r.Provider == nil || *r.Provider != "" ||
		a.Sources["provider"] != "default" || r.Sources["provider"] != "default" {
		t.Fatalf("provider: applier %+v reviewer %+v", a, r)
	}
	if a.SandboxDomains == nil || len(*a.SandboxDomains) != 0 || a.Sources["sandbox_domains"] != "default" || r.SandboxDomains != nil {
		t.Fatalf("sandbox_domains: applier %+v reviewer %+v", a, r)
	}
	if !strings.Contains(h.out.String(), `"sandbox_domains": []`) {
		t.Fatalf("sandbox_domains must print as []: %s", h.out)
	}
}

func TestConfigProviderSourceShown(t *testing.T) {
	h := newHarness(t, false)
	root := repoWith(t, h, "[reviewer]\nprovider = \"ollama\"\nmodel = \"qwen3.8:27b-mlx\"\n")
	r := showConfig(t, h)["reviewer"]
	src := filepath.Join(root, ".agk.toml")
	if r.Provider == nil || *r.Provider != "ollama" || r.Model != "qwen3.8:27b-mlx" || r.Sources["provider"] != src || r.Sources["model"] != src {
		t.Fatalf("reviewer = %+v", r)
	}
}

func TestConfigProviderFlag(t *testing.T) {
	h := newHarness(t, false)
	a := showConfig(t, h, "--applier", "claude@ollama:inkling-2-mini:26b-a5b-nvfp4")["applier"]
	if a.Provider == nil || *a.Provider != "ollama" || a.Model != "inkling-2-mini:26b-a5b-nvfp4" ||
		a.PermissionMode == nil || *a.PermissionMode != "acceptEdits" ||
		a.Sources["provider"] != "flag" || a.Sources["model"] != "flag" || a.Sources["permission_mode"] != "default" {
		t.Fatalf("applier = %+v", a)
	}
}

func TestConfigProviderErrors(t *testing.T) {
	cases := map[string]struct{ toml, want string }{
		"unknown provider":  {"[reviewer]\nprovider = \"lmstudio\"\n", "reviewer.provider"},
		"no model":          {"[applier]\nprovider = \"ollama\"\n", "applier.model"},
		"auto on ollama":    {"[applier]\nprovider = \"ollama\"\nmodel = \"m\"\npermission_mode = \"auto\"\n", "applier.permission_mode"},
		"domains on codex":  {"[applier]\nharness = \"codex\"\nprovider = \"ollama\"\nmodel = \"m\"\nsandbox_domains = [\"x.example\"]\n", "applier.sandbox_domains"},
		"settings override": {"[applier]\nprovider = \"ollama\"\nmodel = \"m\"\nextra_args = [\"--settings\", \"/x/custom.json\"]\n", "--settings"},
		"auto extra arg":    {"[applier]\nprovider = \"ollama\"\nmodel = \"m\"\nextra_args = [\"--permission-mode\", \"auto\"]\n", "--permission-mode"},
		"codex provider":    {"[reviewer]\nprovider = \"ollama\"\nmodel = \"m\"\nextra_args = [\"-c\", \"model_provider=openai\"]\n", "model_provider"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, false)
			repoWith(t, h, tc.toml)
			if code := h.env.Config(context.Background(), nil); code != 1 {
				t.Fatalf("exit %d", code)
			}
			if !strings.Contains(h.err.String(), tc.want) || h.out.Len() != 0 {
				t.Fatalf("stderr %q stdout %q", h.err, h.out)
			}
		})
	}
	// the argument guard names the key
	h := newHarness(t, false)
	repoWith(t, h, "[applier]\nprovider = \"ollama\"\nmodel = \"m\"\nextra_args = [\"--settings\", \"/x/custom.json\"]\n")
	h.env.Config(context.Background(), nil)
	if !strings.Contains(h.err.String(), "applier.extra_args") {
		t.Fatalf("stderr = %q", h.err)
	}
}

func TestConfigNativeWorkerArgumentsUnchanged(t *testing.T) {
	h := newHarness(t, false)
	repoWith(t, h, "[applier]\nextra_args = [\"--settings\", \"/x/custom.json\"]\n")
	showConfig(t, h)
}

func TestConfigMalformedProviderFlags(t *testing.T) {
	for _, f := range []string{"gemini", "claude:", "claude@:m", "claude@lmstudio:m"} {
		h := newHarness(t, false)
		if code := h.env.Config(context.Background(), []string{"--applier", f}); code != 1 || !strings.Contains(h.err.String(), "--applier") || !strings.Contains(h.err.String(), "ollama") {
			t.Errorf("%q: exit %d, %q", f, code, h.err)
		}
	}
}

func TestConfigSameModelBehindTwoHarnessesWarns(t *testing.T) {
	h := newHarness(t, false)
	showConfig(t, h, "--applier", "claude@ollama:inkling-2-mini", "--reviewer", "codex@ollama:inkling-2-mini")
	if !strings.Contains(h.err.String(), "not independent") {
		t.Fatalf("stderr = %q", h.err)
	}
	h = newHarness(t, false)
	showConfig(t, h, "--applier", "claude@ollama:inkling-2-mini")
	if strings.Contains(h.err.String(), "not independent") {
		t.Fatalf("different providers must not warn: %q", h.err)
	}
}

func TestConfigWorktree(t *testing.T) {
	h := newHarness(t, false)
	got := showConfig(t, h)
	a, r := got["applier"], got["reviewer"]
	if a.Worktree == nil || *a.Worktree || a.Sources["worktree"] != "default" {
		t.Fatalf("applier default = %+v", a)
	}
	if r.Worktree != nil {
		t.Fatalf("reviewer must not list worktree: %+v", r)
	}

	h = newHarness(t, false)
	root := repoWith(t, h, "[applier]\nworktree = true\n")
	a = showConfig(t, h)["applier"]
	if a.Worktree == nil || !*a.Worktree || a.Sources["worktree"] != filepath.Join(root, ".agk.toml") {
		t.Fatalf("applier from file = %+v", a)
	}

	// a harness flag keeps the worktree setting and its source
	h = newHarness(t, false)
	root = repoWith(t, h, "[applier]\nworktree = true\n")
	a = showConfig(t, h, "--applier", "codex")["applier"]
	if a.Harness != "codex" || a.Worktree == nil || !*a.Worktree || a.Sources["worktree"] != filepath.Join(root, ".agk.toml") {
		t.Fatalf("applier --applier codex = %+v", a)
	}
}

func TestConfigWorktreeOnReviewerIsInvalid(t *testing.T) {
	h := newHarness(t, false)
	root := repoWith(t, h, "[reviewer]\nworktree = true\n")
	if code := h.env.Config(context.Background(), nil); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), filepath.Join(root, ".agk.toml")) || !strings.Contains(h.err.String(), "reviewer.worktree") || h.out.Len() != 0 {
		t.Fatalf("stderr %q stdout %q", h.err, h.out)
	}
}

func TestConfigSourcesPerKey(t *testing.T) {
	h := newHarness(t, false)
	root := repoWith(t, h, "[applier]\neffort = \"high\"\n")
	got := showConfig(t, h)
	a := got["applier"]
	if a.Effort != "high" || a.Sources["effort"] != filepath.Join(root, ".agk.toml") || a.Sources["harness"] != "default" {
		t.Fatalf("applier = %+v", a)
	}
}

func TestConfigUserFileAndFlags(t *testing.T) {
	h := newHarness(t, false)
	xdg := t.TempDir()
	h.vars["XDG_CONFIG_HOME"] = xdg
	os.MkdirAll(filepath.Join(xdg, "agk"), 0o755)
	os.WriteFile(filepath.Join(xdg, "agk", "config.toml"), []byte("[applier]\nmodel = \"claude-sonnet-5-5\"\n"), 0o644)
	got := showConfig(t, h, "--reviewer", "claude:claude-opus-5-5")
	if a := got["applier"]; a.Model != "claude-sonnet-5-5" || a.Sources["model"] != filepath.Join(xdg, "agk", "config.toml") {
		t.Fatalf("applier = %+v", a)
	}
	if r := got["reviewer"]; r.Harness != "claude" || r.Model != "claude-opus-5-5" || r.Sources["model"] != "flag" {
		t.Fatalf("reviewer = %+v", r)
	}
}

func TestConfigSameWorkerWarns(t *testing.T) {
	h := newHarness(t, false)
	showConfig(t, h, "--reviewer", "claude")
	if !strings.Contains(h.err.String(), "not independent") {
		t.Fatalf("stderr = %q", h.err)
	}
}

func TestConfigInvalid(t *testing.T) {
	h := newHarness(t, false)
	root := repoWith(t, h, "[reviewer]\nmodle = \"x\"\n")
	if code := h.env.Config(context.Background(), nil); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), filepath.Join(root, ".agk.toml")) || !strings.Contains(h.err.String(), "reviewer.modle") || h.out.Len() != 0 {
		t.Fatalf("stderr %q stdout %q", h.err, h.out)
	}
	h = newHarness(t, false)
	if code := h.env.Config(context.Background(), []string{"--applier", "gemini"}); code != 1 || !strings.Contains(h.err.String(), "--applier") {
		t.Fatalf("bad flag: exit %d, %q", code, h.err)
	}
	h = newHarness(t, false)
	if code := h.env.Config(context.Background(), []string{"extra"}); code != 1 {
		t.Fatalf("positional arg: exit %d", code)
	}
}

func TestConfigOutsideRepo(t *testing.T) {
	h := newHarness(t, false)
	h.env.RepoRoot = func(context.Context, string) (string, error) { return "", errors.New("not a git repository") }
	showConfig(t, h)
}

func TestConfigViaMain(t *testing.T) {
	h := newHarness(t, false)
	if code := h.env.Main(context.Background(), []string{"config"}); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if !strings.Contains(usage, "agk config") {
		t.Fatal("usage lacks agk config")
	}
}

func TestConfigGenerationTimeout(t *testing.T) {
	h := newHarness(t, false)
	got := showConfig(t, h)
	a, r := got["applier"], got["reviewer"]
	if a.GenerationTimeout == nil || *a.GenerationTimeout != 900 || a.Sources["generation_timeout"] != "default" {
		t.Errorf("applier generation_timeout = %+v", a)
	}
	if r.GenerationTimeout != nil || r.Sources["generation_timeout"] != "" {
		t.Errorf("the reviewer has no generation_timeout: %+v", r)
	}
	h = newHarness(t, false)
	user := userConfig(t, h, "[applier]\ngeneration_timeout = 600\n")
	got = showConfig(t, h)
	a = got["applier"]
	if a.GenerationTimeout == nil || *a.GenerationTimeout != 600 || a.Sources["generation_timeout"] != user {
		t.Errorf("applier generation_timeout = %+v", a)
	}
}
