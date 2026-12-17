package config

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func load(t *testing.T, body string) *File {
	t.Helper()
	f, err := LoadFile(writeFile(t, body))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestResolveDefaults(t *testing.T) {
	r, err := Resolve(nil, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	want := Worker{Harness: Claude, PermissionMode: "auto", GenerationTimeout: 900}
	if !reflect.DeepEqual(r.Applier, want) {
		t.Fatalf("applier = %+v", r.Applier)
	}
	if !reflect.DeepEqual(r.Reviewer, Worker{Harness: Codex}) {
		t.Fatalf("reviewer = %+v", r.Reviewer)
	}
	for _, role := range []string{Applier, Reviewer} {
		for _, k := range []string{"harness", "model", "effort", "extra_args"} {
			if s := r.Sources[role][k]; s != "default" {
				t.Errorf("%s.%s source = %q", role, k, s)
			}
		}
	}
	if r.Sources[Applier]["permission_mode"] != "default" {
		t.Error("applier permission_mode source")
	}
	if r.Applier.Worktree || r.Sources[Applier]["worktree"] != "default" {
		t.Errorf("applier worktree = %v, source %q", r.Applier.Worktree, r.Sources[Applier]["worktree"])
	}
	if _, ok := r.Sources[Reviewer]["worktree"]; ok {
		t.Error("reviewer has no worktree")
	}
	if _, ok := r.Sources[Reviewer]["permission_mode"]; ok {
		t.Error("reviewer has no permission_mode")
	}
}

func TestResolveRepoOverridesUser(t *testing.T) {
	user := load(t, "[reviewer]\nmodel = \"gpt-5.5\"\neffort = \"high\"\n")
	repo := load(t, "[reviewer]\neffort = \"medium\"\n")
	r, err := Resolve([]*File{user, repo}, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Reviewer.Model != "gpt-5.5" || r.Reviewer.Effort != "medium" || r.Reviewer.Harness != Codex {
		t.Fatalf("reviewer = %+v", r.Reviewer)
	}
	if r.Sources[Reviewer]["model"] != user.Path || r.Sources[Reviewer]["effort"] != repo.Path {
		t.Fatalf("sources = %v", r.Sources[Reviewer])
	}
}

func TestResolveNilFilesSkipped(t *testing.T) {
	if _, err := Resolve([]*File{nil, nil}, Flags{}); err != nil {
		t.Fatal(err)
	}
}

func TestResolveFlagModel(t *testing.T) {
	user := load(t, "[reviewer]\nharness = \"codex\"\neffort = \"high\"\n")
	r, err := Resolve([]*File{user}, Flags{Reviewer: "codex:gpt-5.5-mini"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Reviewer, Worker{Harness: Codex, Model: "gpt-5.5-mini", Effort: "high"}) {
		t.Fatalf("reviewer = %+v", r.Reviewer)
	}
	if r.Sources[Reviewer]["model"] != "flag" || r.Sources[Reviewer]["harness"] != "flag" || r.Sources[Reviewer]["effort"] != user.Path {
		t.Fatalf("sources = %v", r.Sources[Reviewer])
	}
}

func TestResolveFlagHarnessSwitchDropsForeignOptions(t *testing.T) {
	user := load(t, "[reviewer]\nharness = \"codex\"\nmodel = \"gpt-5.5\"\nextra_args = [\"--profile\", \"review\"]\n")
	r, err := Resolve([]*File{user}, Flags{Reviewer: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Reviewer, Worker{Harness: Claude}) {
		t.Fatalf("reviewer = %+v", r.Reviewer)
	}
	if r.Sources[Reviewer]["model"] != "default" || r.Sources[Reviewer]["extra_args"] != "default" {
		t.Fatalf("sources = %v", r.Sources[Reviewer])
	}
}

func TestResolveFileHarnessSwitchDropsWeakerOptions(t *testing.T) {
	user := load(t, "[reviewer]\nmodel = \"gpt-5.5\"\neffort = \"high\"\n")
	repo := load(t, "[reviewer]\nharness = \"claude\"\neffort = \"low\"\n")
	r, err := Resolve([]*File{user, repo}, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Reviewer, Worker{Harness: Claude, Effort: "low"}) {
		t.Fatalf("reviewer = %+v", r.Reviewer)
	}
}

func TestResolveApplierFlagToCodexDropsPermissionMode(t *testing.T) {
	user := load(t, "[applier]\npermission_mode = \"acceptEdits\"\n")
	r, err := Resolve([]*File{user}, Flags{Applier: "codex:gpt-5.5"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Applier, Worker{Harness: Codex, Model: "gpt-5.5", GenerationTimeout: 900}) {
		t.Fatalf("applier = %+v", r.Applier)
	}
	if _, ok := r.Sources[Applier]["permission_mode"]; ok {
		t.Fatal("codex applier must not list permission_mode")
	}
}

func TestResolvePermissionModeOnCodexFromAnotherLayer(t *testing.T) {
	user := load(t, "[applier]\nharness = \"codex\"\n")
	repo := load(t, "[applier]\npermission_mode = \"auto\"\n")
	_, err := Resolve([]*File{user, repo}, Flags{})
	if err == nil || !strings.Contains(err.Error(), repo.Path) || !strings.Contains(err.Error(), "applier.permission_mode") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveWorktreeFromFile(t *testing.T) {
	user := load(t, "[applier]\nworktree = true\n")
	r, err := Resolve([]*File{user}, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Applier.Worktree || r.Sources[Applier]["worktree"] != user.Path {
		t.Fatalf("applier = %+v, sources = %v", r.Applier, r.Sources[Applier])
	}
	if r.Reviewer.Worktree {
		t.Fatal("reviewer must not get worktree")
	}
}

func TestResolveWorktreeFlag(t *testing.T) {
	user := load(t, "[applier]\nworktree = true\n")
	off, on := false, true
	r, err := Resolve([]*File{user}, Flags{Worktree: &off})
	if err != nil {
		t.Fatal(err)
	}
	if r.Applier.Worktree || r.Sources[Applier]["worktree"] != SourceFlag {
		t.Fatalf("--no-worktree: %+v %v", r.Applier, r.Sources[Applier])
	}
	r, err = Resolve(nil, Flags{Worktree: &on})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Applier.Worktree || r.Sources[Applier]["worktree"] != SourceFlag {
		t.Fatalf("--worktree: %+v %v", r.Applier, r.Sources[Applier])
	}
}

func TestResolveHarnessSwitchKeepsWorktree(t *testing.T) {
	user := load(t, "[applier]\nharness = \"claude\"\nworktree = true\nmodel = \"m\"\n")
	r, err := Resolve([]*File{user}, Flags{Applier: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Applier, Worker{Harness: Codex, Worktree: true, GenerationTimeout: 900}) {
		t.Fatalf("applier = %+v", r.Applier)
	}
	if r.Sources[Applier]["worktree"] != user.Path || r.Sources[Applier]["model"] != "default" {
		t.Fatalf("sources = %v", r.Sources[Applier])
	}
	// a later layer switching the harness keeps it as well
	repo := load(t, "[applier]\nharness = \"codex\"\n")
	r, err = Resolve([]*File{user, repo}, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Applier.Worktree || r.Sources[Applier]["worktree"] != user.Path {
		t.Fatalf("applier = %+v, sources = %v", r.Applier, r.Sources[Applier])
	}
}

func TestParseFlag(t *testing.T) {
	ok := map[string][3]string{
		"claude":                 {Claude, "", ""},
		"codex:gpt-5.5":          {Codex, "", "gpt-5.5"},
		"claude:claude-opus-5-5": {Claude, "", "claude-opus-5-5"},
		"claude@ollama:inkling-2-mini:26b-a5b-nvfp4": {Claude, "ollama", "inkling-2-mini:26b-a5b-nvfp4"},
		"codex@ollama:m": {Codex, "ollama", "m"},
		"claude@ollama":  {Claude, "ollama", ""},
		"claude:sonnet":  {Claude, "", "sonnet"},
		"claude:a@b":     {Claude, "", "a@b"},
	}
	for in, want := range ok {
		h, p, m, err := ParseFlag(Applier, in)
		if err != nil || h != want[0] || p != want[1] || m != want[2] {
			t.Errorf("%q: %q %q %q %v", in, h, p, m, err)
		}
	}
	for _, in := range []string{"gemini", "claude:", "", ":x", "codex:a\nb", "claude@:m", "claude@lmstudio:m", "claude@ollama:", "@ollama:m", "claude@ollama@x:m"} {
		_, _, _, err := ParseFlag(Applier, in)
		if err == nil || !strings.Contains(err.Error(), "--applier") || !strings.Contains(err.Error(), "claude") || !strings.Contains(err.Error(), "ollama") {
			t.Errorf("%q: err = %v", in, err)
		}
	}
	if _, err := Resolve(nil, Flags{Reviewer: "gemini"}); err == nil || !strings.Contains(err.Error(), "--reviewer") {
		t.Fatalf("Resolve bad flag: %v", err)
	}
}

func TestSame(t *testing.T) {
	if !Same(Worker{Harness: Claude}, Worker{Harness: Claude}) {
		t.Error("unset models count as same")
	}
	if Same(Worker{Harness: Claude, Model: "a"}, Worker{Harness: Claude, Model: "b"}) {
		t.Error("different models")
	}
	if Same(Worker{Harness: Claude}, Worker{Harness: Codex}) {
		t.Error("different harnesses")
	}
}

func TestPaths(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if got := UserFile(get, "/home/u"); got != "/home/u/.config/agk/config.toml" {
		t.Errorf("default user file = %q", got)
	}
	env["XDG_CONFIG_HOME"] = "/x"
	if got := UserFile(get, "/home/u"); got != "/x/agk/config.toml" {
		t.Errorf("XDG user file = %q", got)
	}
	env["XDG_CONFIG_HOME"] = "rel" // relative XDG is ignored per the XDG spec
	if got := UserFile(get, "/home/u"); got != "/home/u/.config/agk/config.toml" {
		t.Errorf("relative XDG user file = %q", got)
	}
	if got := RepoFile("/repo"); got != filepath.Join("/repo", ".agk.toml") {
		t.Errorf("repo file = %q", got)
	}
}

func TestResolveProviderFromFile(t *testing.T) {
	user := load(t, "[applier]\nharness = \"claude\"\nprovider = \"ollama\"\nmodel = \"inkling-2-mini\"\n")
	r, err := Resolve([]*File{user}, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	want := Worker{Harness: Claude, Provider: "ollama", Model: "inkling-2-mini", PermissionMode: "acceptEdits", GenerationTimeout: 900}
	if !reflect.DeepEqual(r.Applier, want) {
		t.Fatalf("applier = %+v", r.Applier)
	}
	src := r.Sources[Applier]
	if src["provider"] != user.Path || src["model"] != user.Path || src["permission_mode"] != "default" || src["sandbox_domains"] != "default" {
		t.Fatalf("sources = %v", src)
	}
	if r.Sources[Reviewer]["provider"] != "default" {
		t.Fatalf("reviewer sources = %v", r.Sources[Reviewer])
	}
	if _, ok := r.Sources[Reviewer]["sandbox_domains"]; ok {
		t.Fatal("reviewer has no sandbox_domains")
	}
}

func TestResolveProviderFlag(t *testing.T) {
	r, err := Resolve(nil, Flags{Applier: "claude@ollama:inkling-2-mini:26b-a5b-nvfp4"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Applier.Provider != "ollama" || r.Applier.Model != "inkling-2-mini:26b-a5b-nvfp4" || r.Applier.PermissionMode != "acceptEdits" {
		t.Fatalf("applier = %+v", r.Applier)
	}
	for _, k := range []string{"harness", "provider", "model"} {
		if r.Sources[Applier][k] != SourceFlag {
			t.Errorf("%s source = %q", k, r.Sources[Applier][k])
		}
	}
	if r.Sources[Applier]["permission_mode"] != "default" {
		t.Errorf("permission_mode source = %q", r.Sources[Applier]["permission_mode"])
	}
}

func TestResolveProviderSwitchDropsForeignOptions(t *testing.T) {
	user := load(t, "[applier]\nharness = \"claude\"\nmodel = \"sonnet\"\neffort = \"high\"\npermission_mode = \"auto\"\nextra_args = [\"--x\"]\nworktree = true\n")
	r, err := Resolve([]*File{user}, Flags{Applier: "claude@ollama:inkling-2-mini"})
	if err != nil {
		t.Fatal(err)
	}
	want := Worker{Harness: Claude, Provider: "ollama", Model: "inkling-2-mini", PermissionMode: "acceptEdits", Worktree: true, GenerationTimeout: 900}
	if !reflect.DeepEqual(r.Applier, want) {
		t.Fatalf("applier = %+v", r.Applier)
	}
	src := r.Sources[Applier]
	if src["effort"] != "default" || src["extra_args"] != "default" || src["permission_mode"] != "default" || src["worktree"] != user.Path {
		t.Fatalf("sources = %v", src)
	}
}

func TestResolveFlagWithoutProviderLeavesProvider(t *testing.T) {
	user := load(t, "[applier]\nharness = \"claude\"\nprovider = \"ollama\"\nmodel = \"inkling-2-mini\"\nsandbox_domains = [\"x.example\"]\n")
	r, err := Resolve([]*File{user}, Flags{Applier: "claude:sonnet"})
	if err != nil {
		t.Fatal(err)
	}
	want := Worker{Harness: Claude, Model: "sonnet", PermissionMode: "auto", GenerationTimeout: 900}
	if !reflect.DeepEqual(r.Applier, want) {
		t.Fatalf("applier = %+v", r.Applier)
	}
	src := r.Sources[Applier]
	if src["provider"] != SourceFlag || src["sandbox_domains"] != "default" || src["permission_mode"] != "default" {
		t.Fatalf("sources = %v", src)
	}
}

func TestResolveSameProviderFlagKeepsFileOptions(t *testing.T) {
	user := load(t, "[applier]\nharness = \"claude\"\nprovider = \"ollama\"\nmodel = \"a\"\neffort = \"low\"\nsandbox_domains = [\"x.example\"]\n")
	r, err := Resolve([]*File{user}, Flags{Applier: "claude@ollama:b"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Applier.Model != "b" || r.Applier.Effort != "low" || len(r.Applier.SandboxDomains) != 1 {
		t.Fatalf("applier = %+v", r.Applier)
	}
}

func TestResolveProviderLayerSwitchDropsWeakerOptions(t *testing.T) {
	user := load(t, "[reviewer]\nmodel = \"gpt-5.5\"\neffort = \"high\"\n")
	repo := load(t, "[reviewer]\nprovider = \"ollama\"\nmodel = \"qwen\"\n")
	r, err := Resolve([]*File{user, repo}, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Reviewer, Worker{Harness: Codex, Provider: "ollama", Model: "qwen"}) {
		t.Fatalf("reviewer = %+v", r.Reviewer)
	}
	if r.Sources[Reviewer]["provider"] != repo.Path || r.Sources[Reviewer]["effort"] != "default" {
		t.Fatalf("sources = %v", r.Sources[Reviewer])
	}
}

func TestResolveSandboxDomains(t *testing.T) {
	user := load(t, "[applier]\nprovider = \"ollama\"\nmodel = \"m\"\nsandbox_domains = [\"goproxy.corp.example\"]\n")
	r, err := Resolve([]*File{user}, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Applier.SandboxDomains, []string{"goproxy.corp.example"}) || r.Sources[Applier]["sandbox_domains"] != user.Path {
		t.Fatalf("applier = %+v, sources = %v", r.Applier, r.Sources[Applier])
	}
}

func TestResolveProviderErrors(t *testing.T) {
	cases := map[string]struct {
		files []string
		flags Flags
		want  []string
	}{
		"provider without model":          {[]string{"[applier]\nprovider = \"ollama\"\n"}, Flags{}, []string{"applier.model", "ollama"}},
		"reviewer provider without model": {[]string{"[reviewer]\nprovider = \"ollama\"\n"}, Flags{}, []string{"reviewer.model", "ollama"}},
		"flag provider without model":     {nil, Flags{Applier: "claude@ollama"}, []string{"applier.model", "ollama", "flag"}},
		"auto on ollama":                  {[]string{"[applier]\nprovider = \"ollama\"\nmodel = \"m\"\npermission_mode = \"auto\"\n"}, Flags{}, []string{"applier.permission_mode", "auto"}},
		"domains on codex ollama":         {[]string{"[applier]\nharness = \"codex\"\nprovider = \"ollama\"\nmodel = \"m\"\nsandbox_domains = [\"x.example\"]\n"}, Flags{}, []string{"applier.sandbox_domains"}},
		"domains without provider":        {[]string{"[applier]\nsandbox_domains = [\"x.example\"]\n"}, Flags{}, []string{"applier.sandbox_domains"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var files []*File
			for _, b := range tc.files {
				files = append(files, load(t, b))
			}
			_, err := Resolve(files, tc.flags)
			if err == nil {
				t.Fatal("want error")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
			for _, f := range files {
				if !strings.Contains(err.Error(), f.Path) {
					t.Errorf("error %q lacks the source %q", err, f.Path)
				}
			}
		})
	}
}

func TestResolveAutoOnOllamaFromFlagProviderNamesFile(t *testing.T) {
	user := load(t, "[applier]\npermission_mode = \"auto\"\n")
	// the flag switches the provider, which drops the file's permission_mode
	if _, err := Resolve([]*File{user}, Flags{Applier: "claude@ollama:m"}); err != nil {
		t.Fatal(err)
	}
	// a later layer that sets auto after the provider is an error naming that layer
	user = load(t, "[applier]\nprovider = \"ollama\"\nmodel = \"m\"\n")
	repo := load(t, "[applier]\npermission_mode = \"auto\"\n")
	_, err := Resolve([]*File{user, repo}, Flags{})
	if err == nil || !strings.Contains(err.Error(), repo.Path) || !strings.Contains(err.Error(), "applier.permission_mode") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveOtherPermissionModesOnOllama(t *testing.T) {
	user := load(t, "[applier]\nprovider = \"ollama\"\nmodel = \"m\"\npermission_mode = \"bypassPermissions\"\n")
	r, err := Resolve([]*File{user}, Flags{})
	if err != nil || r.Applier.PermissionMode != "bypassPermissions" {
		t.Fatalf("%+v, %v", r.Applier, err)
	}
}

func TestCodexApplierOnOllamaHasNoPermissionMode(t *testing.T) {
	r, err := Resolve(nil, Flags{Applier: "codex@ollama:m"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Applier.PermissionMode != "" {
		t.Fatalf("applier = %+v", r.Applier)
	}
	if _, ok := r.Sources[Applier]["permission_mode"]; ok {
		t.Fatal("codex applier must not list permission_mode")
	}
}

func TestSameProvider(t *testing.T) {
	cases := []struct {
		name string
		a, b Worker
		want bool
	}{
		{"same harness provider model", Worker{Harness: Claude, Provider: "ollama", Model: "m"}, Worker{Harness: Claude, Provider: "ollama", Model: "m"}, true},
		{"same model behind two harnesses", Worker{Harness: Claude, Provider: "ollama", Model: "inkling-2-mini"}, Worker{Harness: Codex, Provider: "ollama", Model: "inkling-2-mini"}, true},
		{"different providers", Worker{Harness: Claude, Provider: "ollama", Model: "inkling-2-mini"}, Worker{Harness: Codex}, false},
		{"provider vs native same harness", Worker{Harness: Claude, Provider: "ollama", Model: "m"}, Worker{Harness: Claude, Model: "m"}, false},
		{"different models on ollama", Worker{Harness: Claude, Provider: "ollama", Model: "a"}, Worker{Harness: Codex, Provider: "ollama", Model: "b"}, false},
		{"native claude vs native codex", Worker{Harness: Claude}, Worker{Harness: Codex}, false},
	}
	for _, tc := range cases {
		if got := Same(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: Same = %v", tc.name, got)
		}
	}
}

func TestOllamaEndpoint(t *testing.T) {
	cases := map[string]string{
		"":             "http://localhost:11434",
		"gpu-box":      "http://gpu-box:11434",
		"gpu-box:9999": "http://gpu-box:9999",
		"http://h:1/":  "http://h:1",
		"https://h":    "https://h:11434",
		"0.0.0.0":      "http://0.0.0.0:11434",
		"[::1]":        "http://[::1]:11434",
		"[::1]:8080":   "http://[::1]:8080",
		"http://h:1//": "http://h:1",
		"  gpu-box  ":  "http://gpu-box:11434",
	}
	for in, want := range cases {
		if got := OllamaEndpoint(in); got != want {
			t.Errorf("OllamaEndpoint(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWorkerJSONPinsProviderAndEndpoint(t *testing.T) {
	b, err := json.Marshal(Worker{Harness: Claude, Provider: Ollama, Model: "m", Endpoint: "http://h:1", SandboxDomains: []string{"x.example"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"provider":"ollama"`, `"endpoint":"http://h:1"`, `"sandbox_domains":["x.example"]`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%s lacks %s", b, want)
		}
	}
	// an old run directory has none of them: no provider
	var old Worker
	if err := json.Unmarshal([]byte(`{"harness":"claude","model":"m","worktree":false}`), &old); err != nil || old.Provider != "" || old.Endpoint != "" {
		t.Fatalf("old = %+v, %v", old, err)
	}
	b, _ = json.Marshal(Worker{Harness: Codex})
	if strings.Contains(string(b), "provider") || strings.Contains(string(b), "endpoint") || strings.Contains(string(b), "sandbox") {
		t.Fatalf("native worker JSON = %s", b)
	}
}
