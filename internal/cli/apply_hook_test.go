package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/assets"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

var nativeClaude = config.Worker{Harness: config.Claude, PermissionMode: "auto"}

// hookRunDir makes an apply run directory at round `round` with rounds 1..round.
func hookRunDir(t *testing.T, round int) string {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	dir := filepath.Join(root, ".agk", "applies", "20261105-100000")
	for k := 1; k <= round; k++ {
		rd, err := rundir.MakeRound(dir, k)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(rd, "prompt.md"), []byte("P"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := rundir.SetRound(dir, round); err != nil {
		t.Fatal(err)
	}
	return dir
}

// runHook runs `agk apply hook <event> <dir>` with stdin and checks the hook
// contract: exit 0, nothing on stdout or stderr.
func runHook(t *testing.T, event, dir, stdin string) {
	t.Helper()
	h := newHarness(t, true)
	h.env.Stdin = strings.NewReader(stdin)
	if code := h.env.Main(context.Background(), []string{"apply", "hook", event, dir}); code != 0 {
		t.Fatalf("hook %s: exit %d", event, code)
	}
	if h.out.Len() != 0 || h.err.Len() != 0 {
		t.Fatalf("hook %s printed: stdout %q stderr %q", event, h.out, h.err)
	}
}

func promptInput(prompt string) string {
	b, _ := json.Marshal(map[string]any{"hook_event_name": "UserPromptSubmit", "prompt": prompt})
	return string(b)
}

func kickoffOf(dir string, k int) string {
	return kickoff(filepath.Join(rundir.RoundDir(dir, k), "prompt.md"))
}

const stopWithShell = `{"hook_event_name":"Stop","background_tasks":[{"id":"b","type":"shell","status":"running"}],"session_crons":[]}`
const stopFinal = `{"hook_event_name":"Stop","background_tasks":[],"session_crons":[]}`

// turnState reads turn.json; ok is false when there is none.
func turnState(t *testing.T, dir string) (apply.Turn, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, apply.TurnFile))
	if os.IsNotExist(err) {
		return apply.Turn{}, false
	}
	if err != nil {
		t.Fatal(err)
	}
	tn, err := apply.ParseTurn(b)
	if err != nil {
		t.Fatalf("turn.json: %v: %s", err, b)
	}
	return tn, true
}

func wantTurn(t *testing.T, dir string, want apply.Turn) {
	t.Helper()
	got, ok := turnState(t, dir)
	if !ok || got != want {
		t.Fatalf("turn.json = %+v (exists %v), want %+v", got, ok, want)
	}
}

func wantNoTurn(t *testing.T, dir string) {
	t.Helper()
	if tn, ok := turnState(t, dir); ok {
		t.Fatalf("turn.json = %+v, want none", tn)
	}
}

func TestApplyHookKickoffStartsRound(t *testing.T) {
	dir := hookRunDir(t, 2)
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 1)))
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnRunning})

	runHook(t, "stop", dir, stopFinal)
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped})

	// Round 2's kickoff moves the round, whatever <run>/round says.
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 2)))
	wantTurn(t, dir, apply.Turn{Round: 2, State: apply.TurnRunning})
}

func TestApplyHookKickoffIsTrimmed(t *testing.T) {
	dir := hookRunDir(t, 1)
	runHook(t, "turn", dir, promptInput("  "+kickoffOf(dir, 1)+"\n"))
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnRunning})
}

func TestApplyHookStopRecordsInFlight(t *testing.T) {
	dir := hookRunDir(t, 1)
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 1)))
	runHook(t, "stop", dir, stopWithShell)
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped, Background: 1})

	// The applier resumes by itself: the task notification keeps round 1.
	runHook(t, "turn", dir, promptInput("<task-notification>\n<task-id>b</task-id>\n</task-notification>"))
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnRunning})

	runHook(t, "stop", dir, `{"background_tasks":[],"session_crons":[{"id":"c"},{"id":"d"}]}`)
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped, Wakeups: 2})

	runHook(t, "turn", dir, promptInput("<task-notification>x</task-notification>"))
	runHook(t, "stop", dir, stopFinal)
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped})
}

// agk apply send publishes round k+1 before round k's turn is over: the hooks
// must not read the run's current round.
func TestApplyHookIgnoresTheRunsCurrentRound(t *testing.T) {
	dir := hookRunDir(t, 1)
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 1)))
	// `agk apply send` made round 2 current while round 1's turn is running.
	os.MkdirAll(rundir.RoundDir(dir, 2), 0o755)
	if err := rundir.SetRound(dir, 2); err != nil {
		t.Fatal(err)
	}
	runHook(t, "stop", dir, stopWithShell)
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped, Background: 1})

	// A resumed turn (task notification) whose hook runs after the publish.
	runHook(t, "turn", dir, promptInput("<task-notification>done</task-notification>"))
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnRunning})
	runHook(t, "stop", dir, stopWithShell)
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnStopped, Background: 1})
}

func TestApplyHookUserTypedPromptKeepsTheRound(t *testing.T) {
	dir := hookRunDir(t, 2)
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 2)))
	runHook(t, "stop", dir, stopFinal)
	runHook(t, "turn", dir, promptInput("why did you pick that file?"))
	wantTurn(t, dir, apply.Turn{Round: 2, State: apply.TurnRunning})
}

func TestApplyHookNotAKickoff(t *testing.T) {
	dir := hookRunDir(t, 3)
	other := filepath.Join(filepath.Dir(dir), "20261105-110000")
	for name, prompt := range map[string]string{
		"user text":            "continue",
		"task notification":    "<task-notification>x</task-notification>",
		"another run's line":   kickoff(filepath.Join(rundir.RoundDir(other, 1), "prompt.md")),
		"round 0":              kickoff(filepath.Join(rundir.RoundDir(dir, 0), "prompt.md")),
		"leading zero round":   kickoff(filepath.Join(dir, "rounds", "02", "prompt.md")),
		"signed round":         kickoff(filepath.Join(dir, "rounds", "+2", "prompt.md")),
		"extra text":           kickoffOf(dir, 2) + " Then stop.",
		"quoted line":          "> " + kickoffOf(dir, 2),
		"other file":           "Read " + filepath.Join(rundir.RoundDir(dir, 2), "report.json") + " and follow it.",
		"nested round":         kickoff(filepath.Join(dir, "rounds", "2", "x", "prompt.md")),
		"empty prompt":         "",
		"round number too big": kickoff(filepath.Join(dir, "rounds", "99999999999999999999", "prompt.md")),
	} {
		t.Run(name, func(t *testing.T) {
			runHook(t, "turn", dir, promptInput(prompt))
			wantNoTurn(t, dir) // no file, no kickoff: nothing
		})
	}
}

func TestApplyHookWritesNothingWithoutAStart(t *testing.T) {
	dir := hookRunDir(t, 1)
	runHook(t, "stop", dir, stopWithShell)
	wantNoTurn(t, dir)
}

func TestApplyHookNeverWritesOnBadInput(t *testing.T) {
	dir := hookRunDir(t, 1)
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 1)))
	want := apply.Turn{Round: 1, State: apply.TurnRunning}
	for _, in := range []string{"", "garbage", "[]", `{"background_tasks":"x"}`, `{"background_tasks":[`} {
		runHook(t, "stop", dir, in)
		wantTurn(t, dir, want)
	}
	for _, in := range []string{"", "garbage", `{"prompt":5}`, `[]`} {
		runHook(t, "turn", dir, in)
		wantTurn(t, dir, want)
	}
}

func TestApplyHookGarbageTurnFileCountsAsMissing(t *testing.T) {
	dir := hookRunDir(t, 1)
	for _, bad := range []string{"", "nope", `{"round":0,"state":"running"}`, `{"round":1,"state":"gone"}`} {
		if err := os.WriteFile(filepath.Join(dir, apply.TurnFile), []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		runHook(t, "stop", dir, stopFinal)
		runHook(t, "turn", dir, promptInput("typed"))
		b, _ := os.ReadFile(filepath.Join(dir, apply.TurnFile))
		if string(b) != bad {
			t.Fatalf("%q: file rewritten to %q", bad, b)
		}
	}
	// A kickoff still starts a round over a garbage file.
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 1)))
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnRunning})
}

func TestApplyHookRefusedDirsWriteNothing(t *testing.T) {
	good := hookRunDir(t, 1)
	missing := filepath.Join(filepath.Dir(good), "20261105-120000") // run-shaped, gone
	plain := t.TempDir()
	reviews := filepath.Join(filepath.Dir(filepath.Dir(good)), "reviews", "20261105-100000")
	os.MkdirAll(reviews, 0o755)
	for name, dir := range map[string]string{"gone": missing, "not a run dir": plain, "review run": reviews, "empty": ""} {
		t.Run(name, func(t *testing.T) {
			runHook(t, "turn", dir, promptInput(kickoff(filepath.Join(rundir.RoundDir(dir, 1), "prompt.md"))))
			runHook(t, "stop", dir, stopFinal)
			for _, d := range []string{dir, plain, reviews, missing} {
				if d == "" {
					continue
				}
				if _, err := os.Stat(filepath.Join(d, apply.TurnFile)); err == nil {
					t.Fatalf("%s: turn.json written", d)
				}
			}
		})
	}
}

func TestApplyHookBadUsageStaysSilent(t *testing.T) {
	dir := hookRunDir(t, 1)
	for _, args := range [][]string{{"apply", "hook"}, {"apply", "hook", "turn"}, {"apply", "hook", "pause", dir}, {"apply", "hook", "turn", dir, "extra"}} {
		h := newHarness(t, true)
		h.env.Stdin = strings.NewReader(promptInput(kickoffOf(dir, 1)))
		if code := h.env.Main(context.Background(), args); code != 0 || h.out.Len() != 0 || h.err.Len() != 0 {
			t.Fatalf("%v: exit %d stdout %q stderr %q", args, code, h.out, h.err)
		}
	}
	wantNoTurn(t, dir)
}

func TestApplyHookReadsAtMostOneMiB(t *testing.T) {
	dir := hookRunDir(t, 1)
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 1)))
	// A valid Stop input longer than the cap is cut mid-JSON: nothing recorded.
	pad := strings.Repeat("x", 1<<20)
	runHook(t, "stop", dir, `{"background_tasks":[],"pad":"`+pad+`"}`)
	wantTurn(t, dir, apply.Turn{Round: 1, State: apply.TurnRunning})
}

// runHookAt is runHook with the hook's clock set to now.
func runHookAt(t *testing.T, event, dir, stdin string, now time.Time) {
	t.Helper()
	h := newHarness(t, true)
	h.env.Now = func() time.Time { return now }
	h.env.Stdin = strings.NewReader(stdin)
	if code := h.env.Main(context.Background(), []string{"apply", "hook", event, dir}); code != 0 {
		t.Fatalf("hook %s: exit %d", event, code)
	}
	if h.out.Len() != 0 || h.err.Len() != 0 {
		t.Fatalf("hook %s printed: stdout %q stderr %q", event, h.out, h.err)
	}
}

const stopFailureInput = `{"hook_event_name":"StopFailure","error":"rate_limit","error_details":"429"}`

func TestApplyHookFailRecordsTheFailureTime(t *testing.T) {
	dir := hookRunDir(t, 3)
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 3)))
	t1 := time.Date(2026, 12, 6, 23, 15, 7, 123456789, time.UTC)
	runHookAt(t, "fail", dir, stopFailureInput, t1)
	b, err := os.ReadFile(filepath.Join(dir, apply.TurnFile))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"round":3,"state":"stopped","failed_at":"2026-12-06T23:15:07.123456789Z"}` + "\n"; string(b) != want {
		t.Fatalf("turn.json = %q, want %q", b, want)
	}

	// a second failure of the same round has its own time, even on the same clock reading
	runHookAt(t, "fail", dir, stopFailureInput, t1.Add(time.Hour))
	got2, _ := turnState(t, dir)
	if got2.Round != 3 || !got2.Failed() || !got2.FailedAt.Equal(t1.Add(time.Hour)) {
		t.Fatalf("second failure = %+v", got2)
	}
	runHookAt(t, "fail", dir, stopFailureInput, t1.Add(time.Hour))
	got3, _ := turnState(t, dir)
	if got3.FailedAt.Equal(got2.FailedAt) {
		t.Fatalf("a failure repeated at the same instant shares failed_at %v", got3.FailedAt)
	}

	// the next turn clears it
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 3)))
	wantTurn(t, dir, apply.Turn{Round: 3, State: apply.TurnRunning})
}

func TestApplyHookFailWithoutATurnWritesNothing(t *testing.T) {
	dir := hookRunDir(t, 1)
	runHookAt(t, "fail", dir, stopFailureInput, time.Now())
	wantNoTurn(t, dir)
	// bad input and a refused dir stay silent, exit 0
	runHookAt(t, "fail", dir, "not json", time.Now())
	wantNoTurn(t, dir)
	runHookAt(t, "fail", t.TempDir(), stopFailureInput, time.Now())
}

func TestApplyHookFailRecordsOnUnreadableInput(t *testing.T) {
	dir := hookRunDir(t, 1)
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 1)))
	at := time.Date(2026, 12, 6, 1, 2, 3, 0, time.UTC)
	runHookAt(t, "fail", dir, "garbage", at)
	got, ok := turnState(t, dir)
	if !ok || !got.Failed() || got.Background != 0 || got.Wakeups != 0 {
		t.Fatalf("turn.json = %+v", got)
	}
}

func TestApplierSettings(t *testing.T) {
	b, err := applierSettings("/usr/local/bin/agk", "/r/.agk/applies/20261105-100000", nativeClaude)
	if err != nil {
		t.Fatal(err)
	}
	var got, base map[string]json.RawMessage
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, b)
	}
	if err := json.Unmarshal(apply.ClaudeSettings(), &base); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("keys = %v, want permissions and hooks", got)
	}
	var gotPerm, basePerm any
	json.Unmarshal(got["permissions"], &gotPerm)
	json.Unmarshal(base["permissions"], &basePerm)
	if !reflect.DeepEqual(gotPerm, basePerm) {
		t.Fatalf("deny rules changed: %s", got["permissions"])
	}
	want := `{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"'/usr/local/bin/agk' apply hook turn '/r/.agk/applies/20261105-100000'"}]}],` +
		`"Stop":[{"hooks":[{"type":"command","command":"'/usr/local/bin/agk' apply hook stop '/r/.agk/applies/20261105-100000'"}]}],` +
		`"StopFailure":[{"hooks":[{"type":"command","command":"'/usr/local/bin/agk' apply hook fail '/r/.agk/applies/20261105-100000'"}]}]}`
	var wantV, gotV any
	json.Unmarshal([]byte(want), &wantV)
	json.Unmarshal(got["hooks"], &gotV)
	if !reflect.DeepEqual(gotV, wantV) {
		t.Fatalf("hooks = %s\nwant %s", got["hooks"], want)
	}
}

func TestApplierSettingsQuotesAndRefuses(t *testing.T) {
	b, err := applierSettings("/opt/it's/agk", "/r/it's/.agk/applies/20261105-100000", nativeClaude)
	if err != nil || !strings.Contains(string(b), `'/opt/it'\\''s/agk' apply hook turn '/r/it'\\''s/.agk/applies/20261105-100000'`) {
		t.Fatalf("quoting: %v\n%s", err, b)
	}
	for _, c := range [][2]string{{`/opt/a\b/agk`, "/r/run"}, {"/opt/agk", `/r/a\b/run`}, {"/opt/agk", "/r/a\nb/run"}, {"/opt/a\rb/agk", "/r/run"}} {
		if _, err := applierSettings(c[0], c[1], nativeClaude); err == nil {
			t.Fatalf("%q %q must be refused", c[0], c[1])
		}
	}
}

// nativeApplierSettingsGolden is what a native claude applier's settings were
// before the provider work: they must stay byte-identical.
const nativeApplierSettingsGolden = `{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "'/usr/local/bin/agk' apply hook stop '/r/.agk/applies/20261105-100000'"
          }
        ]
      }
    ],
    "StopFailure": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "'/usr/local/bin/agk' apply hook fail '/r/.agk/applies/20261105-100000'"
          }
        ]
      }
    ],
    "UserPromptSubmit": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "'/usr/local/bin/agk' apply hook turn '/r/.agk/applies/20261105-100000'"
          }
        ]
      }
    ]
  },
  "permissions": {
    "deny": [
      "Bash(git commit:*)",
      "Bash(git push:*)",
      "Bash(git tag:*)",
      "Bash(git reset --hard:*)",
      "Bash(git rebase:*)",
      "Bash(git checkout --:*)",
      "Bash(git restore --source:*)",
      "Bash(git filter-branch:*)",
      "Bash(gh pr:*)",
      "Bash(gh release:*)",
      "Bash(bd:*)"
    ]
  }
}
`

func TestApplierSettingsNativeIsByteIdentical(t *testing.T) {
	b, err := applierSettings("/usr/local/bin/agk", "/r/.agk/applies/20261105-100000", nativeClaude)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != nativeApplierSettingsGolden {
		t.Fatalf("native settings changed:\n%s", b)
	}
	// a claude applier with a different native model and effort is still native
	b2, _ := applierSettings("/usr/local/bin/agk", "/r/.agk/applies/20261105-100000", config.Worker{Harness: config.Claude, Model: "sonnet", Effort: "high", PermissionMode: "acceptEdits"})
	if string(b2) != nativeApplierSettingsGolden {
		t.Fatalf("native settings changed with a model:\n%s", b2)
	}
}

type ollamaSettings struct {
	Permissions struct {
		Allow []string `json:"allow"`
		Deny  []string `json:"deny"`
	} `json:"permissions"`
	Sandbox struct {
		Enabled                  *bool `json:"enabled"`
		FailIfUnavailable        *bool `json:"failIfUnavailable"`
		AutoAllowBashIfSandboxed *bool `json:"autoAllowBashIfSandboxed"`
		AllowUnsandboxedCommands *bool `json:"allowUnsandboxedCommands"`
		Network                  struct {
			AllowedDomains    []string `json:"allowedDomains"`
			StrictAllowlist   *bool    `json:"strictAllowlist"`
			AllowLocalBinding *bool    `json:"allowLocalBinding"`
		} `json:"network"`
		Filesystem struct {
			AllowWrite []string `json:"allowWrite"`
		} `json:"filesystem"`
	} `json:"sandbox"`
	Hooks map[string][]hookEntry `json:"hooks"`
}

func ollamaApplier(domains ...string) config.Worker {
	return config.Worker{Harness: config.Claude, Provider: config.Ollama, Model: "m", PermissionMode: "acceptEdits", SandboxDomains: domains}
}

func TestApplierSettingsOnOllamaCarryTheSandbox(t *testing.T) {
	b, err := applierSettings("/usr/local/bin/agk", "/r/.agk/applies/20261105-100000", ollamaApplier("goproxy.corp.example", "pypi.org", "goproxy.corp.example"))
	if err != nil {
		t.Fatal(err)
	}
	var s ollamaSettings
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, b)
	}
	sb := s.Sandbox
	isTrue := func(p *bool) bool { return p != nil && *p }
	isFalse := func(p *bool) bool { return p != nil && !*p }
	if !isTrue(sb.Enabled) || !isTrue(sb.FailIfUnavailable) || !isTrue(sb.AutoAllowBashIfSandboxed) || !isFalse(sb.AllowUnsandboxedCommands) || !isTrue(sb.Network.StrictAllowlist) {
		t.Fatalf("sandbox = %+v", sb)
	}
	// the defaults first, then the config's, without duplicates
	want := append(assets.DefaultSandboxDomains(), "goproxy.corp.example")
	if !reflect.DeepEqual(sb.Network.AllowedDomains, want) {
		t.Fatalf("allowedDomains =\n%q\nwant\n%q", sb.Network.AllowedDomains, want)
	}
	// the Go caches outside the repository are writable (manual check: without
	// them `go test` fails on the build cache), and nothing else is
	wantWrite := []string{"~/Library/Caches/go-build", "~/.cache/go-build", "~/go/pkg/mod"}
	if !reflect.DeepEqual(sb.Filesystem.AllowWrite, wantWrite) {
		t.Fatalf("filesystem.allowWrite = %q, want %q", sb.Filesystem.AllowWrite, wantWrite)
	}
	// agk's deny rules stay, WebFetch and WebSearch come after them
	var base struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	json.Unmarshal(apply.ClaudeSettings(), &base)
	wantDeny := append(append([]string{}, base.Permissions.Deny...), "WebFetch", "WebSearch")
	if !reflect.DeepEqual(s.Permissions.Deny, wantDeny) {
		t.Fatalf("deny = %q, want %q", s.Permissions.Deny, wantDeny)
	}
}

// every Bash command of the provider applier runs without a prompt (background
// ones included) and loopback ports may be bound; the deny rules and the
// missing way out of the sandbox stay
func TestApplierSettingsOnOllamaAllowBashAndLoopback(t *testing.T) {
	b, err := applierSettings("/usr/local/bin/agk", "/r/run", ollamaApplier())
	if err != nil {
		t.Fatal(err)
	}
	var s ollamaSettings
	json.Unmarshal(b, &s)
	if !reflect.DeepEqual(s.Permissions.Allow, []string{"Bash"}) {
		t.Fatalf("allow = %q, want [Bash]", s.Permissions.Allow)
	}
	if p := s.Sandbox.Network.AllowLocalBinding; p == nil || !*p {
		t.Fatalf("allowLocalBinding = %v", p)
	}
	if p := s.Sandbox.AllowUnsandboxedCommands; p == nil || *p {
		t.Fatalf("allowUnsandboxedCommands = %v", p)
	}
	var base struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	json.Unmarshal(apply.ClaudeSettings(), &base)
	for _, d := range base.Permissions.Deny {
		if !slices.Contains(s.Permissions.Deny, d) {
			t.Errorf("deny rule %q is gone", d)
		}
	}
}

func TestApplierSettingsNativeHasNoAllowOrLoopback(t *testing.T) {
	b, err := applierSettings("/usr/local/bin/agk", "/r/run", nativeClaude)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "allowLocalBinding") || strings.Contains(string(b), `"allow"`) {
		t.Fatalf("native settings carry allow or allowLocalBinding:\n%s", b)
	}
}

func TestApplierSettingsOnOllamaWithoutExtraDomains(t *testing.T) {
	b, err := applierSettings("/usr/local/bin/agk", "/r/run", ollamaApplier())
	if err != nil {
		t.Fatal(err)
	}
	var s ollamaSettings
	json.Unmarshal(b, &s)
	if !reflect.DeepEqual(s.Sandbox.Network.AllowedDomains, assets.DefaultSandboxDomains()) {
		t.Fatalf("allowedDomains = %q", s.Sandbox.Network.AllowedDomains)
	}
}

// the keys of the sandbox block are pinned: a renamed Claude Code key must show
// up as a failing test, not as a silently unconfined applier
func TestApplierSettingsSandboxShapeIsPinned(t *testing.T) {
	b, err := applierSettings("/usr/local/bin/agk", "/r/run", ollamaApplier())
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Sandbox map[string]any `json:"sandbox"`
	}
	json.Unmarshal(b, &raw)
	net, _ := raw.Sandbox["network"].(map[string]any)
	if len(raw.Sandbox) != 6 || len(net) != 3 {
		t.Fatalf("sandbox = %v", raw.Sandbox)
	}
	for _, k := range []string{"enabled", "failIfUnavailable", "autoAllowBashIfSandboxed", "allowUnsandboxedCommands", "network", "filesystem"} {
		if _, ok := raw.Sandbox[k]; !ok {
			t.Errorf("sandbox lacks %s", k)
		}
	}
}

func TestApplierSettingsOnOllamaSetTheAgentStatus(t *testing.T) {
	b, err := applierSettings("/usr/local/bin/agk", "/r/.agk/applies/20261105-100000", ollamaApplier())
	if err != nil {
		t.Fatal(err)
	}
	var s ollamaSettings
	json.Unmarshal(b, &s)
	cmds := func(event string) (out []string) {
		for _, e := range s.Hooks[event] {
			for _, h := range e.Hooks {
				out = append(out, h.Command)
			}
		}
		return out
	}
	agk := "'/usr/local/bin/agk'"
	run := "'/r/.agk/applies/20261105-100000'"
	turn, stop, fail := agk+" apply hook turn "+run, agk+" apply hook stop "+run, agk+" apply hook fail "+run
	status := func(state string) string { return agk + " review hook " + state }
	for event, want := range map[string][]string{
		"UserPromptSubmit": {turn, status("active")},
		"Stop":             {stop, status("completed")},
		"StopFailure":      {fail, status("completed")},
	} {
		if got := cmds(event); !reflect.DeepEqual(got, want) {
			t.Errorf("%s hooks = %q, want %q", event, got, want)
		}
	}
	n := s.Hooks["Notification"]
	if len(n) != 1 || n[0].Matcher != "permission_prompt" || len(n[0].Hooks) != 1 || n[0].Hooks[0].Command != status("blocked") {
		t.Fatalf("Notification hooks = %+v", n)
	}
}

func TestApplierSettingsCodexOnOllamaHasNone(t *testing.T) {
	// a codex applier has no settings at all (applierFiles skips it); the
	// sandbox block is claude only
	h := newHarness(t, false)
	dir := t.TempDir()
	f, err := h.env.applierFiles(dir, config.Worker{Harness: config.Codex, Provider: config.Ollama, Model: "m"})
	if err != nil || f.Settings != "" || f.Rules != "" {
		t.Fatalf("files = %+v, %v", f, err)
	}
}

// limitInput is a StopFailure input with the given error type and last message.
func limitInput(errorType, message string) string {
	b, _ := json.Marshal(map[string]any{"hook_event_name": "StopFailure", "error": errorType, "last_assistant_message": message})
	return string(b)
}

func TestApplyHookFailRecordsAUsageLimit(t *testing.T) {
	at := time.Date(2026, 12, 24, 16, 30, 0, 0, time.UTC)
	resets := time.Date(2026, 12, 24, 18, 40, 0, 0, time.UTC) // 20:40 in Riga
	for name, tc := range map[string]struct {
		input  string
		limit  bool
		resets time.Time
	}{
		"limit with a time":   {limitInput("rate_limit", "You've hit your 5-hour limit · resets 8:40pm (Europe/Riga)"), true, resets},
		"limit without one":   {limitInput("rate_limit", "You've hit your limit"), true, time.Time{}},
		"other 429":           {limitInput("rate_limit", "API Error: Request rejected (429) · resets 8:40pm"), false, time.Time{}},
		"other error":         {limitInput("server_error", "You've hit your limit · resets 8:40pm"), false, time.Time{}},
		"input not JSON":      {"garbage", false, time.Time{}},
		"input of wrong type": {`{"error":5,"last_assistant_message":[]}`, false, time.Time{}},
	} {
		dir := hookRunDir(t, 3)
		runHook(t, "turn", dir, promptInput(kickoffOf(dir, 3)))
		runHookAt(t, "fail", dir, tc.input, at)
		got, ok := turnState(t, dir)
		if !ok || !got.Failed() || got.Round != 3 || got.Limit != tc.limit || !got.LimitResetsAt.Equal(tc.resets) {
			t.Errorf("%s: turn.json = %+v", name, got)
		}
		b, err := os.ReadFile(filepath.Join(dir, apply.TurnFile))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "hit your") || strings.Contains(string(b), "Europe") {
			t.Errorf("%s: the message is in turn.json: %s", name, b)
		}
		// the next turn clears it
		runHook(t, "turn", dir, promptInput(kickoffOf(dir, 3)))
		wantTurn(t, dir, apply.Turn{Round: 3, State: apply.TurnRunning})
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, os.ErrClosed }

func TestApplyHookFailRecordsWhenStdinCannotBeRead(t *testing.T) {
	dir := hookRunDir(t, 1)
	runHook(t, "turn", dir, promptInput(kickoffOf(dir, 1)))
	h := newHarness(t, true)
	h.env.Stdin = errReader{}
	if code := h.env.Main(context.Background(), []string{"apply", "hook", "fail", dir}); code != 0 || h.out.Len() != 0 || h.err.Len() != 0 {
		t.Fatalf("exit %d stdout %q stderr %q", code, h.out, h.err)
	}
	if got, _ := turnState(t, dir); !got.Failed() || got.Limit {
		t.Fatalf("turn.json = %+v", got)
	}
}
