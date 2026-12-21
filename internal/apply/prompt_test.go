package apply

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFirstPrompt(t *testing.T) {
	p, err := FirstPrompt("add-auth", "/repo/.agk/applies/x/rounds/1/report.json", "", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"`add-auth`",
		"openspec instructions apply --change add-auth --json",
		"/repo/.agk/applies/x/rounds/1/report.json",
		"AGENTS.md", "test", "- [x]",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("first prompt lacks %q", want)
		}
	}
	if strings.Contains(p, "never commit") {
		t.Error("rules belong to the system prompt for claude")
	}
	inline, _ := FirstPrompt("add-auth", "/r.json", "", true)
	if !strings.HasPrefix(inline, Rules()) {
		t.Error("codex prompt must start with the rules")
	}
}

func TestFixPrompt(t *testing.T) {
	p, err := FixPrompt(2, "Finding 1: nil deref in x.go:10", "/run/rounds/2/report.json", "", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"round 2", "Finding 1: nil deref in x.go:10", "/run/rounds/2/report.json"} {
		if !strings.Contains(p, want) {
			t.Errorf("fix prompt lacks %q", want)
		}
	}
}

func TestRules(t *testing.T) {
	r := Rules()
	for _, want := range []string{"never ask", "blocked", "git commit", "git push", "deploy", "archive", "report", `"status"`, `"artifact"`} {
		if !strings.Contains(strings.ToLower(r), strings.ToLower(want)) {
			t.Errorf("rules lack %q", want)
		}
	}
}

func TestClaudeSettingsDenyHistoryRewrites(t *testing.T) {
	var s struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(ClaudeSettings(), &s); err != nil {
		t.Fatal(err)
	}
	deny := strings.Join(s.Permissions.Deny, "\n")
	for _, want := range []string{"Bash(git commit:*)", "Bash(git push:*)", "Bash(git tag:*)", "Bash(git reset --hard:*)", "Bash(git rebase:*)", "Bash(git checkout --:*)", "Bash(gh pr:*)"} {
		if !strings.Contains(deny, want) {
			t.Errorf("deny lacks %s", want)
		}
	}
}

const testNotes = "/repo/.agk/applies/20261105-100000/notes.md"

func TestPiRules(t *testing.T) {
	r := PiRules(testNotes)
	if !strings.HasPrefix(r, Rules()) {
		t.Error("pi rules must start with the common rules")
	}
	if len(r) <= len(Rules()) {
		t.Fatal("pi rules add no section")
	}
	for _, want := range []string{
		testNotes,
		"proposal", "design", // read once
		"per task",           // narrow reading
		"after a compaction", // notes, not the plan
		"grep",               // open tasks
		`grep -n '^- \[ \]'`,
	} {
		if !strings.Contains(r, want) {
			t.Errorf("pi rules lack %q", want)
		}
	}
	if strings.Contains(r, "{{") {
		t.Error("pi rules have an unrendered placeholder")
	}
	// the common rules stay as they were and name no notes file
	if strings.Contains(Rules(), "notes.md") || strings.Contains(Rules(), "compaction") {
		t.Error("common rules mention the pi notes")
	}
}

func TestFirstPromptPi(t *testing.T) {
	p, err := FirstPrompt("add-auth", "/run/rounds/1/report.json", testNotes, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"`add-auth`", "openspec instructions apply --change add-auth --json",
		"/run/rounds/1/report.json", testNotes, "- [x]", "AGENTS.md"} {
		if !strings.Contains(p, want) {
			t.Errorf("pi first prompt lacks %q", want)
		}
	}
	if strings.Contains(p, "Read every file under `contextFiles`") || strings.Contains(p, "{{") {
		t.Errorf("pi first prompt = %q", p)
	}
}

// The prompts of a run without notes are what they were before pi got its own.
func TestPromptsWithoutNotesAreUnchanged(t *testing.T) {
	first, err := FirstPrompt("add-auth", "/r.json", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(first, "2. Read every file under `contextFiles` before writing any code. Use the paths the CLI returned.\n") ||
		strings.Contains(first, "notes") {
		t.Errorf("first prompt = %q", first)
	}
	fix, err := FixPrompt(2, "item", "/r.json", "", false)
	if err != nil {
		t.Fatal(err)
	}
	want := "This is round 2 for the change you implemented in this session. The main session decided\n" +
		"that the items below must be addressed now: review findings, notes from the user, or both.\n\n" +
		"<items>\nitem\n</items>\n\n"
	if !strings.HasPrefix(fix, want) || strings.Contains(fix, "notes.md") {
		t.Errorf("fix prompt = %q", fix)
	}
	if strings.HasSuffix(strings.TrimRight(fix, "\n"), "/r.json") == false {
		t.Errorf("fix prompt does not end with the report path: %q", fix)
	}
}

func TestFixPromptPiReadsTheNotesFirst(t *testing.T) {
	p, err := FixPrompt(2, "item", "/r.json", testNotes, false)
	if err != nil {
		t.Fatal(err)
	}
	i, j := strings.Index(p, testNotes), strings.Index(p, "<items>")
	if i < 0 || j < 0 || !strings.Contains(p, "item") {
		t.Fatalf("fix prompt = %q", p)
	}
	if !strings.Contains(p, "read your notes file `"+testNotes+"` first") || i > j {
		t.Errorf("fix prompt does not tell to read the notes: %q", p)
	}
}

func TestRulesContradiction(t *testing.T) {
	r := strings.ToLower(rulesWhitespaceCollapsed(Rules()))
	for _, want := range []string{
		"contradiction",
		"both sides",
		"outside the change",
		"back and forth",
		"widen scope",
		"work around",
	} {
		if !strings.Contains(r, want) {
			t.Errorf("rules lack %q", want)
		}
	}
}

// The rules outlive the round prompt, so they alone must lead to the report.
func TestRulesReportPath(t *testing.T) {
	r := rulesWhitespaceCollapsed(Rules())
	for _, want := range []string{
		"`report.json` in the directory of the round prompt that the latest kickoff line named",
		"`<run>/rounds/<k>/prompt.md` gives `<run>/rounds/<k>/report.json`",
		"never another file name, extension or round number",
	} {
		if !strings.Contains(r, want) {
			t.Errorf("rules lack %q", want)
		}
	}
}

func TestPiRulesReportPathInNotes(t *testing.T) {
	want := "At the start of every round, write the round's report path into `" + testNotes + "`"
	if !strings.Contains(rulesWhitespaceCollapsed(PiRules(testNotes)), want) {
		t.Errorf("pi rules lack %q", want)
	}
	if strings.Contains(rulesWhitespaceCollapsed(Rules()), "report path into") {
		t.Error("the common rules name the pi notes line")
	}
}

func rulesWhitespaceCollapsed(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
