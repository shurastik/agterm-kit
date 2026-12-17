package config

import (
	"testing"
)

func TestGenerationTimeoutDefault(t *testing.T) {
	d, err := Resolve(nil, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if d.Applier.GenerationTimeout != 900 || d.Sources[Applier]["generation_timeout"] != SourceDefault {
		t.Errorf("default: %d from %q", d.Applier.GenerationTimeout, d.Sources[Applier]["generation_timeout"])
	}
	if _, ok := d.Sources[Reviewer]["generation_timeout"]; ok {
		t.Error("the reviewer has no generation_timeout")
	}
	if d.Reviewer.GenerationTimeout != 0 {
		t.Errorf("reviewer generation_timeout = %d", d.Reviewer.GenerationTimeout)
	}
}

func TestGenerationTimeoutFromFile(t *testing.T) {
	user := load(t, "[applier]\ngeneration_timeout = 600\n")
	r, err := Resolve([]*File{user}, Flags{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Applier.GenerationTimeout != 600 || r.Sources[Applier]["generation_timeout"] != user.Path {
		t.Errorf("generation_timeout = %d from %q", r.Applier.GenerationTimeout, r.Sources[Applier]["generation_timeout"])
	}
}

func TestGenerationTimeoutRefused(t *testing.T) {
	for _, v := range []string{"0", "-1", `"600"`, "60.5", "true"} {
		wantLoadError(t, "[applier]\ngeneration_timeout = "+v+"\n", "applier.generation_timeout")
	}
	wantLoadError(t, "[reviewer]\ngeneration_timeout = 600\n", "reviewer.generation_timeout")
}

func TestGenerationTimeoutKeptAcrossSwitch(t *testing.T) {
	user := load(t, "[applier]\nharness = \"claude\"\ngeneration_timeout = 1200\n")
	for _, flag := range []string{"", "codex", "claude@ollama:m", "pi@ollama:m"} {
		r, err := Resolve([]*File{user}, Flags{Applier: flag})
		if err != nil {
			t.Fatalf("%q: %v", flag, err)
		}
		if r.Applier.GenerationTimeout != 1200 || r.Sources[Applier]["generation_timeout"] != user.Path {
			t.Errorf("%q: %d from %q", flag, r.Applier.GenerationTimeout, r.Sources[Applier]["generation_timeout"])
		}
	}
}
