package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/fsx"
	"github.com/shurastik/agterm-kit/internal/harness"
	"github.com/shurastik/agterm-kit/internal/limit"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// Run-dir files of an apply run.
const (
	settingsFile = "claude-settings.json"
	rulesFile    = "applier-rules.md"
	applierLog   = "applier.log"
)

// Timeouts of the applier commands.
const (
	defaultApplyWait = 3600 // apply wait, seconds
	defaultApplySend = 600  // apply send waiting for the turn to end, seconds
)

// applyState is worker.json of an apply run.
type applyState struct {
	Worker  config.Worker `json:"worker"`
	Change  string        `json:"change"`
	Session string        `json:"session,omitempty"`
	// TurnHooks is set when the run's settings carry the turn-state hooks:
	// only then does `agk apply wait` read turn.json. Codex runs and runs of
	// an older agk decide from the agent status alone.
	TurnHooks bool `json:"turn_hooks,omitempty"`
	// Autopilot marks a run started by the autopilot with --autopilot, and
	// AutopilotSession the agterm session whose autopilot line its waits
	// refresh ("" outside agterm).
	Autopilot        bool   `json:"autopilot,omitempty"`
	AutopilotSession string `json:"autopilot_session,omitempty"`
	// Notes is the absolute path of the pi applier's notes file, set when
	// the run's rules name it. The prompts of every round take it from here,
	// never from the harness: a pi run of an older agk has none, and its
	// rules never mentioned the file.
	Notes string `json:"notes,omitempty"`
	// FreshSessions marks a pi run whose waits decide by the loop ladder
	// (see apply.History): the run may start a round in a new session.
	FreshSessions bool `json:"fresh_sessions,omitempty"`
}

var changeName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// workerStart is what a worker's start prints inside agterm.
type workerStart struct {
	Companion *string `json:"companion"`
	Dir       string  `json:"dir"`
	Started   bool    `json:"started"`
}

// applyStart is the stdout of `agk apply start`: the worker's start plus the
// worktree it runs in.
type applyStart struct {
	workerStart
	// Worktree is the change's worktree the applier runs in, or null.
	Worktree *string `json:"worktree"`
	// Pulled says whether a `git pull --ff-only` of the base branch ran.
	Pulled bool `json:"pulled"`
}

const applyUsage = `Usage:
  agk apply start <change> [--applier H[@P][:M]] [--worktree | --no-worktree] [--no-pull] [--autopilot]
  agk apply wait <run-dir> [--timeout SECONDS]   SECONDS defaults to 3600
  agk apply send <run-dir> (<file> | --stdin) [--fresh] [--timeout SECONDS]   SECONDS defaults to 600
  agk apply close <run-dir>
`

func (e *Env) applyCmd(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(e.Stderr, applyUsage)
		return ExitError
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(e.Stdout, applyUsage)
		return ExitOK
	case "start":
		return e.ApplyStart(ctx, args[1:])
	case "wait":
		return e.ApplyWait(ctx, args[1:])
	case "send":
		return e.ApplySend(ctx, args[1:])
	case "close":
		return e.ApplyClose(ctx, args[1:])
	case "hook":
		return e.ApplyHook(ctx, args[1:])
	}
	fmt.Fprintf(e.Stderr, "agk: unknown apply command %q\n\n%s", args[0], applyUsage)
	return ExitError
}

// kickoff is the one line that starts a round: the prompt itself lives in a
// file, because typed input and the companion command line are single lines.
func kickoff(prompt string) string { return "Read " + prompt + " and follow it." }

// applierPaths is where the files of a run's applier are.
func applierPaths(dir, harnessName string) harness.ApplierFiles {
	switch harnessName {
	case config.Claude:
		return harness.ApplierFiles{Settings: filepath.Join(dir, settingsFile), Rules: filepath.Join(dir, rulesFile)}
	case config.Pi:
		return harness.ApplierFiles{Rules: filepath.Join(dir, rulesFile), AgentDir: filepath.Join(dir, piDirName)}
	}
	return harness.ApplierFiles{}
}

// applierFiles writes into dir the claude applier's settings (deny rules and
// the turn-state hooks) or the pi applier's configuration directory, and the
// rules; a codex applier gets its rules inside each prompt instead.
func (e *Env) applierFiles(dir string, w config.Worker) (harness.ApplierFiles, error) {
	f := applierPaths(dir, w.Harness)
	if f.Rules == "" {
		return f, nil
	}
	exe, err := e.Executable()
	if err != nil {
		return f, fmt.Errorf("locate agk binary: %v", err)
	}
	if w.Harness == config.Pi {
		if err := piConfig(f.AgentDir, dir, exe, w); err != nil {
			return f, err
		}
	} else {
		settings, err := applierSettings(exe, dir, w)
		if err != nil {
			return f, err
		}
		if err := fsx.ReplaceFile(f.Settings, settings, 0o644); err != nil {
			return f, err
		}
	}
	rules := apply.Rules()
	if w.Harness == config.Pi {
		rules = apply.PiRules(notesPath(dir))
	}
	return f, fsx.ReplaceFile(f.Rules, []byte(rules), 0o644)
}

// notesFile is the pi applier's working notes inside its run directory, under
// .agk/, so the working-tree fingerprint and the review scope never see it.
const notesFile = "notes.md"

// notesPath is the notes file of the apply run in dir.
func notesPath(dir string) string { return filepath.Join(dir, notesFile) }

// inlineRules reports whether the harness takes the rules in the prompt:
// claude and pi take them in their system prompt.
func inlineRules(w config.Worker) bool { return w.Harness == config.Codex }

// ApplyStart implements `agk apply start <change> [--applier H[@P][:M]]
// [--worktree | --no-worktree] [--no-pull]`.
func (e *Env) ApplyStart(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("agk apply start", flag.ContinueOnError)
	fs.SetOutput(e.Stderr)
	applier := fs.String("applier", "", "applier HARNESS[@PROVIDER][:MODEL] for this run")
	worktreeOn := fs.Bool("worktree", false, "implement in a git worktree of its own (overrides the config)")
	worktreeOff := fs.Bool("no-worktree", false, "implement in the current checkout (overrides the config)")
	noPull := fs.Bool("no-pull", false, "worktree mode: do not pull the base branch first")
	autopilot := fs.Bool("autopilot", false, "mark the run as started by the autopilot (🤖 companion name, purple icon, line refreshed by its waits)")
	pos, code, ok := parseInterleaved(fs, args)
	if !ok {
		return code
	}
	if len(pos) != 1 {
		return e.errorf("usage: agk apply start <change> [--applier H[@P][:M]] [--worktree | --no-worktree] [--no-pull] [--autopilot]")
	}
	change := pos[0]
	if !changeName.MatchString(change) {
		return e.errorf("change name %q is not kebab-case", change)
	}
	if *worktreeOn && *worktreeOff {
		return e.errorf("--worktree and --no-worktree cannot be used together")
	}
	root, err := e.RepoRoot(ctx, e.Cwd)
	if err != nil {
		return e.errorf("not in a git repository: %v", err)
	}
	flags := config.Flags{Applier: *applier}
	switch {
	case *worktreeOn:
		on := true
		flags.Worktree = &on
	case *worktreeOff:
		off := false
		flags.Worktree = &off
	}
	cfg, err := e.resolveConfig(root, flags)
	if err != nil {
		return e.errorf("%v", err)
	}
	e.warnSame(cfg)
	w := cfg.Applier
	// pi cannot be confined, so it needs the user's word before anything is
	// pulled, committed or created.
	if w.Harness == config.Pi && !w.Unsandboxed {
		return e.errorf("applier harness pi has no sandbox and no permission prompts: it runs every command with your permissions; to allow that, set unsandboxed = true in the [applier] table of a config file")
	}
	if err := e.checkProvider(ctx, config.Applier, w); err != nil {
		return e.errorf("%v", err)
	}
	var wt *string
	pulled := false
	if w.Worktree {
		var code int
		if root, wt, pulled, code, ok = e.worktreeRoot(ctx, change, *noPull); !ok {
			return code
		}
	} else if code, ok := e.checkReady(ctx, root, change); !ok {
		return code
	}
	driver, err := e.Driver(w.Harness)
	if err != nil {
		return e.errorf("%v", err)
	}
	parent := e.session()
	if parent != "" {
		if _, err := e.envCommand(w, root); err != nil {
			return e.errorf("%v", err)
		}
	}
	dir, err := rundir.New(root, rundir.Applies, e.Now())
	if err != nil {
		return e.errorf("create run dir: %v", err)
	}
	st := applyState{Worker: w, Change: change}
	if *autopilot {
		st.Autopilot, st.AutopilotSession = true, parent
	}
	files, err := e.applierFiles(dir, w)
	if err != nil {
		return e.errorf("write applier files: %v", err)
	}
	switch w.Harness {
	case config.Claude:
		st.Session = e.NewSessionID()
		st.TurnHooks = true
	case config.Pi:
		st.Session = e.NewSessionID()
		st.Notes = notesPath(dir)
		st.FreshSessions = true
	}
	report := filepath.Join(rundir.RoundDir(dir, 1), apply.ReportFile)
	prompt, err := apply.FirstPrompt(change, report, st.Notes, inlineRules(w))
	if err != nil {
		return e.errorf("render prompt: %v", err)
	}
	if err := initRound(dir, 1, prompt, "", ""); err != nil {
		return e.errorf("%v", err)
	}
	if err := rundir.WriteJSON(dir, workerFile, st); err != nil {
		return e.errorf("record applier: %v", err)
	}
	first := kickoff(filepath.Join(rundir.RoundDir(dir, 1), "prompt.md"))
	if parent == "" {
		code := e.headlessRound(ctx, driver, dir, root, 1, st, files, first, false)
		if c := e.printJSON(applyStart{workerStart{Dir: dir, Started: true}, wt, pulled}); c != ExitOK {
			return c
		}
		return code
	}
	cmd, err := e.envCommand(w, driver.Interactive(w, root, files, st.Session, first)...)
	if err != nil {
		return e.errorf("%v", err)
	}
	id, err := e.startCompanion(ctx, parent, companionName(change, w.Harness, "apply", 1, st.Autopilot), cmd, root, dir)
	if err != nil {
		return e.errorf("%v", err)
	}
	if st.Autopilot {
		e.tintCompanion(ctx, applierWorker, id)
	}
	started := e.handshake(ctx, applierWorker, id)
	if started {
		markStarted(dir, 1)
	}
	return e.printJSON(applyStart{workerStart{Companion: &id, Dir: dir, Started: started}, wt, pulled})
}

// headlessRound runs round k of an apply run in the foreground (outside
// agterm), streaming to stderr, and records the harness session. A failed
// turn of a round that holds the compaction loop marker is a finished round:
// the pi applier's extension aborted it, and the round's outcome is decided
// from the marker.
func (e *Env) headlessRound(ctx context.Context, d harness.Driver, dir, root string, k int, st applyState, files harness.ApplierFiles, line string, fresh bool) int {
	if fresh {
		// A fresh round starts a new session of the run: the old session is
		// not resumed and the new id is recorded as the run's session.
		st.Session = e.NewSessionID()
	}
	turn := harness.Turn{Worker: st.Worker, Root: root, Dir: rundir.RoundDir(dir, k), Log: applierLog,
		Prompt: line, Session: st.Session, Resume: !fresh && k > 1 && st.Session != ""}
	session, err := d.Headless(ctx, turn, files, e.Stderr)
	if session != st.Session { // "" when a first round never got a session
		if session == "" && k > 1 && !fresh {
			session = st.Session // a failed resume keeps the session
		}
		if session == "" && fresh {
			session = st.Session // the fresh id we asked pi for
		}
		st.Session = session
		if werr := rundir.WriteJSON(dir, workerFile, st); werr != nil {
			fmt.Fprintf(e.Stderr, "agk: warning: record applier session: %v\n", werr)
		}
	} else if fresh {
		if werr := rundir.WriteJSON(dir, workerFile, st); werr != nil {
			fmt.Fprintf(e.Stderr, "agk: warning: record applier session: %v\n", werr)
		}
	}
	if err != nil && generationMarker(dir, k) == nil && !hasLoopMarker(dir, k) {
		return e.errorf("applier round %d: %v", k, err)
	}
	return ExitOK
}

// applyRun is a verified apply run directory.
type applyRun struct {
	dir, root string
	state     applyState
	round     int
}

func loadApplyRun(dir string) (applyRun, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return applyRun{}, err
	}
	root, err := rundir.Root(dir, rundir.Applies)
	if err != nil {
		return applyRun{}, err
	}
	r := applyRun{dir: dir, root: root}
	have, err := rundir.ReadJSON(dir, workerFile, &r.state)
	if err != nil {
		return applyRun{}, err
	}
	if !have || r.state.Worker.Harness == "" {
		return applyRun{}, fmt.Errorf("%s has no %s: not an apply run directory", dir, workerFile)
	}
	if r.round, err = rundir.Round(dir); err != nil {
		return applyRun{}, err
	}
	return r, nil
}

// reportPath is where the applier writes round k's report.
func reportPath(dir string, k int) string {
	return filepath.Join(rundir.RoundDir(dir, k), apply.ReportFile)
}

// hasLoopMarker reports whether round k holds the compaction loop marker the
// pi applier's compaction hook writes.
func hasLoopMarker(dir string, k int) bool {
	_, err := os.Stat(filepath.Join(rundir.RoundDir(dir, k), apply.CompactionLoopFile))
	return err == nil
}

// generationMarker reads round k's generation loop marker, or nil when there
// is none or it does not parse: the hook writes it, and an unreadable marker
// must not invent an outcome.
func generationMarker(dir string, k int) *apply.GenerationLoop {
	b, err := os.ReadFile(filepath.Join(rundir.RoundDir(dir, k), apply.GenerationLoopFile))
	if err != nil {
		return nil
	}
	m, err := apply.ParseGenerationLoop(b)
	if err != nil {
		return nil
	}
	return &m
}

// freshMarkerFile is the round's fresh marker: a follow-up round that started
// in a new session of the run.
const freshMarkerFile = "fresh"

// freshMarker reports whether round k holds the fresh marker.
func freshMarker(dir string, k int) bool {
	_, err := os.Stat(filepath.Join(rundir.RoundDir(dir, k), freshMarkerFile))
	return err == nil
}

// noValidReport reports whether round k holds no valid report.
func noValidReport(dir string, k int) bool {
	report, err := readReport(dir, k)
	if err != nil {
		return true // an unreadable report is no valid report
	}
	if report == nil {
		return true
	}
	_, err = apply.ParseReport(report)
	return err != nil
}

// looping reports whether round k holds a compaction or a generation loop
// marker and no valid report.
func looping(dir string, k int) bool {
	if !hasLoopMarker(dir, k) && generationMarker(dir, k) == nil {
		return false
	}
	return noValidReport(dir, k)
}

// compactionRule reads round k's compaction loop marker rule, "" when there is
// none or it does not parse.
func compactionRule(dir string, k int) string {
	b, err := os.ReadFile(filepath.Join(rundir.RoundDir(dir, k), apply.CompactionLoopFile))
	if err != nil {
		return ""
	}
	var m struct {
		Rule string `json:"rule"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return ""
	}
	return m.Rule
}

// loopHistory builds the history of the ladder from rounds ending at k: the
// streak of looping rounds (rounds holding a loop marker and no valid report),
// whether any of them is fresh, whether the round before k ended on a generation
// loop (for runs without fresh_sessions) and whether the run supports fresh
// sessions.
func loopHistory(dir string, k int, freshSessions bool) apply.History {
	h := apply.History{FreshSessions: freshSessions, CompactionRule: compactionRule(dir, k)}
	for j := k; j >= 1; j-- {
		if !looping(dir, j) {
			break
		}
		h.Streak++
		if freshMarker(dir, j) {
			h.Fresh = true
		}
	}
	h.PrevGeneration = k > 1 && generationMarker(dir, k-1) != nil && noValidReport(dir, k-1)
	return h
}

// readReport returns round k's report bytes, or nil when there is none yet.
func readReport(dir string, k int) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(rundir.RoundDir(dir, k), apply.ReportFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// ApplyWait implements `agk apply wait <run-dir> [--timeout SECONDS]`.
func (e *Env) ApplyWait(ctx context.Context, args []string) int {
	dir, timeout, code, ok := e.parseWaitArgs("agk apply wait", rundir.Applies, defaultApplyWait, args)
	if !ok {
		return code
	}
	run, err := loadApplyRun(dir)
	if err != nil {
		return e.errorf("%v", err)
	}
	e.armBeat(run.state.Autopilot, run.state.AutopilotSession)
	e.beatNow(ctx)
	companion, err := readCompanion(run.dir)
	if err != nil {
		return e.errorf("%v", err)
	}
	left := time.Duration(timeout) * time.Second
	if companion != "" {
		// A needs-human this wait already printed and nothing changed since:
		// "wait again" waits for a change.
		code, done, rest, timedOut := e.holdRepeated(ctx, run, companion, left)
		if done {
			return code
		}
		left = rest
		if timedOut {
			left = decideBudget(run.state.Worker.Harness) // nothing changed: decide once from the current state
		}
	}
	report, err := readReport(run.dir, run.round)
	if err != nil {
		return e.errorf("%v", err)
	}
	if report != nil || companion == "" {
		// Inline runs finished before start/send returned.
		o := apply.Decide(run.round, report, "completed", nil, nil, hasLoopMarker(run.dir, run.round), generationMarker(run.dir, run.round), loopHistory(run.dir, run.round, run.state.FreshSessions))
		seen := "completed" // inline run: nothing is live
		if companion != "" && o.Status == "needs-human" {
			// An invalid report: record the companion's real status, so that a
			// later wait does not take an existing active for a new turn.
			seen, _ = e.currentStatus(ctx, companion)
			// The report may have been rewritten meanwhile: decide on what is there now.
			if fresh, rerr := readReport(run.dir, run.round); rerr == nil && fresh != nil {
				o = apply.Decide(run.round, fresh, "completed", nil, nil, hasLoopMarker(run.dir, run.round), generationMarker(run.dir, run.round), loopHistory(run.dir, run.round, run.state.FreshSessions))
			}
		}
		return e.emitApply(run, o, seen)
	}
	if run.state.TurnHooks {
		return e.waitHooked(ctx, run, companion, left)
	}
	return e.waitUnhooked(ctx, run, companion, left)
}

// waitUnhooked is `agk apply wait` for an applier without turn-state hooks: the
// agent status says when its turn is over. A codex applier whose turn a usage
// limit stopped, as its screen says, is waited for (waitLimit) and then decided
// again.
func (e *Env) waitUnhooked(ctx context.Context, run applyRun, companion string, left time.Duration) int {
	var status string
	var werr error
	var report []byte
	var announced time.Time // the reset this wait already said it waits for
	deadline := e.Now().Add(left)
	for {
		var screen string // of a codex idle that ended the turn
		status, werr = "", nil
		found := false
		if !roundStarted(run.dir, run.round) {
			// Unconfirmed start (a trust prompt, a slow login): a fresh session's
			// idle would read as "turn over". Wait for the round to begin; a first
			// round may also already have ended (completed) or be asking (blocked).
			until := []string{"active", "blocked"}
			if run.round == 1 {
				until = append(until, "completed")
			}
			status, werr, found, left = e.waitSliced(ctx, companion, until, left, reportPath(run.dir, run.round))
			if status == "active" {
				markStarted(run.dir, run.round)
				status = ""
			}
		}
		if !found && werr == nil && status == "" {
			status, screen, werr = e.waitTurnOver(ctx, run, companion, left)
		}
		if werr != nil && !errors.Is(werr, agterm.ErrGone) && !errors.Is(werr, agterm.ErrTimeout) {
			return e.errorf("wait for applier %s: %v", companion, werr)
		}
		// The hooks may report the end of the turn before the file is flushed.
		var err error
		if report, err = readReport(run.dir, run.round); err != nil {
			return e.errorf("%v", err)
		}
		msg, limited := limit.CodexScreen(screen)
		if report != nil || werr != nil || status != "idle" || !limited {
			break
		}
		// The limited turn ran, so the round has started.
		markStarted(run.dir, run.round)
		watch := e.codexLimitWatch(run, companion)
		watch.announced = announced
		out, rest, err := e.waitLimit(ctx, watch, e.codexHit(run.dir, run.round, msg), max(min(left, deadline.Sub(e.Now())), 0))
		if err != nil {
			return e.errorf("%v", err)
		}
		if out != nil {
			return e.applyLimitOutcome(run, out)
		}
		announced, left = watch.announced, rest
		if left <= 0 {
			werr = agterm.ErrTimeout // the worker moved as the budget ran out
			break
		}
	}
	return e.emitApply(run, apply.Decide(run.round, report, status, werr, nil, hasLoopMarker(run.dir, run.round), generationMarker(run.dir, run.round), loopHistory(run.dir, run.round, run.state.FreshSessions)), status)
}

// sendRound is the stdout of `apply send`. Started is set only inside agterm,
// where false means the line was typed but the applier never reported the round
// as started (most likely it sits in the input box); inline output has no
// such field.
type sendRound struct {
	Round   int   `json:"round"`
	Started *bool `json:"started,omitempty"`
}

// waitTurnOver waits up to left for the end of the turn of an applier without
// turn state, or for its report. The status decides, but a codex applier's can
// read idle for a moment mid-turn: its idle counts only once the screen
// confirms it, and an active sends the wait back to the turn's end. screen is
// the one that confirmed an idle, empty otherwise.
func (e *Env) waitTurnOver(ctx context.Context, run applyRun, companion string, left time.Duration) (status, screen string, err error) {
	path := reportPath(run.dir, run.round)
	confirm := codexIdleConfirmer(run.state.Worker.Harness)
	// Waits that succeed take time too: one deadline bounds them all.
	deadline := e.Now().Add(left)
	for {
		status, err, _, left = e.waitSliced(ctx, companion, []string{"completed", "blocked", "idle"}, left, path)
		if err != nil || status != "idle" || confirm == nil {
			return status, "", err
		}
		left = min(left, deadline.Sub(e.Now()))
		status, err, left = e.confirmIdle(ctx, companion, confirm, left, func() bool { return fileExists(path) })
		if err != nil || status != "active" {
			return status, confirm.watch.prev, err
		}
		if left = min(left, deadline.Sub(e.Now())); left <= 0 {
			return "", "", agterm.ErrTimeout
		}
	}
}

// ApplySend implements `agk apply send <run-dir> (<file> | --stdin) [--fresh] [--timeout SECONDS]`.
func (e *Env) ApplySend(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("agk apply send", flag.ContinueOnError)
	fs.SetOutput(e.Stderr)
	stdin := fs.Bool("stdin", false, "read the message from stdin")
	fresh := fs.Bool("fresh", false, "start the round in a new session of the pi applier")
	timeout := fs.Int("timeout", defaultApplySend, "seconds to wait for the applier's turn to end")
	pos, code, ok := parseInterleaved(fs, args)
	if !ok {
		return code
	}
	if (*stdin && len(pos) != 1) || (!*stdin && len(pos) != 2) {
		return e.errorf("usage: agk apply send <run-dir> (<file> | --stdin) [--fresh] [--timeout SECONDS]")
	}
	if *timeout <= 0 {
		return e.errorf("--timeout must be a positive number of seconds, got %d", *timeout)
	}
	run, err := loadApplyRun(pos[0])
	if err != nil {
		return e.errorf("%v", err)
	}
	if *fresh {
		if run.state.Worker.Harness != config.Pi {
			return e.errorf("--fresh needs a pi applier")
		}
		if !run.state.FreshSessions {
			return e.errorf("the run does not support fresh sessions and must be started again")
		}
	}
	e.armBeat(run.state.Autopilot, run.state.AutopilotSession)
	e.beatNow(ctx)
	var msg []byte
	if *stdin {
		msg, err = io.ReadAll(e.Stdin)
	} else {
		msg, err = os.ReadFile(pos[1])
	}
	if err != nil {
		return e.errorf("read message: %v", err)
	}
	if strings.TrimSpace(string(msg)) == "" {
		return e.errorf("the message is empty")
	}
	companion, err := readCompanion(run.dir)
	if err != nil {
		return e.errorf("%v", err)
	}
	k := run.round + 1
	report := filepath.Join(rundir.RoundDir(run.dir, k), apply.ReportFile)
	var prompt string
	if *fresh {
		prompt, err = apply.FreshPrompt(k, run.state.Change, string(msg), report, run.state.Notes)
	} else {
		prompt, err = apply.FixPrompt(k, string(msg), report, run.state.Notes, inlineRules(run.state.Worker))
	}
	if err != nil {
		return e.errorf("render prompt: %v", err)
	}
	if err := initRound(run.dir, k, prompt, "", ""); err != nil {
		return e.errorf("%v", err)
	}
	promptPath := filepath.Join(rundir.RoundDir(run.dir, k), "prompt.md")
	if *fresh {
		if err := fsx.ReplaceFile(filepath.Join(rundir.RoundDir(run.dir, k), freshMarkerFile), nil, 0o644); err != nil {
			return e.errorf("%v", err)
		}
	}
	line := kickoff(promptPath)
	if *fresh && companion != "" {
		// Inside agterm the line is the extension command: it starts the new
		// session and sends the kickoff line to it. Headless, the kickoff line
		// is the prompt itself.
		line = "/agk-fresh " + promptPath
	}
	if companion == "" {
		driver, err := e.Driver(run.state.Worker.Harness)
		if err != nil {
			return e.errorf("%v", err)
		}
		files := applierPaths(run.dir, run.state.Worker.Harness)
		code := e.headlessRound(ctx, driver, run.dir, run.root, k, run.state, files, line, *fresh)
		if c := e.printJSON(sendRound{Round: k}); c != ExitOK {
			return c
		}
		return code
	}
	// A codex applier's status can stay wrong for good; its current round's
	// report on disk plus a settled screen ends its turn too. Without a report
	// an applier that went quiet may be stuck or asking, so the status rule stays.
	curReport := filepath.Join(rundir.RoundDir(run.dir, run.round), apply.ReportFile)
	settle := codexSettler(run.state.Worker.Harness, fmt.Sprintf("round %d", run.round), func() bool { return fileExists(curReport) })
	var opts *typeOpts
	if run.state.TurnHooks {
		// The recorded turn state ends the turn-over wait (a native applier's
		// status can stay active) and, with the kickoff hook, shows the start.
		opts = &typeOpts{
			over: func() bool { return turnOver(run.dir, run.round) },
			started: func() bool {
				_, _, ok := readTurnOf(run.dir, k)
				return ok || fileExists(reportPath(run.dir, k))
			},
		}
	}
	started, err := e.typeWhenIdleIf(ctx, applierWorker, companion, line, fmt.Sprintf("round %d", k), time.Duration(*timeout)*time.Second, time.Time{}, settle, opts)
	if err != nil {
		rollbackRound(run.dir, run.round, k, e.Stderr)
		return e.errorf("%v", err)
	}
	if started {
		markStarted(run.dir, k)
	}
	e.renameCompanion(ctx, applierWorker, companion, companionName(run.state.Change, run.state.Worker.Harness, "apply", k, run.state.Autopilot))
	return e.printJSON(sendRound{Round: k, Started: &started})
}

// ApplyClose implements `agk apply close <run-dir>`.
func (e *Env) ApplyClose(ctx context.Context, args []string) int {
	if len(args) != 1 {
		return e.errorf("usage: agk apply close <run-dir>")
	}
	run, err := loadApplyRun(args[0])
	if err != nil {
		return e.errorf("%v", err)
	}
	return e.closeCompanion(ctx, run.dir)
}
