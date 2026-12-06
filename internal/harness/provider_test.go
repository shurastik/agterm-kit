package harness

import (
	"context"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/config"
)

var wantBackendSelectors = []string{
	"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
	"CLAUDE_CODE_USE_ANTHROPIC_AWS", "CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD",
	"CLAUDE_CODE_USE_MANTLE", "CLAUDE_CODE_USE_GATEWAY", "CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST",
	// not a backend selector but it reroutes the transport past ANTHROPIC_BASE_URL
	"ANTHROPIC_UNIX_SOCKET",
}

func claudeOllama(model string) config.Worker {
	return config.Worker{Harness: config.Claude, Provider: config.Ollama, Model: model, Endpoint: "http://gpu:11434", PermissionMode: "acceptEdits"}
}

func TestProviderEnvClaudeOnOllama(t *testing.T) {
	got := ProviderEnv(claudeOllama("inkling-2-mini"))
	want := []string{
		"ANTHROPIC_BASE_URL=http://gpu:11434",
		"ANTHROPIC_AUTH_TOKEN=ollama",
		"ANTHROPIC_API_KEY=",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL=inkling-2-mini",
		"ANTHROPIC_DEFAULT_SONNET_MODEL=inkling-2-mini",
		"ANTHROPIC_DEFAULT_OPUS_MODEL=inkling-2-mini",
		"ANTHROPIC_SMALL_FAST_MODEL=inkling-2-mini",
		"CLAUDE_CODE_SUBAGENT_MODEL=inkling-2-mini",
	}
	if !reflect.DeepEqual(got.Set, want) {
		t.Fatalf("Set =\n%q\nwant\n%q", got.Set, want)
	}
	if !reflect.DeepEqual(got.Unset, wantBackendSelectors) {
		t.Fatalf("Unset = %q", got.Unset)
	}
}

func TestProviderEnvDefaultEndpoint(t *testing.T) {
	w := claudeOllama("m")
	w.Endpoint = ""
	if got := ProviderEnv(w).Set[0]; got != "ANTHROPIC_BASE_URL=http://localhost:11434" {
		t.Fatalf("base url = %q", got)
	}
}

func TestProviderEnvCodexOnOllama(t *testing.T) {
	got := ProviderEnv(config.Worker{Harness: config.Codex, Provider: config.Ollama, Model: "qwen3.8:27b-mlx", Endpoint: "http://gpu:11434"})
	if !reflect.DeepEqual(got.Set, []string{"CODEX_OSS_BASE_URL=http://gpu:11434/v1"}) || len(got.Unset) != 0 {
		t.Fatalf("env = %+v", got)
	}
}

func TestProviderEnvNativeWorkerIsEmpty(t *testing.T) {
	for _, h := range []string{config.Claude, config.Codex} {
		got := ProviderEnv(config.Worker{Harness: h, Model: "m", Endpoint: "http://stale:1"})
		if len(got.Set) != 0 || len(got.Unset) != 0 {
			t.Errorf("%s: env = %+v", h, got)
		}
	}
}

// both roles of a claude worker on ollama get the same environment
func TestProviderEnvIsRoleIndependent(t *testing.T) {
	w := claudeOllama("m")
	if !reflect.DeepEqual(ProviderEnv(w), ProviderEnv(w)) {
		t.Fatal("not deterministic")
	}
}

func TestClaudeOnOllamaKeepsModelFlag(t *testing.T) {
	d := NewClaude(Runtime{})
	w := claudeOllama("inkling-2-mini")
	for name, argv := range map[string][]string{
		"applier":  d.Interactive(w, "/repo", ApplierFiles{Settings: "/s", Rules: "/r"}, "S", "kick"),
		"reviewer": d.InteractiveReviewer(w, "/repo", "/out", ReviewerFiles{Settings: "/rs"}, "S", "kick"),
	} {
		i := slices.Index(argv, "--model")
		if i < 0 || argv[i+1] != "inkling-2-mini" {
			t.Errorf("%s: argv = %q", name, argv)
		}
	}
}

var codexOSS = []string{"--oss", "--local-provider", "ollama"}

func codexOllama() config.Worker {
	return config.Worker{Harness: config.Codex, Provider: config.Ollama, Model: "qwen3.8:27b-mlx", Endpoint: "http://gpu:11434", ExtraArgs: []string{"--search"}}
}

func TestCodexOnOllamaFlagsFollowExtraArgs(t *testing.T) {
	d := NewCodex(Runtime{})
	w := codexOllama()
	tuning := []string{"-m", "qwen3.8:27b-mlx", "--search"}
	want := append(slices.Clone(tuning), codexOSS...)

	applier := d.Interactive(w, "/repo", ApplierFiles{}, "", "kick")
	i := slices.Index(applier, "-m")
	if got := applier[i : i+len(want)]; !reflect.DeepEqual(got, want) {
		t.Fatalf("applier = %q", applier)
	}
	reviewer := d.InteractiveReviewer(w, "/repo", "/run/out", ReviewerFiles{}, "", "kick")
	i = slices.Index(reviewer, "-m")
	if got := reviewer[i : i+len(want)]; !reflect.DeepEqual(got, want) {
		t.Fatalf("reviewer = %q", reviewer)
	}
	// the reviewer's sandbox flags are unchanged and still after the tuning
	if tail := reviewer[i+len(want):]; !reflect.DeepEqual(tail, append(slices.Clone(codexSandbox), "kick")) {
		t.Fatalf("reviewer tail = %q", tail)
	}
}

func TestCodexOnOllamaHeadlessAndReview(t *testing.T) {
	dir := t.TempDir()
	f := &fakeExec{stdout: `{"type":"thread.started","thread_id":"T-1"}` + "\n"}
	d := NewCodex(testRuntime(f))
	w := codexOllama()
	turn := Turn{Worker: w, Root: "/repo", Dir: dir, Log: "x.log", Prompt: "P"}
	if _, err := d.Headless(context.Background(), turn, ApplierFiles{}, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []string{"exec", "-s", "workspace-write", "-C", "/repo", "--json", "-m", "qwen3.8:27b-mlx", "--search", "--oss", "--local-provider", "ollama", "-"}
	if !reflect.DeepEqual(f.args, want) {
		t.Fatalf("headless = %q", f.args)
	}
	if _, err := d.Review(context.Background(), turn, io.Discard); err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(f.args, "--oss"); i < 0 || !reflect.DeepEqual(f.args[i:i+3], codexOSS) || f.args[len(f.args)-1] != "-" {
		t.Fatalf("review = %q", f.args)
	}
	// a resumed turn keeps the flags before the resume subcommand
	turn.Session, turn.Resume = "T-1", true
	if _, err := d.Headless(context.Background(), turn, ApplierFiles{}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if o, r := slices.Index(f.args, "--oss"), slices.Index(f.args, "resume"); o < 0 || r < o {
		t.Fatalf("resume = %q", f.args)
	}
	if !slices.Contains(f.env, "CODEX_OSS_BASE_URL=http://gpu:11434/v1") {
		t.Fatalf("env = %q", f.env)
	}
}

func TestNoProviderArgvUnchanged(t *testing.T) {
	// a worker with no provider: no provider flags anywhere, byte-identical to before
	w := config.Worker{Harness: config.Codex, Model: "gpt-5.5", ExtraArgs: []string{"--search"}}
	d := NewCodex(Runtime{})
	for name, argv := range map[string][]string{
		"applier":  d.Interactive(w, "/repo", ApplierFiles{}, "", "kick"),
		"reviewer": d.InteractiveReviewer(w, "/repo", "/run/out", ReviewerFiles{}, "", "kick"),
	} {
		for _, bad := range []string{"--oss", "--local-provider", "ollama"} {
			if slices.Contains(argv, bad) {
				t.Errorf("%s: %q in %q", name, bad, argv)
			}
		}
	}
}

// stream: the provider's variables override the caller's, and the backend
// selectors are dropped.
func TestStreamAppliesProviderEnvironment(t *testing.T) {
	f := &fakeExec{stdout: `{"type":"result","is_error":false,"result":"done"}` + "\n"}
	rt := Runtime{Exec: f.run, Now: fixedNow, Environ: func() []string {
		return []string{"PATH=/bin", "ANTHROPIC_API_KEY=sk-real", "ANTHROPIC_BASE_URL=https://api.example",
			"CLAUDE_CODE_USE_BEDROCK=1", "CLAUDE_CODE_USE_MANTLE=1", "ANTHROPIC_UNIX_SOCKET=/tmp/fwd.sock", "AGTERM_ENABLED=1", "HOME=/h"}
	}}
	w := claudeOllama("m")
	turn := Turn{Worker: w, Root: "/repo", Dir: t.TempDir(), Log: "a.log", Prompt: "P", Session: "S"}
	if _, err := NewClaude(rt).Headless(context.Background(), turn, ApplierFiles{}, io.Discard); err != nil {
		t.Fatal(err)
	}
	count := func(prefix string) (n int) {
		for _, kv := range f.env {
			if strings.HasPrefix(kv, prefix) {
				n++
			}
		}
		return n
	}
	if !slices.Contains(f.env, "ANTHROPIC_API_KEY=") || slices.Contains(f.env, "ANTHROPIC_API_KEY=sk-real") || count("ANTHROPIC_API_KEY=") != 1 {
		t.Fatalf("api key in env: %q", f.env)
	}
	if !slices.Contains(f.env, "ANTHROPIC_BASE_URL=http://gpu:11434") || count("ANTHROPIC_BASE_URL=") != 1 {
		t.Fatalf("base url in env: %q", f.env)
	}
	for _, name := range wantBackendSelectors {
		if count(name+"=") != 0 {
			t.Errorf("%s survived: %q", name, f.env)
		}
	}
	if !slices.Contains(f.env, "PATH=/bin") || !slices.Contains(f.env, "HOME=/h") || count("AGTERM_") != 0 {
		t.Fatalf("env = %q", f.env)
	}
}

func TestStreamNativeWorkerKeepsEnvironment(t *testing.T) {
	f := &fakeExec{stdout: `{"type":"result","is_error":false,"result":"done"}` + "\n"}
	rt := Runtime{Exec: f.run, Now: fixedNow, Environ: func() []string {
		return []string{"PATH=/bin", "ANTHROPIC_API_KEY=sk-real", "CLAUDE_CODE_USE_MANTLE=1", "ANTHROPIC_UNIX_SOCKET=/tmp/fwd.sock"}
	}}
	turn := Turn{Worker: config.Worker{Harness: config.Claude}, Root: "/repo", Dir: t.TempDir(), Log: "a.log", Session: "S"}
	if _, err := NewClaude(rt).Headless(context.Background(), turn, ApplierFiles{}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.env, []string{"PATH=/bin", "ANTHROPIC_API_KEY=sk-real", "CLAUDE_CODE_USE_MANTLE=1", "ANTHROPIC_UNIX_SOCKET=/tmp/fwd.sock"}) {
		t.Fatalf("env = %q", f.env)
	}
}

func TestStreamReviewerOnOllamaDropsSelectors(t *testing.T) {
	f := &fakeExec{stdout: claudeEvents}
	environ := []string{"PATH=/bin"}
	for _, n := range wantBackendSelectors {
		environ = append(environ, n+"=1")
	}
	rt := Runtime{Exec: f.run, Now: fixedNow, Environ: func() []string { return environ }}
	turn := Turn{Worker: claudeOllama("m"), Root: "/repo", Dir: t.TempDir(), Log: "r.log", Session: "S-1"}
	if _, err := NewClaude(rt).Review(context.Background(), turn, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, kv := range f.env {
		for _, n := range wantBackendSelectors {
			if strings.HasPrefix(kv, n+"=") {
				t.Errorf("%s reached the reviewer", kv)
			}
		}
	}
	if !slices.Contains(f.env, "ANTHROPIC_AUTH_TOKEN=ollama") {
		t.Fatalf("env = %q", f.env)
	}
}

// claude applier on ollama: the mandatory flags come after the tuning, with
// --setting-sources "" so no settings file of the user's is loaded, and with no
// MCP servers and no skills or custom commands in its first prompt.
func TestClaudeApplierOnOllamaMandatoryFlagsAfterTuning(t *testing.T) {
	d := NewClaude(Runtime{})
	files := ApplierFiles{Settings: "/run/s.json", Rules: "/run/r.md"}
	w := claudeOllama("inkling-2-mini")
	w.Effort = "high"
	w.ExtraArgs = []string{"--max-turns", "9"}
	mandatory := []string{"--permission-mode", "acceptEdits", "--settings", "/run/s.json", "--setting-sources", "", "--append-system-prompt-file", "/run/r.md",
		"--strict-mcp-config", "--disable-slash-commands"}

	got := d.Interactive(w, "/repo", files, "S-1", "kick")
	want := append(append([]string{"claude", "--session-id", "S-1", "--model", "inkling-2-mini", "--effort", "high", "--max-turns", "9"}, mandatory...), "kick")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("interactive =\n%q\nwant\n%q", got, want)
	}

	f := &fakeExec{stdout: `{"type":"result","is_error":false,"result":"done"}` + "\n"}
	turn := Turn{Worker: w, Root: "/repo", Dir: t.TempDir(), Log: "a.log", Prompt: "P", Session: "S-1"}
	if _, err := NewClaude(testRuntime(f)).Headless(context.Background(), turn, files, io.Discard); err != nil {
		t.Fatal(err)
	}
	wantH := append(append([]string{"-p", "--output-format", "stream-json", "--verbose",
		"--model", "inkling-2-mini", "--effort", "high", "--max-turns", "9"}, mandatory...), "--session-id", "S-1")
	if !reflect.DeepEqual(f.args, wantH) {
		t.Fatalf("headless =\n%q\nwant\n%q", f.args, wantH)
	}
}

func TestClaudeApplierNativeArgvUnchanged(t *testing.T) {
	d := NewClaude(Runtime{})
	files := ApplierFiles{Settings: "/run/s.json", Rules: "/run/r.md"}
	got := d.Interactive(config.Worker{Harness: config.Claude, PermissionMode: "auto", Model: "sonnet", ExtraArgs: []string{"--add-dir", "/x"}}, "/repo", files, "S-1", "kick")
	want := []string{"claude", "--permission-mode", "auto", "--settings", "/run/s.json", "--append-system-prompt-file", "/run/r.md",
		"--session-id", "S-1", "--model", "sonnet", "--add-dir", "/x", "kick"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv = %q", got)
	}
	if slices.Contains(got, "--setting-sources") {
		t.Fatal("native applier must keep loading the user's settings")
	}
	for _, f := range []string{"--strict-mcp-config", "--disable-slash-commands"} {
		if slices.Contains(got, f) {
			t.Fatalf("native applier argv carries %s", f)
		}
	}
}
