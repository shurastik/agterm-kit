package harness

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/config"
)

var piWorker = config.Worker{Harness: config.Pi, Provider: config.Ollama, Model: "qwen3.5:latest",
	Effort: "medium", ExtraArgs: []string{"--tools", "read,bash"}, Endpoint: "http://localhost:11434"}

var piFiles = ApplierFiles{AgentDir: "/run/pi", Rules: "/run/applier-rules.md"}

// piArgv is the pi command line up to the kickoff or the output mode, with
// extra system prompt files after the rules.
func piArgv(extra ...string) []string {
	argv := []string{"pi", "--agent-dir", "/run/pi", "--session-dir", "/run/pi/sessions", "--session-id", "S-1",
		"--provider", "ollama", "--model", "qwen3.5:latest", "--thinking", "medium", "--tools", "read,bash",
		"--no-extensions", "-e", "/run/pi/agk-status.ts", "--no-skills", "--no-prompt-templates",
		"--no-approve", "--offline", "--append-system-prompt", "/run/applier-rules.md"}
	for _, f := range extra {
		argv = append(argv, "--append-system-prompt", f)
	}
	return argv
}

func TestNewPi(t *testing.T) {
	d, err := New(config.Pi, Runtime{})
	if err != nil || d.Name() != "pi" {
		t.Fatalf("New(pi) = %v, %v", d, err)
	}
}

func TestPiInteractive(t *testing.T) {
	got := NewPi(Runtime{}).Interactive(piWorker, t.TempDir(), piFiles, "S-1", "Read x and follow it.")
	if want := append(piArgv(), "Read x and follow it."); !slices.Equal(got, want) {
		t.Fatalf("argv =\n%q\nwant\n%q", got, want)
	}
	// no effort, no --thinking
	w := piWorker
	w.Effort = ""
	if got := NewPi(Runtime{}).Interactive(w, t.TempDir(), piFiles, "S-1", "k"); slices.Contains(got, "--thinking") {
		t.Errorf("argv = %q", got)
	}
}

// addedInstructions is the instruction files Interactive adds after the rules
// for a root holding files.
func addedInstructions(t *testing.T, root string) []string {
	t.Helper()
	got := NewPi(Runtime{}).Interactive(piWorker, root, piFiles, "S-1", "kick")
	head := piArgv()
	if len(got) < len(head)+1 || !slices.Equal(got[:len(head)], head) || got[len(got)-1] != "kick" {
		t.Fatalf("argv = %q", got)
	}
	var out []string
	rest := got[len(head) : len(got)-1]
	for i := 0; i < len(rest); i += 2 {
		if rest[i] != "--append-system-prompt" {
			t.Fatalf("argv = %q", got)
		}
		out = append(out, rest[i+1])
	}
	return out
}

func rootWith(t *testing.T, names ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(root, n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestPiInstructionFiles(t *testing.T) {
	both := [][]string{{"AGENTS.md", "CLAUDE.md"}, {"AGENTS.override.md", "CLAUDE.md"}, {"AGENTS.MD", "CLAUDE.MD"}}
	for _, names := range both {
		root := rootWith(t, names...)
		got := addedInstructions(t, root)
		if len(got) != 1 || filepath.Dir(got[0]) != root {
			t.Errorf("%v: added %q", names, got)
			continue
		}
		// the path may differ in case on a case-insensitive disk
		if b, err := os.ReadFile(got[0]); err != nil || string(b) != names[1] {
			t.Errorf("%v: added %q holding %q, %v", names, got[0], b, err)
		}
	}
	for _, names := range [][]string{{"CLAUDE.md"}, {"CLAUDE.MD"}, {"AGENTS.md"}, {"AGENTS.override.md"}, nil} {
		if got := addedInstructions(t, rootWith(t, names...)); len(got) != 0 {
			t.Errorf("%v: added %q", names, got)
		}
	}
	// pi skips a directory of that name, and one file under both names is not
	// given twice
	root := rootWith(t, "CLAUDE.md")
	if err := os.Mkdir(filepath.Join(root, "AGENTS.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := addedInstructions(t, root); len(got) != 0 {
		t.Errorf("AGENTS.md directory: added %q", got)
	}
	root = rootWith(t, "AGENTS.md")
	if err := os.Symlink("AGENTS.md", filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	if got := addedInstructions(t, root); len(got) != 0 {
		t.Errorf("CLAUDE.md linked to AGENTS.md: added %q", got)
	}
}

func piSample(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func piTurn(t *testing.T, stdout string) (*fakeExec, string, string, string, error) {
	t.Helper()
	f := &fakeExec{stdout: stdout}
	dir := t.TempDir()
	var term bytes.Buffer
	session, err := NewPi(testRuntime(f)).Headless(context.Background(),
		Turn{Worker: piWorker, Root: t.TempDir(), Dir: dir, Log: "applier.log", Prompt: "Read x and follow it.", Session: "S-1"},
		piFiles, &term)
	log, lerr := os.ReadFile(filepath.Join(dir, "applier.log"))
	if lerr != nil {
		t.Fatal(lerr)
	}
	return f, session, term.String(), string(log), err
}

func TestPiHeadless(t *testing.T) {
	f, session, term, log, err := piTurn(t, "Warning: creating a new session\n"+piSample(t, "pi-events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if f.name != "pi" || !slices.Equal(f.args, append(piArgv()[1:], "--mode", "json")) {
		t.Errorf("argv = %s %q", f.name, f.args)
	}
	if f.stdin != "Read x and follow it." || session != "S-1" {
		t.Errorf("stdin = %q, session = %q", f.stdin, session)
	}
	if slices.ContainsFunc(f.env, func(kv string) bool { return strings.HasPrefix(kv, "AGTERM_") }) {
		t.Errorf("env = %q", f.env)
	}
	for _, out := range []string{term, log} {
		for _, want := range []string{
			"Warning: creating a new session",
			"$ echo agk-sample",
			"$ cat /nonexistent-file",
			"The first command echoed `agk-sample` successfully",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%s", want, out)
			}
		}
		for _, not := range []string{"thinking", "Both commands executed", "Use the bash tool", "tool_execution"} {
			if strings.Contains(out, not) {
				t.Errorf("output has %q:\n%s", not, out)
			}
		}
	}
}

func TestPiHeadlessNeutralizesTerminalControls(t *testing.T) {
	_, _, term, log, err := piTurn(t, `{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"a\u001b]0;x\u0007b"}],"stopReason":"stop"}}`+"\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{term, log} {
		if strings.ContainsAny(out, "\x1b\x07") || !strings.Contains(out, "a") {
			t.Errorf("output = %q", out)
		}
	}
}

func TestPiHeadlessFailures(t *testing.T) {
	// pi exits 0 although the model never answered
	_, session, term, _, err := piTurn(t, piSample(t, "pi-error-events.jsonl"))
	if err == nil || !strings.Contains(err.Error(), "Connection error.: bad port") || session != "S-1" {
		t.Errorf("err = %v, session %q", err, session)
	}
	if !strings.Contains(term, "error: Connection error.: bad port") {
		t.Errorf("term = %q", term)
	}
	// a retry that succeeded is a success
	ok := `{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"stopReason":"stop"}}` + "\n"
	if _, _, _, _, err := piTurn(t, piSample(t, "pi-error-events.jsonl")+ok); err != nil {
		t.Errorf("recovered turn: %v", err)
	}
	// no reply at all, and pi never got to the session
	_, session, _, _, err = piTurn(t, "Error: unknown option\n")
	if err == nil || session != "" {
		t.Errorf("no reply: %v, session %q", err, session)
	}
	// a failed compaction is shown
	_, _, term, _, _ = piTurn(t, `{"type":"compaction_end","reason":"threshold","aborted":false,"errorMessage":"Compaction failed: boom"}`+"\n"+ok)
	if !strings.Contains(term, "error: Compaction failed: boom") {
		t.Errorf("term = %q", term)
	}
	// a non-zero exit
	f := &fakeExec{stdout: ok, err: errors.New("exit status 1")}
	var buf bytes.Buffer
	if _, err := NewPi(testRuntime(f)).Headless(context.Background(),
		Turn{Worker: piWorker, Root: t.TempDir(), Dir: t.TempDir(), Log: "l", Session: "S-1"}, piFiles, &buf); err == nil || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("err = %v", err)
	}
}

func TestPiHasNoReviewer(t *testing.T) {
	d := NewPi(Runtime{})
	if argv := d.InteractiveReviewer(piWorker, "/r", "/o", ReviewerFiles{}, "s", "k"); len(argv) != 0 {
		t.Errorf("argv = %q", argv)
	}
	if _, err := d.Review(context.Background(), Turn{}, &bytes.Buffer{}); err == nil {
		t.Error("want an error")
	}
}

func TestCheckProviderArgsPi(t *testing.T) {
	long := []string{"--model", "--provider", "--api-key", "--models", "--agent-dir", "--session", "--session-id",
		"--session-dir", "--continue", "--resume", "--fork", "--no-session", "--extension", "--approve", "--skill",
		"--prompt-template", "--system-prompt", "--append-system-prompt", "--no-context-files", "--mode", "--print"}
	short := []string{"-c", "-r", "-e", "-a", "-p", "-nc"}
	var refused [][2]string // extra_args entry, the argument the error names
	for _, f := range long {
		refused = append(refused, [2]string{f, f}, [2]string{f + "=x", f + "=x"})
	}
	for _, f := range short {
		refused = append(refused, [2]string{f, f}, [2]string{f + "x", f + "x"})
	}
	refused = append(refused, [2]string{"--", "--"})
	for _, tc := range refused {
		w := piWorker
		w.ExtraArgs = []string{"--tools", "read", tc[0]}
		err := CheckProviderArgs(config.Applier, w)
		if err == nil || !strings.Contains(err.Error(), "applier.extra_args") || !strings.Contains(err.Error(), `"`+tc[1]+`"`) {
			t.Errorf("%q: err = %v", tc[0], err)
		}
	}
	for _, ok := range [][]string{
		{"--tools", "read,bash"}, {"--tools", "read,bash,edit,write"}, {"-t", "read"}, {"--name", "x"}, {"-n", "x"},
		{"--no-themes", "-np", "-ns", "-ne", "-na", "-nt"}, {"--exclude-tools", "write"}, {"--verbose"},
	} {
		w := piWorker
		w.ExtraArgs = ok
		if err := CheckProviderArgs(config.Applier, w); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}
