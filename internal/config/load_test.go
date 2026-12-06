package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadMissingFileIsSkipped(t *testing.T) {
	f, err := LoadFile(filepath.Join(t.TempDir(), "none.toml"))
	if err != nil || f != nil {
		t.Fatalf("LoadFile = %v, %v; want nil, nil", f, err)
	}
}

func TestLoadValid(t *testing.T) {
	p := writeFile(t, `
[applier]
harness = "claude"
model = "claude-sonnet-5-5"
effort = "high"
permission_mode = "acceptEdits"
extra_args = ["--add-dir", "/tmp/x"]

[reviewer]
harness = "codex"
`)
	f, err := LoadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	a := f.Roles[Applier]
	if a == nil || *a.Harness != "claude" || *a.Model != "claude-sonnet-5-5" || *a.Effort != "high" ||
		*a.PermissionMode != "acceptEdits" || strings.Join(*a.ExtraArgs, " ") != "--add-dir /tmp/x" {
		t.Fatalf("applier = %+v", a)
	}
	if r := f.Roles[Reviewer]; r == nil || *r.Harness != "codex" || r.Model != nil {
		t.Fatalf("reviewer = %+v", r)
	}
}

func TestLoadInvalid(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"not toml":             {`[applier`, ""},
		"unknown table":        {"[flow]\nx = 1\n", "flow"},
		"empty unknown table":  {"[flow]\n", "flow"},
		"top-level key":        {"harness = \"claude\"\n", "harness"},
		"unknown key":          {"[reviewer]\nmodle = \"x\"\n", "reviewer.modle"},
		"unknown harness":      {"[applier]\nharness = \"gemini\"\n", "applier.harness"},
		"wrong type":           {"[reviewer]\nmodel = 5\n", "reviewer.model"},
		"role not a table":     {"applier = \"claude\"\n", "applier"},
		"permission on review": {"[reviewer]\npermission_mode = \"auto\"\n", "reviewer.permission_mode"},
		"codex permission":     {"[applier]\nharness = \"codex\"\npermission_mode = \"auto\"\n", "applier.permission_mode"},
		"extra arg newline":    {"[applier]\nextra_args = [\"--x\\nrm\"]\n", "applier.extra_args"},
		"extra arg backslash":  {"[applier]\nextra_args = [\"a\\\\b\"]\n", "applier.extra_args"},
		"model line break":     {"[reviewer]\nmodel = \"a\\rb\"\n", "reviewer.model"},
		"empty harness":        {"[reviewer]\nharness = \"\"\n", "reviewer.harness"},
		"worktree on reviewer": {"[reviewer]\nworktree = true\n", "reviewer.worktree"},
		"worktree wrong type":  {"[applier]\nworktree = \"yes\"\n", "applier.worktree"},
		"unknown provider":     {"[reviewer]\nprovider = \"lmstudio\"\n", "reviewer.provider"},
		"empty provider":       {"[applier]\nprovider = \"\"\n", "applier.provider"},
		"provider wrong type":  {"[applier]\nprovider = 5\n", "applier.provider"},
		"domains on reviewer":  {"[reviewer]\nsandbox_domains = [\"x.example\"]\n", "reviewer.sandbox_domains"},
		"domains wrong type":   {"[applier]\nsandbox_domains = \"x.example\"\n", "applier.sandbox_domains"},
		"domains not strings":  {"[applier]\nsandbox_domains = [1]\n", "applier.sandbox_domains"},
		"domain backslash":     {"[applier]\nsandbox_domains = [\"a\\\\b\"]\n", "applier.sandbox_domains"},
		"domain line break":    {"[applier]\nsandbox_domains = [\"a\\nb\"]\n", "applier.sandbox_domains"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := writeFile(t, tc.body)
			_, err := LoadFile(p)
			if err == nil {
				t.Fatal("want error")
			}
			if !strings.Contains(err.Error(), p) {
				t.Errorf("error %q does not name the file", err)
			}
			if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not name %q", err, tc.want)
			}
		})
	}
}

func TestLoadWorktree(t *testing.T) {
	f, err := LoadFile(writeFile(t, "[applier]\nworktree = true\n"))
	if err != nil {
		t.Fatal(err)
	}
	a := f.Roles[Applier]
	if a == nil || a.Worktree == nil || !*a.Worktree {
		t.Fatalf("applier = %+v", a)
	}
	// worktree is valid for a codex applier too (unlike permission_mode)
	if _, err := LoadFile(writeFile(t, "[applier]\nharness = \"codex\"\nworktree = false\n")); err != nil {
		t.Fatal(err)
	}
}

func TestLoadProvider(t *testing.T) {
	f, err := LoadFile(writeFile(t, "[applier]\nprovider = \"ollama\"\nmodel = \"m\"\nsandbox_domains = [\"x.example\", \"y.example\"]\n\n[reviewer]\nprovider = \"ollama\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	a := f.Roles[Applier]
	if a.Provider == nil || *a.Provider != "ollama" || a.SandboxDomains == nil || strings.Join(*a.SandboxDomains, " ") != "x.example y.example" {
		t.Fatalf("applier = %+v", a)
	}
	if r := f.Roles[Reviewer]; r.Provider == nil || *r.Provider != "ollama" {
		t.Fatalf("reviewer = %+v", r)
	}
}

func TestLoadUnknownProviderNamesAccepted(t *testing.T) {
	p := writeFile(t, "[reviewer]\nprovider = \"lmstudio\"\n")
	_, err := LoadFile(p)
	if err == nil || !strings.Contains(err.Error(), "ollama") || !strings.Contains(err.Error(), "reviewer.provider") || !strings.Contains(err.Error(), p) {
		t.Fatalf("err = %v", err)
	}
}
