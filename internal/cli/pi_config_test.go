package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// userConfig writes the user config file and returns its path.
func userConfig(t *testing.T, h *tenv, body string) string {
	t.Helper()
	xdg := t.TempDir()
	h.vars["XDG_CONFIG_HOME"] = xdg
	p := filepath.Join(xdg, "agk", "config.toml")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestConfigContextBudgetAndConsentDefaults(t *testing.T) {
	h := newHarness(t, false)
	got := showConfig(t, h)
	a, r := got["applier"], got["reviewer"]
	if a.Unsandboxed == nil || *a.Unsandboxed || a.Sources["unsandboxed"] != "default" {
		t.Errorf("applier unsandboxed = %+v", a)
	}
	if r.Unsandboxed != nil || r.Sources["unsandboxed"] != "" {
		t.Errorf("the reviewer has no unsandboxed: %+v", r)
	}
	if a.MaxContext != nil || r.MaxContext != nil {
		t.Errorf("max_context must be left out when unset: %s", h.out)
	}
	if a.Sources["max_context"] != "default" || r.Sources["max_context"] != "default" {
		t.Errorf("max_context sources: %q %q", a.Sources["max_context"], r.Sources["max_context"])
	}
}

func TestConfigContextBudgetAndConsentShown(t *testing.T) {
	h := newHarness(t, false)
	user := userConfig(t, h, "[applier]\nunsandboxed = true\n")
	root := repoWith(t, h, "[applier]\nmax_context = 120000\n\n[reviewer]\nmax_context = 60000\n")
	got := showConfig(t, h)
	a, r := got["applier"], got["reviewer"]
	repo := filepath.Join(root, ".agk.toml")
	if a.MaxContext == nil || *a.MaxContext != 120000 || a.Sources["max_context"] != repo {
		t.Errorf("applier max_context: %+v", a)
	}
	if a.Unsandboxed == nil || !*a.Unsandboxed || a.Sources["unsandboxed"] != user {
		t.Errorf("applier unsandboxed: %+v", a)
	}
	if r.MaxContext == nil || *r.MaxContext != 60000 || r.Sources["max_context"] != repo {
		t.Errorf("reviewer max_context: %+v", r)
	}
}

func TestConfigPiApplier(t *testing.T) {
	h := newHarness(t, false)
	a := showConfig(t, h, "--applier", "pi@ollama:m")["applier"]
	if a.Harness != "pi" || a.Provider == nil || *a.Provider != "ollama" || a.PermissionMode != nil || a.SandboxDomains == nil {
		t.Fatalf("applier = %+v", a)
	}
}

func TestPiRefusedByRole(t *testing.T) {
	for name, args := range map[string][]string{
		"--reviewer":      {"--reviewer", "pi@ollama:m"},
		"provider ollama": {"--applier", "pi:m"},
	} {
		h := newHarness(t, false)
		if code := h.env.Config(context.Background(), args); code != 1 {
			t.Fatalf("%v: exit %d", args, code)
		}
		if !strings.Contains(strings.ReplaceAll(h.err.String(), `"`, ""), name) || h.out.Len() != 0 {
			t.Errorf("%v: stderr %q stdout %q", args, h.err, h.out)
		}
	}
}

func TestReviewStartRefusesAPiReviewer(t *testing.T) {
	h := newHarness(t, true)
	root, _ := filepath.EvalSymlinks(t.TempDir())
	scriptScope(h, root)
	if code := h.env.ReviewStart(context.Background(), []string{"--reviewer", "pi@ollama:m"}); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(h.err.String(), "--reviewer") {
		t.Errorf("stderr = %q", h.err)
	}
	if exists(filepath.Join(root, ".agk")) || len(h.ctl.Calls) != 0 {
		t.Errorf("a run dir or companion was created: %v", h.ctl.Calls)
	}
}
