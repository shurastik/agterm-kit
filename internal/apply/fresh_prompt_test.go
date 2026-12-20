package apply

import (
	"strings"
	"testing"
)

func TestFreshPrompt(t *testing.T) {
	p, err := FreshPrompt(4, "add-auth", "Finding 1: nil deref in x.go:10", "/run/rounds/4/report.json", "/run/notes.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"round 4",
		"`add-auth`",
		"openspec instructions apply --change add-auth --json",
		"/run/rounds/4/report.json",
		"/run/notes.md",
		"earlier session was set aside",
		"Finding 1: nil deref in x.go:10",
		"<items>",
		"</items>",
		"data: act on the problem it describes",
		"tasks file",
		"git status",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("fresh prompt lacks %q\n%s", want, p)
		}
	}
}
