package cli

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/agterm/agtermtest"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/harness"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

var backendSelectors = []string{
	"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
	"CLAUDE_CODE_USE_ANTHROPIC_AWS", "CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD",
	"CLAUDE_CODE_USE_MANTLE", "CLAUDE_CODE_USE_GATEWAY", "CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST",
	"ANTHROPIC_UNIX_SOCKET",
}

// unsetPrefix is the `-u NAME` part of a companion command on a claude provider worker.
func unsetPrefix() string {
	var parts []string
	for _, n := range backendSelectors {
		parts = append(parts, "'-u' '"+n+"'")
	}
	return strings.Join(parts, " ")
}

func claudeEnvPairs(endpoint, model string) string {
	pairs := []string{
		"ANTHROPIC_BASE_URL=" + endpoint, "ANTHROPIC_AUTH_TOKEN=ollama", "ANTHROPIC_API_KEY=",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL=" + model, "ANTHROPIC_DEFAULT_SONNET_MODEL=" + model, "ANTHROPIC_DEFAULT_OPUS_MODEL=" + model,
		"ANTHROPIC_SMALL_FAST_MODEL=" + model, "CLAUDE_CODE_SUBAGENT_MODEL=" + model,
	}
	var out []string
	for _, p := range pairs {
		out = append(out, "'"+p+"'")
	}
	return strings.Join(out, " ")
}

func TestApplyStartClaudeApplierCompanionOnOllama(t *testing.T) {
	h := newHarness(t, true)
	h.vars["PATH"] = "/usr/bin"
	root := repoWith(t, h, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "--applier", "claude@ollama:inkling-2-mini", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	prompt := filepath.Join(dir, "rounds", "1", "prompt.md")
	wantCmd := "env " + unsetPrefix() + " 'PATH=/usr/bin' " + claudeEnvPairs("http://localhost:11434", "inkling-2-mini") +
		" 'claude' '--model=inkling-2-mini' '--session=SESS-NEW' 'Read " + prompt + " and follow it.'"
	assertCalls(t, h.ctl,
		agtermtest.Call{Method: "NewCompanion", Args: []string{"SELF", "add-auth · claude-apply r1", wantCmd, root}},
		agtermtest.Call{Method: "Wait", Args: []string{"COMP-1", "active,completed,blocked", "1m0s"}},
	)
	s := readApplyState(t, dir)
	want := config.Worker{Harness: "claude", Provider: "ollama", Model: "inkling-2-mini", PermissionMode: "acceptEdits", Endpoint: "http://localhost:11434", GenerationTimeout: 900}
	if !reflect.DeepEqual(s.Worker, want) || !s.TurnHooks {
		t.Fatalf("worker.json = %+v", s)
	}
	// the settings carry the sandbox and the agent-status hooks
	wantSettings, err := applierSettings("/usr/local/bin/agk", dir, want)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, settingsFile)); string(b) != string(wantSettings) || !strings.Contains(string(b), `"strictAllowlist": true`) {
		t.Fatalf("settings file = %s", b)
	}
	if !reflect.DeepEqual(h.modelCalls, []string{"http://localhost:11434"}) {
		t.Fatalf("provider checks = %v", h.modelCalls)
	}
}

func TestApplyStartOllamaHostIsNormalizedAndPinned(t *testing.T) {
	h := newHarness(t, true)
	h.vars["OLLAMA_HOST"] = "gpu-box"
	root := repoWith(t, h, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "--applier", "claude@ollama:m", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if cmd := h.ctl.Calls[0].Args[2]; !strings.Contains(cmd, "'ANTHROPIC_BASE_URL=http://gpu-box:11434'") {
		t.Fatalf("cmd = %q", cmd)
	}
	if s := readApplyState(t, applyDir(root)); s.Worker.Endpoint != "http://gpu-box:11434" {
		t.Fatalf("pinned endpoint = %q", s.Worker.Endpoint)
	}
	if !reflect.DeepEqual(h.modelCalls, []string{"http://gpu-box:11434"}) {
		t.Fatalf("provider checks = %v", h.modelCalls)
	}
}

func TestApplyStartCodexOnOllamaCompanion(t *testing.T) {
	h := newHarness(t, true)
	root := repoWith(t, h, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "--applier", "codex@ollama:qwen3.8:27b-mlx", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if cmd := h.ctl.Calls[0].Args[2]; !strings.HasPrefix(cmd, "env 'CODEX_OSS_BASE_URL=http://localhost:11434/v1' 'codex' '--model=qwen3.8:27b-mlx' ") {
		t.Fatalf("cmd = %q", cmd)
	}
	if strings.Contains(h.ctl.Calls[0].Args[2], "'-u'") {
		t.Fatal("a codex worker removes no variables")
	}
	dir := applyDir(root)
	for _, f := range []string{settingsFile, rulesFile} {
		if exists(filepath.Join(dir, f)) {
			t.Fatalf("codex run wrote %s", f)
		}
	}
}

func TestReviewStartCodexReviewerOnOllama(t *testing.T) {
	h := newHarness(t, true)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	scriptScope(h, root)
	if code := h.env.ReviewStart(context.Background(), []string{"--reviewer", "codex@ollama:qwen3.8:27b-mlx"}); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	cmd := h.ctl.Calls[0].Args[2]
	if !strings.HasPrefix(cmd, "env 'CODEX_OSS_BASE_URL=http://localhost:11434/v1' 'codex' 'review' '--model=qwen3.8:27b-mlx' ") {
		t.Fatalf("cmd = %q", cmd)
	}
	dir := filepath.Join(root, ".agk", "reviews", "20261105-100000")
	if s := readState(t, dir); s.Worker.Provider != "ollama" || s.Worker.Endpoint != "http://localhost:11434" || s.Worker.Model != "qwen3.8:27b-mlx" {
		t.Fatalf("worker.json = %+v", s.Worker)
	}
}

func TestReviewStartClaudeReviewerOnOllama(t *testing.T) {
	h := newHarness(t, true)
	h.vars["PATH"] = "/usr/bin"
	root, _ := filepath.EvalSymlinks(t.TempDir())
	scriptScope(h, root)
	if code := h.env.ReviewStart(context.Background(), []string{"--reviewer", "claude@ollama:inkling-2-mini"}); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	cmd := h.ctl.Calls[0].Args[2]
	if !strings.HasPrefix(cmd, "env "+unsetPrefix()+" 'PATH=/usr/bin' "+claudeEnvPairs("http://localhost:11434", "inkling-2-mini")+" 'claude' 'review' ") {
		t.Fatalf("cmd = %q", cmd)
	}
}

// every backend selector is removed for both roles, in a companion command
func TestCompanionCommandRemovesEveryBackendSelector(t *testing.T) {
	for _, name := range backendSelectors {
		for _, role := range []string{"applier", "reviewer"} {
			t.Run(name+"/"+role, func(t *testing.T) {
				h := newHarness(t, true)
				h.vars[name] = "1" // the caller has it set; the command must remove it
				var cmd string
				if role == "applier" {
					repoWith(t, h, "")
					h.ctl.WaitStatus = "active"
					if code := runApply(h, "start", "--applier", "claude@ollama:m", "add-auth"); code != 0 {
						t.Fatalf("exit %d: %s", code, h.err)
					}
				} else {
					root, _ := filepath.EvalSymlinks(t.TempDir())
					scriptScope(h, root)
					if code := h.env.ReviewStart(context.Background(), []string{"--reviewer", "claude@ollama:m"}); code != 0 {
						t.Fatalf("exit %d: %s", code, h.err)
					}
				}
				cmd = h.ctl.Calls[0].Args[2]
				if !strings.Contains(cmd, "'-u' '"+name+"' ") {
					t.Fatalf("cmd lacks -u %s: %q", name, cmd)
				}
				if strings.Contains(cmd, name+"=") {
					t.Fatalf("cmd sets %s: %q", name, cmd)
				}
			})
		}
	}
}

func TestNativeWorkerKeepsItsBackendSelector(t *testing.T) {
	h := newHarness(t, true)
	h.vars["CLAUDE_CODE_USE_MANTLE"] = "1"
	h.vars["ANTHROPIC_UNIX_SOCKET"] = "/tmp/fwd.sock"
	repoWith(t, h, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	cmd := h.ctl.Calls[0].Args[2]
	if strings.Contains(cmd, "'-u'") || strings.HasPrefix(cmd, "env") || strings.Contains(cmd, "ANTHROPIC") {
		t.Fatalf("native cmd = %q", cmd)
	}
	if len(h.modelCalls) != 0 {
		t.Fatalf("a worker with no provider is not checked: %v", h.modelCalls)
	}
}

func TestApplyInlineRoundsOnOllama(t *testing.T) {
	h := newHarness(t, false)
	root := repoWith(t, h, "")
	claude := h.drivers["claude"]
	claude.onHeadless = func(tr harness.Turn) {
		os.WriteFile(filepath.Join(tr.Dir, apply.ReportFile), []byte(doneReport), 0o644)
	}
	if code := runApply(h, "start", "--applier", "claude@ollama:m", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	want := config.Worker{Harness: "claude", Provider: "ollama", Model: "m", PermissionMode: "acceptEdits", Endpoint: "http://localhost:11434", GenerationTimeout: 900}
	if len(claude.headless) != 1 || !reflect.DeepEqual(claude.headless[0].Worker, want) {
		t.Fatalf("headless = %+v", claude.headless)
	}
	// later rounds use the recorded worker, not the caller's current environment
	h.vars["OLLAMA_HOST"] = "other:9999"
	note := filepath.Join(t.TempDir(), "notes.md")
	os.WriteFile(note, []byte("fix it"), 0o644)
	if code := runApply(h, "send", dir, note); code != 0 {
		t.Fatalf("send exit %d: %s", code, h.err)
	}
	if len(claude.headless) != 2 || !reflect.DeepEqual(claude.headless[1].Worker, want) {
		t.Fatalf("round 2 = %+v", claude.headless)
	}
	if len(h.modelCalls) != 1 {
		t.Fatalf("only the start checks the provider: %v", h.modelCalls)
	}
}

func TestOllamaHostThatCannotBeQuotedIsRefusedBeforeARunDir(t *testing.T) {
	h := newHarness(t, true)
	h.vars["OLLAMA_HOST"] = `gpu\box`
	root := repoWith(t, h, "")
	if code := runApply(h, "start", "--applier", "claude@ollama:m", "add-auth"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	noRunDir(t, root)
	if len(h.ctl.Calls) != 0 {
		t.Fatalf("calls = %v", h.ctl.Calls)
	}
}

// --- the provider check ---

func TestApplyStartServerNotRunning(t *testing.T) {
	h := newHarness(t, true)
	h.modelsErr = errors.New("connection refused")
	h.vars["OLLAMA_HOST"] = "gpu-box:9999"
	root := repoWith(t, h, "[applier]\nworktree = true\n")
	if code := runApply(h, "start", "--applier", "claude@ollama:inkling-2-mini", "add-auth"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "http://gpu-box:9999") || !strings.Contains(h.err.String(), "connection refused") {
		t.Fatalf("stderr = %q", h.err)
	}
	noRunDir(t, root)
	if len(h.ctl.Calls) != 0 || len(h.wt.calls) != 0 || h.out.Len() != 0 {
		t.Fatalf("ctl %v worktree %v stdout %q", h.ctl.Calls, h.wt.calls, h.out)
	}
}

func TestApplyStartModelNotPulled(t *testing.T) {
	h := newHarness(t, true)
	h.models = []string{"other:latest"}
	root := repoWith(t, h, "")
	if code := runApply(h, "start", "--applier", "claude@ollama:inkling-2-mini", "add-auth"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "inkling-2-mini") || !strings.Contains(h.err.String(), "ollama pull inkling-2-mini") {
		t.Fatalf("stderr = %q", h.err)
	}
	noRunDir(t, root)
	if len(h.ctl.Calls) != 0 {
		t.Fatalf("calls = %v", h.ctl.Calls)
	}
}

func TestProviderCheckMatchesTags(t *testing.T) {
	cases := []struct {
		name   string
		models []string
		model  string
		ok     bool
	}{
		{"tagged model present", []string{"inkling-2-mini:26b-a5b-nvfp4"}, "inkling-2-mini:26b-a5b-nvfp4", true},
		{"untagged is latest", []string{"inkling-2-mini:latest"}, "inkling-2-mini", true},
		{"untagged without latest", []string{"inkling-2-mini:26b-a5b-nvfp4"}, "inkling-2-mini", false},
		{"other tag", []string{"inkling-2-mini:latest"}, "inkling-2-mini:26b-a5b-nvfp4", false},
		{"namespaced", []string{"hf.co/org/m:latest"}, "hf.co/org/m", true},
		{"empty list", nil, "m", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, true)
			h.models = tc.models
			repoWith(t, h, "")
			h.ctl.WaitStatus = "active"
			code := runApply(h, "start", "--applier", "claude@ollama:"+tc.model, "add-auth")
			if (code == 0) != tc.ok {
				t.Fatalf("exit %d: %s", code, h.err)
			}
		})
	}
}

func TestReviewStartProviderCheck(t *testing.T) {
	h := newHarness(t, true)
	h.modelsErr = errors.New("connection refused")
	root, _ := filepath.EvalSymlinks(t.TempDir())
	scriptScope(h, root)
	if code := h.env.ReviewStart(context.Background(), []string{"--reviewer", "codex@ollama:qwen3.8:27b-mlx"}); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "http://localhost:11434") {
		t.Fatalf("stderr = %q", h.err)
	}
	if exists(filepath.Join(root, ".agk")) || len(h.ctl.Calls) != 0 {
		t.Fatalf("run dir or companion created: calls %v", h.ctl.Calls)
	}

	h = newHarness(t, true)
	h.models = []string{"other:latest"}
	scriptScope(h, root)
	if code := h.env.ReviewStart(context.Background(), []string{"--reviewer", "claude@ollama:inkling-2-mini"}); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "ollama pull inkling-2-mini") || exists(filepath.Join(root, ".agk")) {
		t.Fatalf("stderr = %q", h.err)
	}
}

func TestEachStartChecksOnlyItsOwnRole(t *testing.T) {
	// a reviewer on ollama is not checked by `apply start`, an applier on
	// ollama not by `review start`
	h := newHarness(t, true)
	repoWith(t, h, "[reviewer]\nprovider = \"ollama\"\nmodel = \"m\"\n")
	h.modelsErr = errors.New("down")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("apply start: exit %d: %s", code, h.err)
	}
	h = newHarness(t, true)
	h.modelsErr = errors.New("down")
	root, _ := filepath.EvalSymlinks(t.TempDir())
	scriptScope(h, root)
	os.WriteFile(filepath.Join(root, ".agk.toml"), []byte("[applier]\nprovider = \"ollama\"\nmodel = \"m\"\n"), 0o644)
	h.env.RepoRoot = func(context.Context, string) (string, error) { return root, nil }
	if code := h.env.ReviewStart(context.Background(), nil); code != 0 {
		t.Fatalf("review start: exit %d: %s", code, h.err)
	}
	if len(h.modelCalls) != 0 {
		t.Fatalf("checked: %v", h.modelCalls)
	}
}

func TestReviewSendDoesNotCheckTheProviderAndKeepsThePinnedEndpoint(t *testing.T) {
	w := config.Worker{Harness: "codex", Provider: "ollama", Model: "m", Endpoint: "http://localhost:11434"}
	// inline run
	h := newHarness(t, false)
	root, dir := runDirWith(t, w, "")
	writeResultFile(t, dir, completedResult)
	scriptScope(h, root)
	h.drivers["codex"].outputs = []string{approve}
	h.vars["OLLAMA_HOST"] = "other:9999"
	h.modelsErr = errors.New("server went away")
	if code := runSend(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	turns := h.drivers["codex"].turns
	if len(turns) != 1 || turns[0].Worker.Endpoint != "http://localhost:11434" || turns[0].Worker.Provider != "ollama" {
		t.Fatalf("turns = %+v", turns)
	}
	if len(h.modelCalls) != 0 {
		t.Fatalf("a re-review round does not check the provider: %v", h.modelCalls)
	}
}

func TestReviewSendInteractiveRunOnOllamaDoesNotCheck(t *testing.T) {
	h := newHarness(t, true)
	root, dir := sendDir(t, h, "", true)
	_ = root
	st := reviewState{Worker: config.Worker{Harness: "codex", Provider: "ollama", Model: "m", Endpoint: "http://localhost:11434"}, Base: "main", Interactive: true}
	if err := rundir.WriteJSON(dir, workerFile, st); err != nil {
		t.Fatal(err)
	}
	h.modelsErr = errors.New("server went away")
	h.ctl.WaitStatus = "active"
	if code := runSend(h, dir); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if len(h.modelCalls) != 0 {
		t.Fatalf("provider checks = %v", h.modelCalls)
	}
}

func TestOllamaModelsReadsTags(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		io.WriteString(w, `{"models":[{"name":"inkling-2-mini:26b-a5b-nvfp4","model":"inkling-2-mini:26b-a5b-nvfp4"},{"name":"qwen3.8:27b-mlx"}]}`)
	}))
	defer srv.Close()
	got, err := ollamaModels(context.Background(), srv.URL+"/")
	if err != nil || path != "/api/tags" || !reflect.DeepEqual(got, []string{"inkling-2-mini:26b-a5b-nvfp4", "qwen3.8:27b-mlx"}) {
		t.Fatalf("got %q, %v (path %q)", got, err, path)
	}
}

func TestOllamaModelsFailures(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"status":   func(w http.ResponseWriter, r *http.Request) { http.Error(w, "nope", http.StatusInternalServerError) },
		"not json": func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<html>") },
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(handler)
			defer srv.Close()
			if _, err := ollamaModels(context.Background(), srv.URL); err == nil {
				t.Fatal("want error")
			}
		})
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	if _, err := ollamaModels(context.Background(), url); err == nil {
		t.Fatal("a server that is down must be an error")
	}
}
