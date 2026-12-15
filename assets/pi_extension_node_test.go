package assets

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// extensionHarness runs the pi extension (agk-status.ts next to it) against a
// stub ExtensionAPI. Its argument is a JSON scenario: whether
// AGTERM_SESSION_ID is set, the exec answers of the compaction hook in order
// ({"stdout": "..."} or {"throw": true}) and the events to deliver. It prints
// the exec calls, the number of ctx.abort() calls and the errors thrown out of
// a handler.
const extensionHarness = `
const scenario = JSON.parse(process.argv[2]);
if (scenario.agterm) process.env.AGTERM_SESSION_ID = "S-1";
else delete process.env.AGTERM_SESSION_ID;
const handlers = {};
const execs = [];
const errors = [];
let aborts = 0;
const answers = scenario.answers.slice();
const pi = {
  on(event, handler) { (handlers[event] ||= []).push(handler); },
  async exec(command, args, options) {
    execs.push({ command, args });
    if (args[0] === "review") return { stdout: "", stderr: "", code: 0, killed: false, truncated: false };
    const a = answers.shift() || { stdout: "" };
    if (a.throw) throw new Error("spawn failed");
    return { stdout: a.stdout, stderr: "", code: 0, killed: false, truncated: false };
  },
};
const ctx = { abort() { aborts++; } };
const ext = (await import("./agk-status.ts")).default;
ext(pi);
for (const step of scenario.steps) {
  let event;
  switch (step.on) {
    case "input": event = { type: "input", text: step.text, source: "interactive" }; break;
    case "session_compact":
      event = { type: "session_compact", compactionEntry: { type: "compaction", summary: step.summary },
        fromExtension: false, reason: "threshold", willRetry: false };
      break;
    default: event = { type: step.on };
  }
  for (const h of handlers[step.on] || []) {
    try {
      const r = await h(event, ctx);
      if (step.on === "input" && r !== undefined) errors.push("input handler returned " + JSON.stringify(r));
    } catch (e) {
      errors.push(String(e));
    }
  }
}
process.stdout.write(JSON.stringify({ execs, aborts, errors }));
`

type extStep struct {
	On      string `json:"on"`
	Text    string `json:"text,omitempty"`
	Summary string `json:"summary,omitempty"`
}

type extAnswer struct {
	Stdout string `json:"stdout,omitempty"`
	Throw  bool   `json:"throw,omitempty"`
}

type extScenario struct {
	Agterm  bool        `json:"agterm"`
	Answers []extAnswer `json:"answers"`
	Steps   []extStep   `json:"steps"`
}

type extExec struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

type extResult struct {
	Execs  []extExec `json:"execs"`
	Aborts int       `json:"aborts"`
	Errors []string  `json:"errors"`
}

const (
	extAgk = "/opt/agk bin/agk"
	extRun = "/repo/.agk/applies/20261215-181757"
)

func runExtension(t *testing.T, s extScenario) extResult {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH")
	}
	dir := t.TempDir()
	files := map[string]string{
		"agk-status.ts": PiStatusExtension(extAgk, extRun),
		"package.json":  `{"type":"module"}`,
		"harness.mjs":   extensionHarness,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	arg, _ := json.Marshal(s)
	cmd := exec.Command(node, "harness.mjs", string(arg))
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NODE_NO_WARNINGS=1")
	out, err := cmd.Output()
	if err != nil {
		stderr := ""
		if ee, ok := err.(*exec.ExitError); ok {
			stderr = string(ee.Stderr)
		}
		t.Fatalf("node: %v\n%s\n%s", err, out, stderr)
	}
	var r extResult
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("harness output %q: %v", out, err)
	}
	if len(r.Errors) != 0 {
		t.Errorf("handlers threw: %q", r.Errors)
	}
	return r
}

func kickoffLine(k string) string {
	return "Read " + extRun + "/rounds/" + k + "/prompt.md and follow it."
}

func hookCall(turns, chars, kickoff string) extExec {
	return extExec{Command: extAgk, Args: []string{"apply", "hook", "compaction", extRun, turns, chars, kickoff}}
}

func steps(on string, n int) []extStep {
	out := make([]extStep, n)
	for i := range out {
		out[i] = extStep{On: on}
	}
	return out
}

func TestPiExtensionReportsCompactions(t *testing.T) {
	k2 := kickoffLine("2")
	var s extScenario
	s.Answers = []extAnswer{{}, {}, {}}
	s.Steps = append(s.Steps, extStep{On: "agent_start"}, extStep{On: "input", Text: kickoffLine("1")}, extStep{On: "input", Text: k2})
	s.Steps = append(s.Steps, steps("turn_end", 3)...)
	s.Steps = append(s.Steps, extStep{On: "session_compact", Summary: "123456789012"})
	s.Steps = append(s.Steps, steps("turn_end", 2)...)
	s.Steps = append(s.Steps, extStep{On: "input", Text: "please also run the linter"})
	s.Steps = append(s.Steps, extStep{On: "session_compact", Summary: "ab"})
	// a compaction right after another: 0 turns
	s.Steps = append(s.Steps, extStep{On: "session_compact", Summary: "é"}, extStep{On: "agent_settled"})
	r := runExtension(t, s)
	// outside agterm: no status calls, but every compaction is reported
	want := []extExec{hookCall("3", "12", k2), hookCall("2", "2", k2), hookCall("0", "1", k2)}
	if !reflect.DeepEqual(r.Execs, want) {
		t.Errorf("execs = %+v\nwant %+v", r.Execs, want)
	}
	if r.Aborts != 0 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionWithoutAKickoff(t *testing.T) {
	r := runExtension(t, extScenario{
		Answers: []extAnswer{{}},
		Steps:   []extStep{{On: "input", Text: "hello"}, {On: "turn_end"}, {On: "session_compact", Summary: "s"}},
	})
	if want := []extExec{hookCall("1", "1", "")}; !reflect.DeepEqual(r.Execs, want) {
		t.Errorf("execs = %+v", r.Execs)
	}
}

func TestPiExtensionAbortsOnStop(t *testing.T) {
	for stdout, aborts := range map[string]int{"stop\n": 1, "  stop  ": 1, "stop": 1, "": 0, "stopped": 0, "no stop": 0, "STOP": 0} {
		r := runExtension(t, extScenario{
			Answers: []extAnswer{{Stdout: stdout}},
			Steps:   []extStep{{On: "input", Text: kickoffLine("1")}, {On: "turn_end"}, {On: "session_compact", Summary: "s"}},
		})
		if r.Aborts != aborts {
			t.Errorf("stdout %q: aborts = %d, want %d", stdout, r.Aborts, aborts)
		}
	}
}

func TestPiExtensionSwallowsAFailedHook(t *testing.T) {
	k := kickoffLine("1")
	var s extScenario
	s.Answers = []extAnswer{{Throw: true}, {}}
	s.Steps = append(s.Steps, extStep{On: "input", Text: k})
	s.Steps = append(s.Steps, steps("turn_end", 4)...)
	s.Steps = append(s.Steps, extStep{On: "session_compact", Summary: "s"})
	s.Steps = append(s.Steps, steps("turn_end", 1)...)
	s.Steps = append(s.Steps, extStep{On: "session_compact", Summary: "s"})
	r := runExtension(t, s) // runExtension fails on a handler that threw
	if r.Aborts != 0 {
		t.Errorf("aborts = %d", r.Aborts)
	}
	// the count resets after the failed report too
	if want := []extExec{hookCall("4", "1", k), hookCall("1", "1", k)}; !reflect.DeepEqual(r.Execs, want) {
		t.Errorf("execs = %+v", r.Execs)
	}
}

func TestPiExtensionInsideAgterm(t *testing.T) {
	k := kickoffLine("1")
	r := runExtension(t, extScenario{
		Agterm:  true,
		Answers: []extAnswer{{Stdout: "stop\n"}},
		Steps: []extStep{{On: "agent_start"}, {On: "input", Text: k}, {On: "turn_end"},
			{On: "session_compact", Summary: "s"}, {On: "agent_settled"}},
	})
	status := func(state string) extExec {
		return extExec{Command: extAgk, Args: []string{"review", "hook", state}}
	}
	want := []extExec{status("active"), hookCall("1", "1", k), status("completed")}
	if !reflect.DeepEqual(r.Execs, want) {
		t.Errorf("execs = %+v\nwant %+v", r.Execs, want)
	}
	if r.Aborts != 1 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionKeepsTheKickoffOnOtherInput(t *testing.T) {
	k1 := kickoffLine("1")
	other := "/repo/.agk/applies/20261215-000000"
	for _, tc := range []struct {
		name, text, want string
	}{
		{"a user line with this run's prompt path", "Continue with " + extRun + "/rounds/1/prompt.md", k1},
		{"a kickoff of another run", "Read " + other + "/rounds/2/prompt.md and follow it.", k1},
		{"a kickoff with more after it", kickoffLine("2") + " Then stop.", k1},
		{"a non-canonical round", kickoffLine("02"), k1},
		{"round zero", kickoffLine("0"), k1},
		{"a later kickoff of round 2", kickoffLine("2"), kickoffLine("2")},
		{"a later kickoff with surrounding blanks", "  " + kickoffLine("2") + "\n", "  " + kickoffLine("2") + "\n"},
	} {
		r := runExtension(t, extScenario{
			Answers: []extAnswer{{}},
			Steps: []extStep{{On: "input", Text: k1}, {On: "turn_end"}, {On: "input", Text: tc.text},
				{On: "session_compact", Summary: "s"}},
		})
		if want := []extExec{hookCall("1", "1", tc.want)}; !reflect.DeepEqual(r.Execs, want) {
			t.Errorf("%s: execs = %+v\nwant %+v", tc.name, r.Execs, want)
		}
	}
}
