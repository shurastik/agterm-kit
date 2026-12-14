package config

import (
	"strconv"
	"strings"
	"testing"
)

// wantResolveError resolves bodies and flags and checks that the error names
// every one of want.
func wantResolveError(t *testing.T, bodies []string, flags Flags, want ...string) {
	t.Helper()
	var files []*File
	for _, b := range bodies {
		files = append(files, load(t, b))
	}
	_, err := Resolve(files, flags)
	if err == nil {
		t.Fatal("want error")
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q lacks %q", err, w)
		}
	}
}

func wantLoadError(t *testing.T, body string, want ...string) {
	t.Helper()
	p := writeFile(t, body)
	_, err := LoadFile(p)
	if err == nil {
		t.Fatalf("%q: want error", body)
	}
	for _, w := range append(want, p) {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("%q: error %q lacks %q", body, err, w)
		}
	}
}

func TestResolvePiApplier(t *testing.T) {
	f := load(t, "[applier]\nharness = \"pi\"\nprovider = \"ollama\"\nmodel = \"m\"\neffort = \"medium\"\n")
	for name, r := range map[string]struct {
		files []*File
		flags Flags
	}{
		"file": {[]*File{f}, Flags{}},
		"flag": {nil, Flags{Applier: "pi@ollama:m"}},
	} {
		got, err := Resolve(r.files, r.flags)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if a := got.Applier; a.Harness != Pi || a.Provider != Ollama || a.Model != "m" || a.PermissionMode != "" {
			t.Errorf("%s: applier = %+v", name, a)
		}
		if _, ok := got.Sources[Applier]["permission_mode"]; ok {
			t.Errorf("%s: a pi applier has no permission_mode", name)
		}
	}
}

func TestPiReviewerRefused(t *testing.T) {
	wantLoadError(t, "[reviewer]\nharness = \"pi\"\n", "reviewer.harness", "applier")
	wantResolveError(t, nil, Flags{Reviewer: "pi@ollama:m"}, "--reviewer", "reviewer", "applier only")
	if _, _, _, err := ParseFlag(Reviewer, "pi@ollama:m"); err == nil || !strings.Contains(err.Error(), "--reviewer") {
		t.Errorf("ParseFlag = %v", err)
	}
	if _, _, _, err := ParseFlag(Applier, "pi@ollama:m"); err != nil {
		t.Errorf("ParseFlag applier = %v", err)
	}
	// An unknown reviewer harness does not offer pi.
	_, _, _, err := ParseFlag(Reviewer, "gemini")
	if err == nil || strings.Contains(err.Error(), "or pi") {
		t.Errorf("err = %v", err)
	}
}

func TestPiApplierNeedsOllama(t *testing.T) {
	wantResolveError(t, nil, Flags{Applier: "pi:m"}, "flag", "applier", "pi applier needs provider \"ollama\"")
	wantResolveError(t, nil, Flags{Applier: "pi"}, "applier", "ollama")
	f := load(t, "[applier]\nharness = \"pi\"\nmodel = \"m\"\n")
	_, err := Resolve([]*File{f}, Flags{})
	if err == nil || !strings.Contains(err.Error(), f.Path) || !strings.Contains(err.Error(), "applier") || !strings.Contains(err.Error(), "ollama") {
		t.Fatalf("err = %v", err)
	}
}

func TestPiApplierHasNoPermissionMode(t *testing.T) {
	wantLoadError(t, "[applier]\nharness = \"pi\"\npermission_mode = \"auto\"\n", "applier.permission_mode")
	wantResolveError(t, []string{"[applier]\nharness = \"pi\"\nprovider = \"ollama\"\nmodel = \"m\"\n", "[applier]\npermission_mode = \"auto\"\n"}, Flags{}, "applier.permission_mode")
}

func TestMaxContextParsed(t *testing.T) {
	f := load(t, "[applier]\nharness = \"codex\"\nmax_context = 60000\n\n[reviewer]\nmax_context = 100000\n")
	r, err := Resolve([]*File{f}, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Applier.MaxContext != 60000 || r.Reviewer.MaxContext != 100000 {
		t.Fatalf("max_context = %d, %d", r.Applier.MaxContext, r.Reviewer.MaxContext)
	}
	for _, role := range []string{Applier, Reviewer} {
		if r.Sources[role]["max_context"] != f.Path {
			t.Errorf("%s source = %q", role, r.Sources[role]["max_context"])
		}
	}
	d, err := Resolve(nil, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{Applier, Reviewer} {
		if d.Sources[role]["max_context"] != SourceDefault {
			t.Errorf("%s default source = %q", role, d.Sources[role]["max_context"])
		}
	}
	if d.Applier.MaxContext != 0 || d.Reviewer.MaxContext != 0 {
		t.Error("max_context has no default")
	}
}

func TestMaxContextMustBeAPositiveWholeNumber(t *testing.T) {
	for _, role := range []string{Applier, Reviewer} {
		for _, v := range []string{`"60k"`, "0", "-1", "60000.5", "true"} {
			wantLoadError(t, "["+role+"]\nmax_context = "+v+"\n", role+".max_context")
		}
	}
}

func TestMaxContextMinimum(t *testing.T) {
	below := func(harness, v string, want ...string) {
		t.Helper()
		body := "[applier]\nharness = \"" + harness + "\"\nmax_context = " + v + "\n"
		if harness == Pi {
			body += "provider = \"ollama\"\nmodel = \"m\"\n"
		}
		f := load(t, body)
		_, err := Resolve([]*File{f}, Flags{})
		if err == nil {
			t.Fatalf("%s %s: want error", harness, v)
		}
		for _, w := range append(want, f.Path, "applier.max_context", harness) {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s %s: error %q lacks %q", harness, v, err, w)
			}
		}
	}
	below(Codex, "8000", "32768")
	below(Codex, "32767", "32768")
	below(Pi, "32767", "32768")
	// claude: the larger of 32768 and Claude Code's own minimum.
	below(Claude, "8000", "32768", "100000")
	below(Claude, "60000", "100000")
	below(Claude, strconv.Itoa(ClaudeMinContext-1), "100000")

	for harness, v := range map[string]int64{Codex: 32768, Claude: 100000} {
		f := load(t, "[reviewer]\nharness = \""+harness+"\"\nmax_context = "+strconv.FormatInt(v, 10)+"\n")
		if _, err := Resolve([]*File{f}, Flags{}); err != nil {
			t.Errorf("%s at %d: %v", harness, v, err)
		}
	}
	if _, err := Resolve([]*File{load(t, "[applier]\nharness = \"pi\"\nprovider = \"ollama\"\nmodel = \"m\"\nmax_context = 32768\n")}, Flags{}); err != nil {
		t.Errorf("pi at 32768: %v", err)
	}
	// The reviewer is named too.
	wantResolveError(t, []string{"[reviewer]\nmax_context = 8000\n"}, Flags{}, "reviewer.max_context", "codex", "32768")
}

func TestMaxContextDroppedBySwitch(t *testing.T) {
	user := load(t, "[applier]\nharness = \"claude\"\nmax_context = 120000\n")
	for name, flag := range map[string]string{"harness": "codex", "provider": "claude@ollama:m", "both": "pi@ollama:m"} {
		r, err := Resolve([]*File{user}, Flags{Applier: flag})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r.Applier.MaxContext != 0 || r.Sources[Applier]["max_context"] != SourceDefault {
			t.Errorf("%s: max_context = %d from %q", name, r.Applier.MaxContext, r.Sources[Applier]["max_context"])
		}
	}
	// A value too small for the weaker layer's harness is not checked once
	// that layer's harness is switched away.
	small := load(t, "[applier]\nmax_context = 60000\n")
	if _, err := Resolve([]*File{small}, Flags{Applier: "pi@ollama:m"}); err != nil {
		t.Fatal(err)
	}
	// The same identity keeps it.
	r, err := Resolve([]*File{user}, Flags{Applier: "claude:sonnet"})
	if err != nil || r.Applier.MaxContext != 120000 {
		t.Fatalf("same identity: %+v, %v", r.Applier, err)
	}
}

func TestUnsandboxed(t *testing.T) {
	d, err := Resolve(nil, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if d.Applier.Unsandboxed || d.Sources[Applier]["unsandboxed"] != SourceDefault {
		t.Errorf("default: %v from %q", d.Applier.Unsandboxed, d.Sources[Applier]["unsandboxed"])
	}
	if _, ok := d.Sources[Reviewer]["unsandboxed"]; ok {
		t.Error("the reviewer has no unsandboxed")
	}
	user := load(t, "[applier]\nharness = \"claude\"\nunsandboxed = true\n")
	for _, flag := range []string{"", "codex", "claude@ollama:m", "pi@ollama:m"} {
		r, err := Resolve([]*File{user}, Flags{Applier: flag})
		if err != nil {
			t.Fatalf("%q: %v", flag, err)
		}
		if !r.Applier.Unsandboxed || r.Sources[Applier]["unsandboxed"] != user.Path {
			t.Errorf("%q: %v from %q", flag, r.Applier.Unsandboxed, r.Sources[Applier]["unsandboxed"])
		}
	}
	wantLoadError(t, "[reviewer]\nunsandboxed = true\n", "reviewer.unsandboxed")
	wantLoadError(t, "[reviewer]\nunsandboxed = false\n", "reviewer.unsandboxed")
	wantLoadError(t, "[applier]\nunsandboxed = \"yes\"\n", "applier.unsandboxed")
}
