package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/assets"
	"github.com/shurastik/agterm-kit/internal/agterm/agtermtest"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/harness"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

const piToml = "[applier]\nharness = \"pi\"\nprovider = \"ollama\"\nmodel = \"m\"\nunsandboxed = true\n"

// piHarness is a test env with a fake pi driver and a repo configured for a pi
// applier with extra config lines.
func piHarness(t *testing.T, inAgterm bool, extra string) (*tenv, string) {
	t.Helper()
	h := newHarness(t, inAgterm)
	h.drivers["pi"] = &fakeDriver{name: "pi"}
	return h, repoWith(t, h, piToml+extra)
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("%s: %v\n%s", path, err, b)
	}
	return out
}

func wantJSON(t *testing.T, path, want string) {
	t.Helper()
	var w map[string]any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if got := readJSONFile(t, path); !reflect.DeepEqual(got, w) {
		t.Errorf("%s = %v\nwant %v", filepath.Base(path), got, w)
	}
}

func TestApplyStartPiWritesTheRunConfiguration(t *testing.T) {
	h, root := piHarness(t, true, "")
	h.vars["OLLAMA_HOST"] = "gpu-box"
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	pi := filepath.Join(dir, "pi")
	wantJSON(t, filepath.Join(pi, "models.json"), `{"providers":{"ollama":{
		"baseUrl":"http://gpu-box:11434/v1","api":"openai-completions","apiKey":"ollama",
		"models":[{"id":"m","reasoning":true,"maxTokens":32768}],
		"compat":{"maxTokensField":"max_tokens"}}}}`)
	wantJSON(t, filepath.Join(pi, "settings.json"),
		`{"defaultProvider":"ollama","defaultModel":"m","compaction":{"enabled":true},"packages":[]}`)
	if b, err := os.ReadFile(filepath.Join(pi, "agk-status.ts")); err != nil || string(b) != assets.PiStatusExtension("/usr/local/bin/agk", dir, 900) ||
		!strings.Contains(string(b), `const run = "`+dir+`";`) {
		t.Errorf("agk-status.ts = %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, rulesFile)); err != nil || string(b) != apply.PiRules(filepath.Join(dir, "notes.md")) {
		t.Errorf("rules = %q, %v", b, err)
	}
}

func TestApplyStartPiContextWindowFromMaxContext(t *testing.T) {
	// reserve N/4 (trigger at 3N/4), kept tail min(N/4, 8192)
	for n, want := range map[int]struct{ reserve, tail int }{
		32768: {8192, 8192}, 60000: {15000, 8192}, 75000: {18750, 8192}, 40003: {10000, 8192},
	} {
		h, root := piHarness(t, true, "max_context = "+strconv.Itoa(n)+"\n")
		h.ctl.WaitStatus = "active"
		if code := runApply(h, "start", "add-auth"); code != 0 {
			t.Fatalf("exit %d: %s", code, h.err)
		}
		pi := filepath.Join(applyDir(root), "pi")
		wantJSON(t, filepath.Join(pi, "settings.json"), `{"defaultProvider":"ollama","defaultModel":"m",
			"compaction":{"enabled":true,"reserveTokens":`+strconv.Itoa(want.reserve)+`,"keepRecentTokens":`+strconv.Itoa(want.tail)+`},"packages":[]}`)
		wantJSON(t, filepath.Join(pi, "models.json"), `{"providers":{"ollama":{
			"baseUrl":"http://localhost:11434/v1","api":"openai-completions","apiKey":"ollama",
			"models":[{"id":"m","reasoning":true,"contextWindow":`+strconv.Itoa(n)+`,"maxTokens":`+strconv.Itoa(n/4)+`}],
			"compat":{"maxTokensField":"max_tokens"}}}}`)
	}
}

func TestApplyStartPiRefusesReroutingExtraArgs(t *testing.T) {
	for _, arg := range []string{"--", "-nc", "--model=other"} {
		h, root := piHarness(t, true, "worktree = true\nextra_args = [\""+arg+"\"]\n")
		if code := runApply(h, "start", "add-auth"); code != 1 {
			t.Fatalf("%s: exit %d", arg, code)
		}
		if msg := h.err.String(); !strings.Contains(msg, `"`+arg+`"`) || !strings.Contains(msg, "applier.extra_args") {
			t.Errorf("%s: stderr = %q", arg, msg)
		}
		wantNothingStarted(t, h, root)
	}
}

// wantNothingStarted checks that a refused start asked no provider, ran no git
// step and created no run directory or companion.
func wantNothingStarted(t *testing.T, h *tenv, root string) {
	t.Helper()
	if exists(filepath.Join(root, ".agk")) || exists(filepath.Join(root, ".worktrees")) {
		t.Error("a run directory or worktree was created")
	}
	if len(h.ctl.Calls) != 0 || len(h.wt.calls) != 0 || len(h.modelCalls) != 0 {
		t.Errorf("calls: agterm %v, git %v, provider %v", h.ctl.Calls, h.wt.calls, h.modelCalls)
	}
}

func TestApplyStartPiNeedsConsent(t *testing.T) {
	for name, toml := range map[string]string{
		"unset":    "[applier]\nworktree = true\n",
		"false":    "[applier]\nworktree = true\nunsandboxed = false\n",
		"reviewer": "[reviewer]\nmodel = \"x\"\n",
	} {
		h := newHarness(t, true)
		h.drivers["pi"] = &fakeDriver{name: "pi"}
		root := repoWith(t, h, toml)
		if code := runApply(h, "start", "--applier", "pi@ollama:m", "add-auth"); code != 1 {
			t.Fatalf("%s: exit %d", name, code)
		}
		for _, want := range []string{"unsandboxed", "[applier]", "every command with your permissions"} {
			if !strings.Contains(h.err.String(), want) {
				t.Errorf("%s: stderr lacks %q: %s", name, want, h.err)
			}
		}
		wantNothingStarted(t, h, root)
	}
}

func TestApplyStartPiConsentOnlyMattersForPi(t *testing.T) {
	for _, applier := range []string{"claude", "codex"} {
		h := newHarness(t, true)
		repoWith(t, h, "")
		h.ctl.WaitStatus = "active"
		if code := runApply(h, "start", "--applier", applier, "add-auth"); code != 0 {
			t.Fatalf("%s: exit %d: %s", applier, code, h.err)
		}
	}
}

func TestApplyStartPiConsentInTheUserFile(t *testing.T) {
	h := newHarness(t, true)
	h.drivers["pi"] = &fakeDriver{name: "pi"}
	userConfig(t, h, "[applier]\nunsandboxed = true\n")
	root := repoWith(t, h, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "--applier", "pi@ollama:m", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if s := readApplyState(t, applyDir(root)); !s.Worker.Unsandboxed || s.Worker.Harness != "pi" {
		t.Errorf("worker.json = %+v", s)
	}
}

// realPi makes the env build pi's command lines with the real driver.
func realPi(h *tenv) {
	fake := h.env.Driver
	h.env.Driver = func(name string) (harness.Driver, error) {
		if name == "pi" {
			return harness.New(name, harness.Runtime{})
		}
		return fake(name)
	}
}

func TestApplyStartPiCompanion(t *testing.T) {
	h, root := piHarness(t, true, "max_context = 40000\neffort = \"medium\"\n")
	realPi(h)
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	if want := `{"companion":"COMP-1","dir":"` + dir + `","started":true,"worktree":null,"pulled":false}` + "\n"; h.out.String() != want {
		t.Errorf("stdout = %q", h.out)
	}
	s := readApplyState(t, dir)
	want := config.Worker{Harness: "pi", Provider: "ollama", Model: "m", Effort: "medium", MaxContext: 40000,
		Unsandboxed: true, Endpoint: "http://localhost:11434", GenerationTimeout: 900}
	if s.Session != "SESS-NEW" || s.TurnHooks || !reflect.DeepEqual(s.Worker, want) {
		t.Errorf("worker.json = %+v", s)
	}
	if !s.FreshSessions {
		t.Errorf("a pi run records fresh_sessions: %+v", s)
	}
	prompt := filepath.Join(dir, "rounds", "1", "prompt.md")
	wantCmd := "'pi' '--agent-dir' '" + dir + "/pi' '--session-dir' '" + dir + "/pi/sessions' '--session-id' 'SESS-NEW'" +
		" '--provider' 'ollama' '--model' 'm' '--thinking' 'medium' '--no-extensions' '-e' '" + dir + "/pi/agk-status.ts'" +
		" '--no-skills' '--no-prompt-templates' '--no-approve' '--offline' '--append-system-prompt' '" + dir + "/applier-rules.md'" +
		" 'Read " + prompt + " and follow it.'"
	call := h.ctl.Calls[0]
	if call.Method != "NewCompanion" || call.Args[1] != "add-auth · pi-apply r1" || call.Args[2] != wantCmd {
		t.Errorf("call = %+v\nwant cmd %s", call, wantCmd)
	}
	// the rules reach the system prompt, not the round prompt
	b, err := os.ReadFile(prompt)
	if err != nil || strings.Contains(string(b), apply.Rules()) {
		t.Errorf("prompt = %q, %v", b, err)
	}
	if exists(filepath.Join(dir, settingsFile)) {
		t.Error("a pi run has no claude settings")
	}
}

func TestApplyInlinePiRounds(t *testing.T) {
	h, root := piHarness(t, false, "")
	pi := h.drivers["pi"]
	pi.onHeadless = func(tr harness.Turn) {
		if err := os.WriteFile(filepath.Join(tr.Dir, apply.ReportFile), []byte(doneReport), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	note := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(note, []byte("fix it"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runApply(h, "send", dir, note); code != 0 {
		t.Fatalf("send exit %d: %s", code, h.err)
	}
	if len(pi.headless) != 2 {
		t.Fatalf("turns = %+v", pi.headless)
	}
	files := harness.ApplierFiles{AgentDir: filepath.Join(dir, "pi"), Rules: filepath.Join(dir, rulesFile)}
	for i, tr := range pi.headless {
		prompt := filepath.Join(dir, "rounds", strconv.Itoa(i+1), "prompt.md")
		if tr.Session != "SESS-NEW" || tr.Resume != (i == 1) || tr.Prompt != "Read "+prompt+" and follow it." || tr.Root != root {
			t.Errorf("turn %d = %+v", i+1, tr)
		}
		if pi.files[i] != files {
			t.Errorf("turn %d files = %+v", i+1, pi.files[i])
		}
		if b, err := os.ReadFile(prompt); err != nil || strings.Contains(string(b), apply.Rules()) {
			t.Errorf("turn %d prompt = %q, %v", i+1, b, err)
		}
	}
}

func TestApplySendTypesIntoThePiCompanion(t *testing.T) {
	h, root := piHarness(t, true, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	writeReport(t, dir, 1, doneReport)
	h.ctl.Calls, h.ctl.WaitStatus = nil, ""
	h.ctl.WaitSeq = []agtermtest.WaitResult{{Status: "completed"}, {Status: "active"}}
	note := filepath.Join(t.TempDir(), "findings.md")
	if err := os.WriteFile(note, []byte("fix it"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.out.Reset()
	if code := runApply(h, "send", dir, note); code != 0 {
		t.Fatalf("send exit %d: %s", code, h.err)
	}
	prompt := filepath.Join(dir, "rounds", "2", "prompt.md")
	assertCalls(t, h.ctl,
		agtermtest.Call{Method: "Wait", Args: []string{"COMP-1", "completed,blocked,idle", "10m0s"}},
		agtermtest.Call{Method: "Type", Args: []string{"COMP-1", "Read " + prompt + " and follow it.\r"}},
		agtermtest.Call{Method: "Wait", Args: []string{"COMP-1", "active", "10s"}},
		agtermtest.Call{Method: "Rename", Args: []string{"COMP-1", "add-auth · pi-apply r2"}},
	)
	if h.out.String() != `{"round":2,"started":true}`+"\n" {
		t.Errorf("stdout = %q", h.out)
	}
}

// errAborted is the error the pi driver returns for a reply that ends with
// stopReason "aborted".
var errAborted = errors.New("pi failed: the reply was aborted")

// inlineLoopRound scripts the fake pi of an inline run so that headless turn
// i (0-based) fails as aborted, after writing round k's loop marker when
// marker is set and a done report when report is set.
func inlineLoopRound(t *testing.T, h *tenv, i int, marker, report bool) {
	t.Helper()
	pi := h.drivers["pi"]
	for len(pi.errs) <= i {
		pi.errs = append(pi.errs, nil)
	}
	pi.errs[i] = errAborted
	pi.onHeadless = func(tr harness.Turn) {
		if len(pi.headless)-1 != i {
			return
		}
		if marker {
			if err := os.WriteFile(filepath.Join(tr.Dir, apply.CompactionLoopFile), []byte(`{"rule":"turns"}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if report {
			if err := os.WriteFile(filepath.Join(tr.Dir, apply.ReportFile), []byte(doneReport), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestApplyInlinePiCompactionLoopStart(t *testing.T) {
	for name, c := range map[string]struct {
		report bool
		want   string
	}{
		"no report":   {false, `{"status":"blocked","round":1,"reason":"compaction-loop","problem":"stopped in a compaction loop (turns)","fresh":true}`},
		"report wins": {true, `{"status":"done","round":1,"progress":"7/7","summary":"all tasks, go test pass"}`},
	} {
		h, root := piHarness(t, false, "max_context = 75000\n")
		inlineLoopRound(t, h, 0, true, c.report)
		if code := runApply(h, "start", "add-auth"); code != 0 {
			t.Fatalf("%s: exit %d: %s", name, code, h.err)
		}
		dir := applyDir(root)
		if s := readApplyState(t, dir); s.Session != "SESS-NEW" {
			t.Errorf("%s: session = %q", name, s.Session)
		}
		h.out.Reset()
		if code := runApply(h, "wait", dir); code != 0 {
			t.Fatalf("%s: wait exit %d: %s", name, code, h.err)
		}
		if got := strings.TrimSpace(h.out.String()); got != c.want {
			t.Errorf("%s: wait = %s", name, got)
		}
	}
}

func TestApplyInlinePiCompactionLoopSend(t *testing.T) {
	h, root := piHarness(t, false, "max_context = 75000\n")
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	dir := applyDir(root)
	inlineLoopRound(t, h, 1, true, false)
	note := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(note, []byte("fix it"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.out.Reset()
	if code := runApply(h, "send", dir, note); code != 0 {
		t.Fatalf("send exit %d: %s", code, h.err)
	}
	if h.out.String() != `{"round":2}`+"\n" {
		t.Errorf("send stdout = %q", h.out)
	}
	h.out.Reset()
	if code := runApply(h, "wait", dir); code != 0 {
		t.Fatalf("wait exit %d: %s", code, h.err)
	}
	if got := strings.TrimSpace(h.out.String()); got != `{"status":"blocked","round":2,"reason":"compaction-loop","problem":"stopped in a compaction loop (turns)","fresh":true}` {
		t.Errorf("wait = %s", got)
	}
}

func TestApplyInlinePiAbortWithoutMarkerFails(t *testing.T) {
	h, root := piHarness(t, false, "")
	inlineLoopRound(t, h, 0, false, false)
	if code := runApply(h, "start", "add-auth"); code != 1 {
		t.Fatalf("start exit %d", code)
	}
	if !strings.Contains(h.err.String(), errAborted.Error()) {
		t.Errorf("stderr = %q", h.err)
	}
	if exists(filepath.Join(rundir.RoundDir(applyDir(root), 1), apply.CompactionLoopFile)) {
		t.Fatal("no marker was written")
	}
	h2, root2 := piHarness(t, false, "")
	if code := runApply(h2, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h2.err)
	}
	inlineLoopRound(t, h2, 1, false, false)
	note := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(note, []byte("fix it"), 0o644); err != nil {
		t.Fatal(err)
	}
	h2.err.Reset()
	if code := runApply(h2, "send", applyDir(root2), note); code != 1 || !strings.Contains(h2.err.String(), errAborted.Error()) {
		t.Errorf("send exit %d: %s", code, h2.err)
	}
}

func TestPiConfigCapsTheModelTokens(t *testing.T) {
	// max_context 128000 -> the cap is N/4 = 32000
	h, root := piHarness(t, true, "max_context = 128000\n")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	pi := filepath.Join(applyDir(root), "pi")
	wantJSON(t, filepath.Join(pi, "models.json"), `{"providers":{"ollama":{
		"baseUrl":"http://localhost:11434/v1","api":"openai-completions","apiKey":"ollama",
		"models":[{"id":"m","reasoning":true,"contextWindow":128000,"maxTokens":32000}],
		"compat":{"maxTokensField":"max_tokens"}}}}`)
	// max_context 32768 -> 8192
	h, root = piHarness(t, true, "max_context = 32768\n")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	wantJSON(t, filepath.Join(applyDir(root), "pi", "models.json"), `{"providers":{"ollama":{
		"baseUrl":"http://localhost:11434/v1","api":"openai-completions","apiKey":"ollama",
		"models":[{"id":"m","reasoning":true,"contextWindow":32768,"maxTokens":8192}],
		"compat":{"maxTokensField":"max_tokens"}}}}`)
	// no max_context -> 32768 with the same compat
	h, root = piHarness(t, true, "")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	wantJSON(t, filepath.Join(applyDir(root), "pi", "models.json"), `{"providers":{"ollama":{
		"baseUrl":"http://localhost:11434/v1","api":"openai-completions","apiKey":"ollama",
		"models":[{"id":"m","reasoning":true,"maxTokens":32768}],
		"compat":{"maxTokensField":"max_tokens"}}}}`)
}

func TestPiConfigExtensionCarriesTheGenerationTimeout(t *testing.T) {
	h, root := piHarness(t, true, "generation_timeout = 600\n")
	h.ctl.WaitStatus = "active"
	if code := runApply(h, "start", "add-auth"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	b, err := os.ReadFile(filepath.Join(applyDir(root), "pi", "agk-status.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "const generationTimeout = 600;") {
		t.Errorf("extension lacks the timeout:\n%s", b)
	}
}
