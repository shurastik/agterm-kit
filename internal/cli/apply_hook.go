package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shurastik/agterm-kit/assets"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/fsx"
	"github.com/shurastik/agterm-kit/internal/limit"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// hookInputLimit caps what a turn-state hook reads from stdin.
const hookInputLimit = 1 << 20

// Events of the hidden `agk apply hook`.
const (
	hookTurn = "turn" // UserPromptSubmit: a turn starts
	hookStop = "stop" // Stop: a turn ends
	hookFail = "fail" // StopFailure: a turn ends on an API error
	// hookCompaction is not a claude hook: the pi applier's extension runs it
	// after every compaction pi completes.
	hookCompaction = "compaction"
	// hookGeneration is not a claude hook either: the pi applier's extension
	// runs it when a generation rule fires.
	hookGeneration = "generation"
	// hookSession is not a claude hook either: the pi applier's extension runs it
	// when a new session starts, to record the new session id in worker.json.
	hookSession = "session"
)

// applierSettings is the settings layer of a claude applier: the deny rules of
// the asset plus the hooks that record the turn state. A native applier keeps
// the user's agterm status hooks (claude merges hook arrays across settings
// sources). A worker on a provider runs with --setting-sources "", which drops
// them, so its settings carry the reviewer's agent-status hooks instead, plus
// the Bash sandbox with a strict network allowlist and the web tools denied.
// exe and dir are quoted for the shell; a path with a backslash or a line break
// is refused.
func applierSettings(exe, dir string, w config.Worker) ([]byte, error) {
	qe, err := shellQuote(exe)
	if err != nil {
		return nil, err
	}
	qd, err := shellQuote(dir)
	if err != nil {
		return nil, err
	}
	var s map[string]any
	if err := json.Unmarshal(apply.ClaudeSettings(), &s); err != nil {
		return nil, err
	}
	hook := func(event string) hookEntry {
		return hookEntry{Hooks: []hookCommand{{Type: "command", Command: qe + " apply hook " + event + " " + qd}}}
	}
	hooks := map[string][]hookEntry{
		"UserPromptSubmit": {hook(hookTurn)},
		"Stop":             {hook(hookStop)},
		// A final API error (rate limit, authentication) ends the turn with
		// StopFailure instead of Stop: without it the state would stay running.
		"StopFailure": {hook(hookFail)},
	}
	if w.Provider != "" {
		status := func(state string) hookEntry {
			return hookEntry{Hooks: []hookCommand{{Type: "command", Command: qe + " review hook " + state}}}
		}
		hooks["UserPromptSubmit"] = append(hooks["UserPromptSubmit"], status("active"))
		hooks["Stop"] = append(hooks["Stop"], status("completed"))
		hooks["StopFailure"] = append(hooks["StopFailure"], status("completed"))
		blocked := status("blocked")
		blocked.Matcher = "permission_prompt"
		hooks["Notification"] = []hookEntry{blocked}
		sandboxed(s, w)
	}
	s["hooks"] = hooks
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// sandboxWriteDirs are the directories outside the repository the sandbox lets
// a command write to: the Go build and module caches. Without them `go test`
// fails on the build cache (checked against Claude Code 2.1.337); everything
// else outside the working directory stays read-only.
var sandboxWriteDirs = []string{"~/Library/Caches/go-build", "~/.cache/go-build", "~/go/pkg/mod"}

// sandboxed adds the sandbox of a claude applier on a provider to its settings
// s: the Bash sandbox must start (failIfUnavailable) and has no way out
// (allowUnsandboxedCommands false), sandboxed commands run without a prompt,
// and the network is the default allowlist plus the worker's sandbox_domains,
// strictly: a host outside it is denied without a permission prompt, loopback
// ports may be bound (allowLocalBinding: the profile is fixed at session start,
// so it must be in the file from the beginning), every Bash command runs
// without a prompt (allow "Bash"; deny rules still win), and the Go
// caches are writable (sandboxWriteDirs). WebFetch
// and WebSearch are outside the sandbox, so they are denied.
func sandboxed(s map[string]any, w config.Worker) {
	var domains []string
	for _, d := range append(assets.DefaultSandboxDomains(), w.SandboxDomains...) {
		if !slices.Contains(domains, d) {
			domains = append(domains, d)
		}
	}
	s["sandbox"] = map[string]any{
		"enabled":                  true,
		"failIfUnavailable":        true,
		"autoAllowBashIfSandboxed": true,
		"allowUnsandboxedCommands": false,
		"network": map[string]any{
			"allowedDomains":    domains,
			"strictAllowlist":   true,
			"allowLocalBinding": true,
		},
		"filesystem": map[string]any{"allowWrite": slices.Clone(sandboxWriteDirs)},
	}
	perms, _ := s["permissions"].(map[string]any)
	if perms == nil {
		perms = map[string]any{}
		s["permissions"] = perms
	}
	deny, _ := perms["deny"].([]any)
	perms["deny"] = append(deny, "WebFetch", "WebSearch")
	// autoAllowBashIfSandboxed covers foreground commands only: a background or
	// "too complex" command would open a prompt nobody answers overnight. Deny
	// rules are checked before allow, and the sandbox still wraps every command.
	allow, _ := perms["allow"].([]any)
	perms["allow"] = append(allow, "Bash")
}

// ApplyHook implements the hidden `agk apply hook <turn|stop|fail> <run-dir>`: it
// records the claude applier's turn state in <run-dir>/turn.json from the hook
// input on stdin. It never sets the agent status. Whatever goes wrong it
// writes nothing, prints nothing and exits 0: UserPromptSubmit stdout would
// land in the applier's context, Stop stdout is parsed as a decision, and a
// failing hook must not stop the applier. `agk apply hook compaction` is the
// pi applier's compaction report (compactionHook).
func (e *Env) ApplyHook(ctx context.Context, args []string) int {
	if len(args) > 0 && args[0] == hookCompaction {
		return e.compactionHook(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == hookGeneration {
		return e.generationHook(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == hookSession {
		return e.sessionHook(ctx, args[1:])
	}
	if len(args) != 2 || (args[0] != hookTurn && args[0] != hookStop && args[0] != hookFail) {
		return ExitOK
	}
	dir := args[1]
	if _, err := rundir.Root(dir, rundir.Applies); err != nil {
		return ExitOK
	}
	input, err := io.ReadAll(io.LimitReader(e.Stdin, hookInputLimit))
	if err != nil {
		if args[0] != hookFail {
			return ExitOK
		}
		input = nil // the failure is recorded all the same
	}
	prev, havePrev := readTurn(dir)
	var next apply.Turn
	switch args[0] {
	case hookTurn:
		k, ok := kickoffRound(dir, input)
		switch {
		case ok:
		case havePrev:
			k = prev.Round
		default:
			return ExitOK
		}
		next = apply.Turn{Round: k, State: apply.TurnRunning}
	case hookStop:
		if !havePrev {
			return ExitOK
		}
		if next, err = apply.TurnFromStop(prev.Round, input); err != nil {
			return ExitOK
		}
	case hookFail:
		// A failed turn has nothing in flight; the input says only whether a
		// usage limit ended it, and input that cannot be read says it did not.
		if !havePrev {
			return ExitOK
		}
		at := e.Now().UTC()
		if !at.After(prev.FailedAt) {
			at = prev.FailedAt.Add(time.Nanosecond) // one failure, one identity
		}
		next = apply.Turn{Round: prev.Round, State: apply.TurnStopped, FailedAt: at}
		next.Limit, next.LimitResetsAt = failureLimit(input, e.Now())
	}
	_ = fsx.ReplaceFile(filepath.Join(dir, apply.TurnFile), next.Marshal(), 0o644)
	return ExitOK
}

// failureLimit reads the input of a claude StopFailure hook that ran at now:
// whether a usage limit ended the turn and, when the message says, when it
// resets. Only that reaches disk, never the message.
func failureLimit(input []byte, now time.Time) (hit bool, resetsAt time.Time) {
	var in struct {
		Error   string `json:"error"`
		Message string `json:"last_assistant_message"`
	}
	if json.Unmarshal(input, &in) != nil || !limit.ClaudeFailure(in.Error, in.Message) {
		return false, time.Time{}
	}
	resetsAt, _, _ = limit.ResetTime(in.Message, now, now.Location())
	return true, resetsAt
}

// readTurn returns the run's recorded turn state; ok is false when there is
// none or it is not valid.
func readTurn(dir string) (apply.Turn, bool) {
	b, err := os.ReadFile(filepath.Join(dir, apply.TurnFile))
	if err != nil {
		return apply.Turn{}, false
	}
	t, err := apply.ParseTurn(b)
	return t, err == nil
}

// kickoffRound reads the prompt of a UserPromptSubmit input and returns k when
// it is, trimmed, exactly the kickoff line of <dir>/rounds/<k>/prompt.md. The
// round is bound to what the applier actually received, not to the run's
// current round, which `agk apply send` changes from outside.
func kickoffRound(dir string, input []byte) (int, bool) {
	var in struct {
		Prompt string `json:"prompt"`
	}
	if json.Unmarshal(input, &in) != nil {
		return 0, false
	}
	return kickoffLineRound(dir, in.Prompt)
}

// kickoffLineRound returns k when text is, trimmed, exactly the kickoff line of
// <dir>/rounds/<k>/prompt.md.
func kickoffLineRound(dir, text string) (int, bool) {
	line := strings.TrimSpace(text)
	sep := string(filepath.Separator)
	rest, ok := strings.CutPrefix(line, "Read "+filepath.Join(dir, "rounds")+sep)
	if !ok {
		return 0, false
	}
	num, _, found := strings.Cut(rest, sep)
	if !found {
		return 0, false
	}
	k, err := strconv.Atoi(num)
	if err != nil || k < 1 || strconv.Itoa(k) != num {
		return 0, false
	}
	if line != kickoff(filepath.Join(rundir.RoundDir(dir, k), "prompt.md")) {
		return 0, false
	}
	return k, true
}

// compactionHook implements the hidden `agk apply hook compaction <run-dir>
// <turns> <summary-chars> <kickoff>`, run by a pi applier's extension after
// every compaction pi completes. It appends the record to the compactions of
// the round the kickoff line names (never the run's current round, which
// `agk apply send` moves before the turn of the previous round ends) and
// decides whether pi is in a compaction loop: then it writes the round's loop
// marker and prints "stop", which makes the extension abort pi's current
// operation. Whatever goes wrong it prints nothing and exits 0: the hook must
// never fail pi. Each record carries a fingerprint of the working tree of the
// repository that holds the run (Env.TreeFingerprint), none when it cannot be
// computed.
func (e *Env) compactionHook(ctx context.Context, args []string) int {
	if len(args) != 4 {
		return ExitOK
	}
	dir := args[0]
	turns, err := strconv.Atoi(args[1])
	if err != nil || turns < 0 {
		return ExitOK
	}
	chars, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil || chars < 0 {
		return ExitOK
	}
	if _, err := rundir.Root(dir, rundir.Applies); err != nil {
		return ExitOK
	}
	var st applyState
	if have, err := rundir.ReadJSON(dir, workerFile, &st); err != nil || !have {
		return ExitOK
	}
	k, ok := kickoffLineRound(dir, args[3])
	if !ok {
		return ExitOK
	}
	rd := rundir.RoundDir(dir, k)
	if fi, err := os.Stat(rd); err != nil || !fi.IsDir() {
		return ExitOK
	}
	rec := apply.Compaction{Turns: turns, SummaryChars: chars}
	if root, err := rundir.Root(dir, rundir.Applies); err == nil && e.TreeFingerprint != nil {
		// A failed fingerprint leaves the record without one: it then never
		// counts toward the no-progress rule.
		if tree, err := e.TreeFingerprint(ctx, root); err == nil {
			rec.Tree = tree
		}
	}
	records, err := appendCompaction(rd, rec)
	if err != nil {
		return ExitOK
	}
	rule := apply.CompactionLoop(records, st.Worker.MaxContext)
	if rule == "" {
		return ExitOK
	}
	b, _ := json.Marshal(map[string]string{"rule": rule}) // a map of strings always encodes
	if fsx.ReplaceFile(filepath.Join(rd, apply.CompactionLoopFile), append(b, '\n'), 0o644) != nil {
		return ExitOK // no marker, no stop: the outcome could not name the loop
	}
	fmt.Fprintln(e.Stdout, "stop")
	return ExitOK
}

// generationHook implements the hidden `agk apply hook generation <run-dir>
// <rule> <kickoff> <tail>`. The pi applier's extension runs it when a
// generation rule fires. It writes the round the kickoff line names
// (never the run's current round, which `agk apply send` moves before the
// turn of the previous round ends) a marker {"rule": ..., "tail": ...} and
// prints "stop", which makes the extension abort pi's current operation.
// The tail is cut to its last 2000 characters here as well, rune-safe, so a
// direct call cannot make the marker large. Whatever goes wrong it prints
// nothing and exits 0: the hook must never fail pi.
func (e *Env) generationHook(ctx context.Context, args []string) int {
	if len(args) != 4 {
		return ExitOK
	}
	dir, rule, kickoff, tail := args[0], args[1], args[2], args[3]
	if !apply.KnownGenerationRule(rule) {
		return ExitOK
	}
	if _, err := rundir.Root(dir, rundir.Applies); err != nil {
		return ExitOK
	}
	k, ok := kickoffLineRound(dir, kickoff)
	if !ok {
		return ExitOK
	}
	rd := rundir.RoundDir(dir, k)
	if fi, err := os.Stat(rd); err != nil || !fi.IsDir() {
		return ExitOK
	}
	marker := apply.GenerationLoop{Rule: rule, Tail: apply.GenerationTail(tail)}
	b, _ := json.Marshal(marker) // a GenerationLoop of strings always encodes
	if fsx.ReplaceFile(filepath.Join(rd, apply.GenerationLoopFile), append(b, '\n'), 0o644) != nil {
		return ExitOK // no marker, no stop: the outcome could not name the loop
	}
	fmt.Fprintln(e.Stdout, "stop")
	return ExitOK
}

// sessionHook implements the hidden `agk apply hook session <run-dir> <id>`,
// run by a pi applier's extension on session_start with reason "new". It
// rewrites only `session` in worker.json, so the run stays the truth on disk
// for tools that read it. The id must match the charset NewSessionID
// produces plus `-` and `_`; anything else is refused. Whatever goes wrong it
// prints nothing and exits 0: the hook must never fail pi.
func (e *Env) sessionHook(ctx context.Context, args []string) int {
	if len(args) != 2 {
		return ExitOK
	}
	dir, id := args[0], args[1]
	if !validSessionID(id) {
		return ExitOK
	}
	if _, err := rundir.Root(dir, rundir.Applies); err != nil {
		return ExitOK
	}
	var st applyState
	have, err := rundir.ReadJSON(dir, workerFile, &st)
	if err != nil || !have {
		return ExitOK
	}
	st.Session = id
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return ExitOK
	}
	_ = fsx.ReplaceFile(filepath.Join(dir, workerFile), append(b, '\n'), 0o644)
	return ExitOK
}

// validSessionID reports whether id is the charset NewSessionID produces plus
// `-` and `_`, and is not empty.
func validSessionID(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// appendCompaction adds rec to the round directory's compaction records and
// returns them all, oldest first. The file is replaced, never written through
// a link; a line that does not parse is kept but not counted.
func appendCompaction(rd string, rec apply.Compaction) ([]apply.Compaction, error) {
	p := filepath.Join(rd, apply.CompactionsFile)
	old, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	line, _ := json.Marshal(rec) // ints always encode
	if len(old) > 0 && old[len(old)-1] != '\n' {
		old = append(old, '\n')
	}
	next := append(append(old, line...), '\n')
	if err := fsx.ReplaceFile(p, next, 0o644); err != nil {
		return nil, err
	}
	var records []apply.Compaction
	for _, l := range bytes.Split(next, []byte("\n")) {
		var r apply.Compaction
		if len(bytes.TrimSpace(l)) > 0 && json.Unmarshal(l, &r) == nil {
			records = append(records, r)
		}
	}
	return records, nil
}
