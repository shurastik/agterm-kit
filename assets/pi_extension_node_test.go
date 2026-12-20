package assets

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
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
let now = 1_000_000;
Date.now = () => now;
const handlers = {};
const commands = {};
const instances = []; // later sessions: { handlers, commands }
const execs = [];
const errors = [];
let aborts = 0;
const answers = (scenario.answers || []).slice();
const contextResults = [];
const newSessions = [];
const pi = {
  on(event, handler) { (handlers[event] ||= []).push(handler); },
  registerCommand(name, options) { commands[name] = options; },
  async exec(command, args, options) {
    execs.push({ command, args });
    if (args[0] === "review") return { stdout: "", stderr: "", code: 0, killed: false, truncated: false };
    const a = answers.shift() || { stdout: "" };
    if (a.throw) throw new Error("spawn failed");
    return { stdout: a.stdout, stderr: "", code: 0, killed: false, truncated: false };
  },
};
const ext = (await import("./agk-status.ts")).default;
function currentInstance() {
  return instances.length ? instances[instances.length - 1] : { handlers, commands };
}
const ctx = {
  abort() { aborts++; },
  sessionManager: {
    getSessionId() { return scenario.sessionId || "S-1"; },
    getSessionFile() { return scenario.sessionFile || "/repo/.agk/applies/20261215-181757/pi/sessions/S-1.json"; },
  },
  async newSession(options) {
    const entry = { parentSession: options.parentSession, userMessage: null };
    newSessions.push(entry);
    // The new session loads a fresh instance of the extension.
    const newHandlers = {};
    const newCommands = {};
    const newPi = {
      on(event, handler) { (newHandlers[event] ||= []).push(handler); },
      registerCommand(name, options) { newCommands[name] = options; },
      async exec(command, args, options) { return await pi.exec(command, args, options); },
    };
    instances.push({ handlers: newHandlers, commands: newCommands });
    ext(newPi);
    const newCtx = {
      async sendUserMessage(content) {
        entry.userMessage = content;
        // The kickoff line arrives as an input event with source "extension".
        const event = { type: "input", text: content, source: "extension" };
        for (const h of newHandlers["input"] || []) {
          try { await h(event, newCtx); } catch (e) { errors.push(String(e)); }
        }
      },
    };
    if (options.withSession) await options.withSession(newCtx);
    return { cancelled: false };
  },
};
ext(pi);
for (const step of scenario.steps) {
  if (step.on === "advance") { now += step.ms; continue; }
  const inst = currentInstance();
  let event;
  switch (step.on) {
    case "input": event = { type: "input", text: step.text, source: step.source || "interactive" }; break;
    case "session_compact":
      event = { type: "session_compact", compactionEntry: { type: "compaction", summary: step.summary },
        fromExtension: false, reason: "threshold", willRetry: false };
      break;
    case "message_update":
      event = { type: "message_update", message: {}, assistantMessageEvent: step.kind === "toolcall_start"
        ? { type: "toolcall_start", contentIndex: 0, partial: {} }
        : { type: step.kind, contentIndex: 0, delta: step.delta, partial: {} } };
      break;
    case "message_end":
      event = { type: "message_end", message: { stopReason: step.stopReason } };
      break;
    case "session_start":
      event = { type: "session_start", reason: step.reason || "new", previousSessionFile: step.previousSessionFile };
      break;
    case "context":
      event = { type: "context", messages: step.messages };
      break;
    case "command":
      const cmd = inst.commands[step.name];
      if (!cmd) { errors.push("no command " + step.name); break; }
      try {
        await cmd.handler(step.args || "", ctx);
      } catch (e) { errors.push(String(e)); }
      continue;
    default: event = { type: step.on };
  }
  for (const h of inst.handlers[step.on] || []) {
    try {
      const r = await h(event, ctx);
      if (step.on === "input" && r !== undefined) errors.push("input handler returned " + JSON.stringify(r));
      if (step.on === "context" && r !== undefined) contextResults.push(r);
    } catch (e) {
      errors.push(String(e));
    }
  }
}
process.stdout.write(JSON.stringify({ execs, aborts, errors, contextResults, newSessions }));
`

type extStep struct {
	On                 string          `json:"on"`
	Text               string          `json:"text,omitempty"`
	Summary            string          `json:"summary,omitempty"`
	Kind               string          `json:"kind,omitempty"`
	Delta              string          `json:"delta,omitempty"`
	StopReason         string          `json:"stopReason,omitempty"`
	Ms                 int64           `json:"ms,omitempty"`
	Reason             string          `json:"reason,omitempty"`
	PreviousSessionFile string         `json:"previousSessionFile,omitempty"`
	Messages           []map[string]any `json:"messages,omitempty"`
	Name               string          `json:"name,omitempty"`
	Args               string          `json:"args,omitempty"`
	Source             string          `json:"source,omitempty"`
}

type extAnswer struct {
	Stdout string `json:"stdout,omitempty"`
	Throw  bool   `json:"throw,omitempty"`
}

type extScenario struct {
	Agterm      bool        `json:"agterm"`
	Timeout     int64       `json:"timeout"`
	SessionID   string      `json:"sessionId,omitempty"`
	SessionFile string      `json:"sessionFile,omitempty"`
	Answers     []extAnswer `json:"answers"`
	Steps       []extStep   `json:"steps"`
}

type extExec struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

type extContextResult struct {
	Messages []map[string]any `json:"messages"`
}

type extNewSession struct {
	ParentSession string  `json:"parentSession"`
	UserMessage   *string `json:"userMessage"`
}

type extResult struct {
	Execs         []extExec          `json:"execs"`
	Aborts        int                `json:"aborts"`
	Errors        []string           `json:"errors"`
	ContextResults []extContextResult `json:"contextResults"`
	NewSessions   []extNewSession    `json:"newSessions"`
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
	timeout := s.Timeout
	if timeout == 0 {
		timeout = 900
	}
	files := map[string]string{
		"agk-status.ts": PiStatusExtension(extAgk, extRun, timeout),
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

func genHookCall(rule, kickoff, tail string) extExec {
	return extExec{Command: extAgk, Args: []string{"apply", "hook", "generation", extRun, rule, kickoff, tail}}
}

func TestPiExtensionTimeout(t *testing.T) {
	k := kickoffLine("1")
	r := runExtension(t, extScenario{
		Timeout: 1, // one second
		Answers: []extAnswer{{Stdout: "stop\n"}},
		Steps: []extStep{
			{On: "input", Text: k},
			{On: "message_update", Kind: "thinking_delta", Delta: "thinking"},
			{On: "advance", Ms: 2000},
			{On: "message_update", Kind: "text_delta", Delta: "more"},
		},
	})
	want := []extExec{genHookCall("timeout", k, "thinkingmore")}
	if !reflect.DeepEqual(r.Execs, want) {
		t.Errorf("execs = %+v\nwant %+v", r.Execs, want)
	}
	if r.Aborts != 1 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionTimeoutStopsAtToolCall(t *testing.T) {
	k := kickoffLine("1")
	r := runExtension(t, extScenario{
		Timeout: 1,
		Answers: []extAnswer{{Stdout: "stop\n"}},
		Steps: []extStep{
			{On: "input", Text: k},
			{On: "message_update", Kind: "thinking_delta", Delta: "thinking"},
			{On: "message_update", Kind: "toolcall_start"},
			{On: "advance", Ms: 5000},
			{On: "message_update", Kind: "text_delta", Delta: "more"},
		},
	})
	if len(r.Execs) != 0 {
		t.Errorf("execs = %+v", r.Execs)
	}
	if r.Aborts != 0 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionRepeatParagraph(t *testing.T) {
	k := kickoffLine("1")
	p80 := strings.Repeat("a", 80)
	steps := []extStep{{On: "input", Text: k}}
	for i := 0; i < 3; i++ {
		steps = append(steps, extStep{On: "message_update", Kind: "text_delta", Delta: p80 + "\n\n"})
	}
	r := runExtension(t, extScenario{
		Timeout: 900,
		Answers: []extAnswer{{Stdout: "stop\n"}},
		Steps:   steps,
	})
	// the third occurrence fires, the second does not
	want := []extExec{genHookCall("repeat", k, strings.Repeat("a", 80)+"\n\n"+strings.Repeat("a", 80)+"\n\n"+strings.Repeat("a", 80)+"\n\n")}
	if !reflect.DeepEqual(r.Execs, want) {
		t.Errorf("execs = %+v\nwant %+v", r.Execs, want)
	}
	if r.Aborts != 1 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionRepeatParagraphTooShort(t *testing.T) {
	k := kickoffLine("1")
	p79 := strings.Repeat("a", 79)
	steps := []extStep{{On: "input", Text: k}}
	for i := 0; i < 3; i++ {
		steps = append(steps, extStep{On: "message_update", Kind: "text_delta", Delta: p79 + "\n\n"})
	}
	r := runExtension(t, extScenario{
		Timeout: 900,
		Answers: []extAnswer{{Stdout: "stop\n"}},
		Steps:   steps,
	})
	if len(r.Execs) != 0 {
		t.Errorf("execs = %+v", r.Execs)
	}
}

func TestPiExtensionShortLineRepeated(t *testing.T) {
	k := kickoffLine("1")
	steps := []extStep{{On: "input", Text: k}}
	for i := 0; i < 5; i++ {
		steps = append(steps, extStep{On: "message_update", Kind: "text_delta", Delta: "short line\n\n"})
	}
	r := runExtension(t, extScenario{
		Timeout: 900,
		Answers: []extAnswer{{Stdout: "stop\n"}},
		Steps:   steps,
	})
	if len(r.Execs) != 0 {
		t.Errorf("execs = %+v", r.Execs)
	}
}

func TestPiExtensionLengthStopReason(t *testing.T) {
	k := kickoffLine("1")
	r := runExtension(t, extScenario{
		Timeout: 900,
		Answers: []extAnswer{{Stdout: "stop\n"}},
		Steps: []extStep{
			{On: "input", Text: k},
			{On: "message_update", Kind: "text_delta", Delta: "some text"},
			{On: "message_end", StopReason: "length"},
		},
	})
	want := []extExec{genHookCall("length", k, "some text")}
	if !reflect.DeepEqual(r.Execs, want) {
		t.Errorf("execs = %+v\nwant %+v", r.Execs, want)
	}
	if r.Aborts != 1 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionTailIsLast2000Chars(t *testing.T) {
	k := kickoffLine("1")
	r := runExtension(t, extScenario{
		Timeout: 900,
		Answers: []extAnswer{{Stdout: "stop\n"}},
		Steps: []extStep{
			{On: "input", Text: k},
			{On: "message_update", Kind: "thinking_delta", Delta: strings.Repeat("x", 1500)},
			{On: "message_update", Kind: "text_delta", Delta: strings.Repeat("y", 1500)},
			{On: "message_end", StopReason: "length"},
		},
	})
	want := []extExec{genHookCall("length", k, strings.Repeat("x", 500)+strings.Repeat("y", 1500))}
	if !reflect.DeepEqual(r.Execs, want) {
		t.Errorf("execs = %+v\nwant %+v", r.Execs, want)
	}
}

func TestPiExtensionSwallowsTheHookFailure(t *testing.T) {
	k := kickoffLine("1")
	for _, a := range []extAnswer{{}, {Throw: true}} {
		r := runExtension(t, extScenario{
			Timeout: 1,
			Answers: []extAnswer{a},
			Steps: []extStep{
				{On: "input", Text: k},
				{On: "message_update", Kind: "thinking_delta", Delta: "thinking"},
				{On: "advance", Ms: 2000},
				{On: "message_update", Kind: "text_delta", Delta: "more"},
			},
		})
		if r.Aborts != 0 {
			t.Errorf("answers %+v: aborts = %d", a, r.Aborts)
		}
		if len(r.Execs) != 1 {
			t.Errorf("answers %+v: execs = %+v", a, r.Execs)
		}
	}
}

func TestPiExtensionFiresOncePerResponse(t *testing.T) {
	k := kickoffLine("1")
	p80 := strings.Repeat("a", 80)
	steps := []extStep{{On: "input", Text: k}}
	for i := 0; i < 3; i++ {
		steps = append(steps, extStep{On: "message_update", Kind: "text_delta", Delta: p80 + "\n\n"})
	}
	steps = append(steps, extStep{On: "message_end", StopReason: "stop"})
	for i := 0; i < 3; i++ {
		steps = append(steps, extStep{On: "message_update", Kind: "text_delta", Delta: p80 + "\n\n"})
	}
	steps = append(steps, extStep{On: "message_end", StopReason: "stop"})
	r := runExtension(t, extScenario{
		Timeout: 900,
		Answers: []extAnswer{{Stdout: "stop\n"}, {Stdout: "stop\n"}},
		Steps:   steps,
	})
	if len(r.Execs) != 2 {
		t.Errorf("execs = %+v", r.Execs)
	}
	if r.Aborts != 2 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionFiresOncePerResponseAfterEmptyAnswer(t *testing.T) {
	k := kickoffLine("1")
	p80 := strings.Repeat("a", 80)
	steps := []extStep{{On: "input", Text: k}}
	for i := 0; i < 6; i++ {
		steps = append(steps, extStep{On: "message_update", Kind: "text_delta", Delta: p80 + "\n\n"})
	}
	steps = append(steps, extStep{On: "message_end", StopReason: "length"})
	for i := 0; i < 3; i++ {
		steps = append(steps, extStep{On: "message_update", Kind: "text_delta", Delta: p80 + "\n\n"})
	}
	steps = append(steps, extStep{On: "message_end", StopReason: "stop"})
	r := runExtension(t, extScenario{
		Timeout: 900,
		Answers: []extAnswer{{Stdout: ""}, {Stdout: "stop\n"}},
		Steps:   steps,
	})
	if len(r.Execs) != 2 {
		t.Errorf("execs = %+v", r.Execs)
	}
	if r.Execs[0].Args[4] != "repeat" {
		t.Errorf("first exec rule = %q", r.Execs[0].Args[4])
	}
	if r.Execs[1].Args[4] != "repeat" {
		t.Errorf("second exec rule = %q", r.Execs[1].Args[4])
	}
	if r.Aborts != 1 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionFiresOncePerResponseAfterThrow(t *testing.T) {
	k := kickoffLine("1")
	p80 := strings.Repeat("a", 80)
	steps := []extStep{{On: "input", Text: k}}
	for i := 0; i < 6; i++ {
		steps = append(steps, extStep{On: "message_update", Kind: "text_delta", Delta: p80 + "\n\n"})
	}
	steps = append(steps, extStep{On: "message_end", StopReason: "length"})
	for i := 0; i < 3; i++ {
		steps = append(steps, extStep{On: "message_update", Kind: "text_delta", Delta: p80 + "\n\n"})
	}
	steps = append(steps, extStep{On: "message_end", StopReason: "stop"})
	r := runExtension(t, extScenario{
		Timeout: 900,
		Answers: []extAnswer{{Throw: true}, {Stdout: "stop\n"}},
		Steps:   steps,
	})
	if len(r.Execs) != 2 {
		t.Errorf("execs = %+v", r.Execs)
	}
	if r.Execs[0].Args[4] != "repeat" {
		t.Errorf("first exec rule = %q", r.Execs[0].Args[4])
	}
	if r.Execs[1].Args[4] != "repeat" {
		t.Errorf("second exec rule = %q", r.Execs[1].Args[4])
	}
	if r.Aborts != 1 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}
