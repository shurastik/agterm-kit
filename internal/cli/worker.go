package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/fsx"
	"github.com/shurastik/agterm-kit/internal/rundir"
	"github.com/shurastik/agterm-kit/internal/termsafe"
)

// Plumbing shared by the two interactive workers (applier and reviewer): the
// start handshake, the round-started marker, sliced waits and typing a line
// once the worker's turn is over.

const (
	startedFile    = "started"        // in rounds/<k>/: the round was seen active
	startHandshake = 60 * time.Second // companion must report a status by then
	handshakeLines = 20               // screen lines shown when it does not
	sendHandshake  = 30 * time.Second // a typed line must turn the status active by then

	// sendFirstHandshake is how long a typed line gets to turn the status
	// active before agk looks at the screen and, if the line sits unsent in
	// the input box, types one Enter on its own.
	sendFirstHandshake = 10 * time.Second
	// statusCheck bounds the "what is the status now" query before that Enter.
	statusCheck = time.Second
)

// workerRole names a worker in messages.
type workerRole struct {
	name    string // "applier"
	restart string // what to do when its companion is gone
}

var (
	applierWorker  = workerRole{"applier", "start a new apply run"}
	reviewerWorker = workerRole{"reviewer", "start a new review"}
)

// autopilotPrefix marks the name of an autopilot run's companion.
const autopilotPrefix = "🤖 "

// autopilotTint is the sidebar icon color of an autopilot run's companion.
const autopilotTint = "purple"

// companionName is the sidebar name of a worker companion: <harness>-<kind> r<round>,
// prefixed with "<change> · " when the change is known, and with a robot for
// an autopilot run. The name reaches agtermctl as its own argv element, so the
// separator needs no quoting.
func companionName(change, harness, kind string, round int, autopilot bool) string {
	name := fmt.Sprintf("%s-%s r%d", harness, kind, round)
	if change != "" {
		name = change + " · " + name
	}
	if autopilot {
		name = autopilotPrefix + name
	}
	return name
}

// tintCompanion tints the icon of a new autopilot companion. The tint is
// cosmetic, so a failure is a warning and changes nothing else.
func (e *Env) tintCompanion(ctx context.Context, w workerRole, id string) {
	if err := e.Ctl.Tint(ctx, id, autopilotTint); err != nil {
		fmt.Fprintf(e.Stderr, "agk: warning: tint %s %s: %v\n", w.name, id, err)
	}
}

// renameCompanion renames a worker's companion after a round was typed into
// it. The name is cosmetic and the round already reached the worker, so a
// failure is a warning and changes nothing else.
func (e *Env) renameCompanion(ctx context.Context, w workerRole, id, name string) {
	if err := e.Ctl.Rename(ctx, id, name); err != nil {
		fmt.Fprintf(e.Stderr, "agk: warning: rename %s %s: %v\n", w.name, id, err)
	}
}

// markStarted records that round k was seen active, so a later idle status
// means its turn is over rather than not begun.
func markStarted(dir string, k int) {
	_ = fsx.ReplaceFile(filepath.Join(rundir.RoundDir(dir, k), startedFile), nil, 0o644)
}

func roundStarted(dir string, k int) bool {
	_, err := os.Stat(filepath.Join(rundir.RoundDir(dir, k), startedFile))
	return err == nil
}

// handshake waits for the new worker to report any agent status. When none
// comes (a trust prompt, a login screen, a bad flag), it shows the last
// screen lines and leaves the companion open for the user.
func (e *Env) handshake(ctx context.Context, w workerRole, id string) bool {
	_, err := e.Ctl.Wait(ctx, id, []string{"active", "completed", "blocked"}, startHandshake)
	if err == nil {
		return true
	}
	fmt.Fprintf(e.Stderr, "agk: warning: %s %s did not start (%v); it is waiting in its companion:\n", w.name, id, err)
	if !errors.Is(err, agterm.ErrGone) {
		if screen, terr := e.Ctl.Text(ctx, id, handshakeLines); terr == nil {
			tw := termsafe.NewWriter(e.Stderr)
			io.WriteString(tw, strings.TrimRight(screen, "\n")+"\n")
		}
	}
	return false
}

// pollSlice is how long one status wait lasts before the state on disk is
// checked again: files decide even when a harness's agent-status hooks never
// fire.
var pollSlice = 5 * time.Second

// waitPolling waits up to left for one of until, in pollSlice slices,
// returning early with found when done reports true between slices. It
// returns the unused budget; the time done takes, read off Env.Now, is spent
// like a slice. The budget is checked before done: a file that already exists
// must not hide a spent budget from the caller.
func (e *Env) waitPolling(ctx context.Context, companion string, until []string, left time.Duration, done func() bool) (status string, err error, found bool, rest time.Duration) {
	for {
		e.beatNow(ctx)
		slice := min(pollSlice, left)
		status, err = e.Ctl.Wait(ctx, companion, until, slice)
		if !errors.Is(err, agterm.ErrTimeout) {
			return status, err, false, left
		}
		left -= slice
		if left <= 0 {
			return "", err, false, 0
		}
		// done may take real time (a screen read): it spends the budget too.
		t0 := e.Now()
		ok := done()
		left -= e.Now().Sub(t0)
		if ok {
			return "", nil, true, max(left, 0)
		}
		if left <= 0 {
			return "", err, false, 0
		}
	}
}

// waitSliced is waitPolling until the file at path exists.
func (e *Env) waitSliced(ctx context.Context, companion string, until []string, left time.Duration, path string) (string, error, bool, time.Duration) {
	return e.waitPolling(ctx, companion, until, left, func() bool {
		_, err := os.Stat(path)
		return err == nil
	})
}

// errPrompt marks a typeWhenIdle refusal because a permission prompt is open.
var errPrompt = errors.New("permission prompt open")

// idleError is a typeWhenIdle refusal: msg for the user, kind (agterm.ErrGone,
// agterm.ErrTimeout or errPrompt) for callers that act on it.
type idleError struct {
	kind error
	msg  string
}

func (e *idleError) Error() string { return e.msg }
func (e *idleError) Unwrap() error { return e.kind }

// settleLines is how many screen lines a settle check reads; dialogLines is
// how many of them, counted from the last non-blank one, are searched for a
// codex dialog.
const (
	settleLines = 40
	dialogLines = 12
)

// codexDialogMarkers are the footers of the codex dialogs that wait for the
// user (the same set agterm's codex hook watches), matched case-insensitively.
// Typing into one would answer it.
var codexDialogMarkers = []string{
	"press enter to confirm",
	"enter to submit answer",
	"enter to submit all",
	"allow command?",
}

// codexWorkingMarkers are the markers of codex's working indicator, matched
// case-insensitively. They say the turn is still going, whatever the status says.
var codexWorkingMarkers = []string{
	"esc to interrupt",
}

// screenTail returns the last dialogLines lines of screen, trailing blank
// lines not counted, lower-cased.
func screenTail(screen string) string {
	lines := strings.Split(strings.TrimRight(screen, " \t\r\n"), "\n")
	if len(lines) > dialogLines {
		lines = lines[len(lines)-dialogLines:]
	}
	return strings.ToLower(strings.Join(lines, "\n"))
}

// screenWatch is the shared screen-read helper of the settler and the
// idleConfirmer: it reads the companion's screen and reports whether it is
// identical to the previous read, one poll slice apart.
type screenWatch struct {
	prev     string
	havePrev bool
}

// reset forgets the previous screen: the next read only records one.
func (w *screenWatch) reset() { w.prev, w.havePrev = "", false }

// read reads the companion's screen and reports whether it is identical to
// the previous read. On a read error it forgets the previous screen.
func (w *screenWatch) read(ctx context.Context, ctl agterm.Ctl, companion string) (screen string, same bool, err error) {
	screen, err = ctl.Text(ctx, companion, settleLines)
	if err != nil {
		w.reset()
		return "", false, err
	}
	same = w.havePrev && screen == w.prev
	w.prev, w.havePrev = screen, true
	return screen, same, nil
}

// settler decides, for a codex worker whose agterm status never reports the
// end of its turn, that the turn is over anyway: the round's outcome is on
// disk (evidence), the screen has not changed since the previous check and it
// shows no codex dialog. It holds the previous screen, so successive checks
// must be one poll slice apart.
type settler struct {
	what     string      // the evidence, named for the warning ("round 1")
	evidence func() bool // the round's outcome is on disk
	watch    screenWatch
}

func newSettler(what string, evidence func() bool) *settler {
	return &settler{what: what, evidence: evidence}
}

// reset forgets the previous screen: the next check only records one.
func (s *settler) reset() { s.watch.reset() }

// check reports whether the turn looks over. Without evidence, or when the
// screen cannot be read, it forgets the previous screen and reports false, so
// the status rule stays.
func (s *settler) check(ctx context.Context, ctl agterm.Ctl, companion string) bool {
	if !s.evidence() {
		s.watch.reset()
		return false
	}
	screen, same, err := s.watch.read(ctx, ctl, companion)
	if err != nil {
		return false
	}
	return same && !hasDialog(screen)
}

// codexSettler is the settler of a worker started with harnessName, or nil for
// every harness but codex: claude workers learn their turn ends from agk's own
// hooks, and a claude applier paused with background work in flight can have a
// still screen while its turn is not over.
func codexSettler(harnessName, what string, evidence func() bool) *settler {
	if harnessName != config.Codex {
		return nil
	}
	return newSettler(what, evidence)
}

// idleConfirmer confirms that a codex worker's idle status is the end of its
// turn, not a mid-turn flicker: two screen reads one poll slice apart are
// identical and their last lines carry neither a codex dialog nor codex's
// working indicator. It needs no evidence and is nil for every harness but
// codex.
type idleConfirmer struct {
	watch screenWatch
}

func newIdleConfirmer() *idleConfirmer {
	return &idleConfirmer{}
}

// codexIdleConfirmer is the idleConfirmer of a worker started with
// harnessName, or nil for every harness but codex.
func codexIdleConfirmer(harnessName string) *idleConfirmer {
	if harnessName != config.Codex {
		return nil
	}
	return newIdleConfirmer()
}

// check reports whether the screen confirms the turn is over. A screen that
// cannot be read confirms: it cannot say the turn is not over.
func (c *idleConfirmer) check(ctx context.Context, ctl agterm.Ctl, companion string) bool {
	screen, same, err := c.watch.read(ctx, ctl, companion)
	if err != nil {
		return true
	}
	return same && !hasDialog(screen) && !hasWorking(screen)
}

// confirmIdle follows a codex worker whose status reads idle while its round
// has no outcome on disk: it waits, up to left, for the status to change, for
// outcome to report true or for c to confirm the idle on the screen, checking
// the last two between slices. It returns idle when the idle stands (the
// outcome is there or the screen confirms the end of the turn), else the new
// status or the wait's error, and the unused budget.
func (e *Env) confirmIdle(ctx context.Context, companion string, c *idleConfirmer, left time.Duration, outcome func() bool) (string, error, time.Duration) {
	if outcome() {
		return "idle", nil, left
	}
	if left <= 0 {
		return "", agterm.ErrTimeout, 0
	}
	c.watch.reset()
	end := e.Now().Add(left)
	status, err, found, rest := e.waitPolling(ctx, companion, []string{"active", "completed", "blocked"}, left, func() bool {
		if outcome() {
			return true
		}
		// The screen read stays inside the budget. One that the budget cut
		// short says nothing about the screen, so it confirms nothing.
		cctx, cancel := context.WithTimeout(ctx, end.Sub(e.Now()))
		defer cancel()
		return c.check(cctx, e.Ctl, companion) && cctx.Err() == nil
	})
	if found {
		status = "idle"
	}
	return status, err, rest
}

// fileExists reports whether path exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// hasDialog reports whether the last dialogLines lines of screen, trailing
// blank lines not counted, carry a codex dialog marker.
func hasDialog(screen string) bool {
	tail := screenTail(screen)
	for _, m := range codexDialogMarkers {
		if strings.Contains(tail, m) {
			return true
		}
	}
	return false
}

// hasWorking reports whether the last dialogLines lines of screen carry codex's
// working indicator.
func hasWorking(screen string) bool {
	tail := screenTail(screen)
	for _, m := range codexWorkingMarkers {
		if strings.Contains(tail, m) {
			return true
		}
	}
	return false
}

// knownStatuses are the agent statuses a warning may name.
var knownStatuses = []string{"active", "completed", "idle", "blocked"}

// currentStatus asks agterm for the worker's status right now. It returns ""
// when there is none to report (a timeout, an error, an unknown word); only a
// gone companion is an error.
func (e *Env) currentStatus(ctx context.Context, companion string) (string, error) {
	status, err := e.Ctl.Wait(ctx, companion, knownStatuses, statusCheck)
	if errors.Is(err, agterm.ErrGone) {
		return "", err
	}
	if err != nil || !slices.Contains(knownStatuses, status) {
		return "", nil
	}
	return status, nil
}

// typeWhenIdle types line into the worker's companion once its turn is over
// and no permission prompt is open, waiting up to timeout. what names the
// typed work ("round 2") for the warning when the worker does not report it
// as started. started tells whether the active handshake saw the worker pick
// the line up; a non-zero deadline caps that handshake at what is left of it.
//
// A nil settle waits for the status alone. With one (codex workers only), the
// wait runs in pollSlice slices over the same budget and the same statuses, so
// the status still decides first, and settle is checked between slices: when
// it reports the turn over, the line is typed anyway, with a warning. A
// refusal returns an error and types nothing.
func (e *Env) typeWhenIdle(ctx context.Context, w workerRole, companion, line, what string, timeout time.Duration, deadline time.Time, settle *settler) (started bool, err error) {
	return e.typeWhenIdleIf(ctx, w, companion, line, what, timeout, deadline, settle, nil)
}

// typeOpts tunes typeWhenIdleIf for a claude applier that records its turn
// state; every field is optional.
type typeOpts struct {
	// guard is checked after the turn-over wait, right before the line is
	// typed: false means the reason for typing is gone, and nothing is typed.
	guard func() bool
	// over reports that turn.json records the applier's turn as stopped with
	// nothing in flight. The turn then counts as over whatever the agent status
	// says (a native applier's status can stay active); a permission prompt
	// still refuses.
	over func() bool
	// started reports file evidence that the typed line started a turn (a turn
	// state of the new turn, or its report). When the status was already
	// active at typing, only this confirms the start.
	started func() bool
}

// errGuard marks a typeWhenIdleIf refusal because the guard no longer held.
var errGuard = errors.New("guard no longer holds")

// typeWhenIdleIf is typeWhenIdle with a guard: checked after the turn-over
// wait, right before the line is typed, it returns false when the reason for
// typing is gone, and nothing is typed (error kind errGuard).
func (e *Env) typeWhenIdleIf(ctx context.Context, w workerRole, companion, line, what string, timeout time.Duration, deadline time.Time, settle *settler, opts *typeOpts) (started bool, err error) {
	if opts == nil {
		opts = &typeOpts{}
	}
	guard := opts.guard
	activeBefore := false
	until := []string{"completed", "blocked", "idle"}
	busy := &idleError{agterm.ErrTimeout, fmt.Sprintf("the %s %s is busy: its turn did not end within %d s", w.name, companion, int(timeout/time.Second))}
	var status string
	var settled bool
	// wctx bounds every agtermctl call of the fallback (the waits, the screen
	// reads, the last status query) by the effective deadline: start + timeout,
	// or the caller's deadline when that is earlier.
	wctx, end := ctx, time.Time{}
	switch {
	case settle == nil && opts.over != nil:
		// The recorded turn end is the evidence, whenever it lands: checked now
		// and between the slices of the wait. Only a prompt or a gone companion
		// still refuses.
		recorded := opts.over()
		if !recorded {
			status, err, recorded, _ = e.waitPolling(ctx, companion, until, timeout, opts.over)
		}
		if recorded && err == nil && status == "" {
			cur, cerr := e.currentStatus(ctx, companion)
			if cerr != nil {
				err = agterm.ErrGone
			} else {
				status = cur
				activeBefore = cur == "active"
				if cur == "" {
					status = "completed"
				}
			}
		}
	case settle == nil && e.beat != nil:
		// An autopilot run keeps its line alive: wait in slices, with a done
		// check that never fires, so the long wait beats like any other.
		status, err, _, _ = e.waitPolling(ctx, companion, until, timeout, func() bool { return false })
	case settle == nil:
		status, err = e.Ctl.Wait(ctx, companion, until, timeout)
	default:
		end = e.Now().Add(timeout)
		if !deadline.IsZero() && deadline.Before(end) {
			end = deadline
		}
		budget := end.Sub(e.Now())
		if budget <= 0 {
			return false, busy
		}
		var cancel context.CancelFunc
		wctx, cancel = context.WithTimeout(ctx, budget)
		defer cancel()
		status, err, settled, _ = e.waitPolling(wctx, companion, until, budget, func() bool {
			return settle.check(wctx, e.Ctl, companion)
		})
		if err != nil && ctx.Err() == nil && wctx.Err() != nil && !errors.Is(err, agterm.ErrGone) {
			err = agterm.ErrTimeout // the deadline cut a call short
		}
	}
	switch {
	case errors.Is(err, agterm.ErrGone):
		return false, &idleError{agterm.ErrGone, fmt.Sprintf("the %s %s is gone; %s", w.name, companion, w.restart)}
	case errors.Is(err, agterm.ErrTimeout):
		return false, busy
	case err != nil:
		return false, fmt.Errorf("wait for %s %s: %v", w.name, companion, err)
	case status == "blocked":
		// A permission prompt is open: typed text would answer it.
		return false, &idleError{errPrompt, fmt.Sprintf("the %s %s waits for the user (permission prompt); answer it in the companion first", w.name, companion)}
	}
	if settled {
		// The status never said the turn was over. One last look at it: a
		// prompt that opened meanwhile still refuses, a turn end that arrived
		// is the ordinary path.
		cur, err := e.currentStatus(wctx, companion)
		switch {
		case err != nil:
			return false, &idleError{agterm.ErrGone, fmt.Sprintf("the %s %s is gone; %s", w.name, companion, w.restart)}
		case !e.Now().Before(end):
			return false, busy // the budget ran out while the screen was read
		case cur == "blocked":
			return false, &idleError{errPrompt, fmt.Sprintf("the %s %s waits for the user (permission prompt); answer it in the companion first", w.name, companion)}
		case cur != "completed" && cur != "idle":
			if cur == "" {
				cur = "no finished turn"
			}
			fmt.Fprintf(e.Stderr, "agk: warning: the %s %s still reports %s, but %s is on disk and its screen has not changed for %d s; treating its turn as over\n",
				w.name, companion, cur, settle.what, int(pollSlice/time.Second))
		}
		settle.reset()
	}
	if guard != nil && !guard() {
		return false, &idleError{errGuard, fmt.Sprintf("the %s %s moved on its own; %s is not typed", w.name, companion, what)}
	}
	if err := e.Ctl.Type(ctx, companion, line+"\r"); err != nil {
		if errors.Is(err, agterm.ErrGone) {
			return false, &idleError{agterm.ErrGone, fmt.Sprintf("the %s %s is gone; %s", w.name, companion, w.restart)}
		}
		return false, fmt.Errorf("type into %s %s: %v", w.name, companion, err)
	}
	startBy := e.Now().Add(sendHandshake)
	if !deadline.IsZero() && deadline.Before(startBy) {
		startBy = deadline
	}
	confirm := func() (string, string) { return e.confirmStart(ctx, companion, line, startBy) }
	if activeBefore && opts.started != nil {
		// The status was active before the line: it cannot confirm the start.
		confirm = func() (string, string) { return e.confirmStartByFiles(ctx, companion, opts.started, startBy) }
	}
	if why, hint := confirm(); why != "" {
		fmt.Fprintf(e.Stderr, "agk: warning: %s %s did not report %s as started: %s; %s\n", w.name, companion, what, why, hint)
		return false, nil
	}
	return true, nil
}

// confirmStartByFiles is confirmStart for a worker whose status was already
// active when the line was typed: only the files (started) confirm, or a status
// that turns active after another one since the line was typed. It polls in
// pollSlice steps until end.
func (e *Env) confirmStartByFiles(ctx context.Context, companion string, started func() bool, end time.Time) (why, hint string) {
	budget := end.Sub(e.Now())
	sawOther := false
	for {
		if started() {
			return "", ""
		}
		if budget <= 0 {
			return "turn.json shows no new turn and there is no report", hintLook
		}
		cur, err := e.currentStatus(ctx, companion)
		switch {
		case err != nil:
			return err.Error(), hintLook
		case cur == "blocked":
			return "the status is \"blocked\"", hintPrompt
		case cur != "" && cur != "active":
			sawOther = true
		case cur == "active" && sawOther:
			return "", ""
		}
		slice := min(pollSlice, budget)
		t0 := e.Now()
		if _, err := e.Ctl.Wait(ctx, companion, []string{"blocked"}, slice); err != nil && !errors.Is(err, agterm.ErrTimeout) {
			return err.Error(), hintLook
		}
		budget -= max(slice, e.Now().Sub(t0))
	}
}

// What the warning tells the user to do, by why the line was not confirmed.
// Enter is advised only when the line is known to sit in the input box: with a
// permission prompt open it could approve the prompt. Once an Enter has been
// typed after the screen was read, the screen no longer proves an unsent line,
// so only the conditional hintLook is left.
const (
	hintInputBox = "the line may still be in its input box: press Enter in the companion"
	hintPrompt   = "the worker shows a permission prompt: look at the companion and answer it deliberately"
	hintLook     = "look at the companion: if the line is still in its input box, press Enter there; if it asks for permission, answer it deliberately"
)

// confirmStart waits until end for the worker to report the line it was just
// typed as started, and returns "" when it did, else why not and a hint for
// the user. It is two steps: a first wait for active, then, only when the turn
// is still over and the line is visible on the screen (so it sits unsent in
// the input box), one Enter typed on its own and a wait for the rest of the
// budget. Nothing is typed when the status is anything else, as an Enter could
// answer a permission prompt.
//
// Every agtermctl call is its own process and takes real time, so the budget
// is read off Env.Now before each step, and all calls run under one context
// that ends with the budget: Text and Type take no timeout of their own and
// Wait rounds its up. Any error here means "not started", never a refusal,
// because the line is typed and the round stays recorded.
func (e *Env) confirmStart(ctx context.Context, companion, line string, end time.Time) (why, hint string) {
	left := func() time.Duration { return end.Sub(e.Now()) }
	if left() <= 0 {
		return "no time left to wait", hintLook
	}
	ctx, cancel := context.WithTimeout(ctx, left())
	defer cancel()

	first := min(sendFirstHandshake, left())
	_, err := e.Ctl.Wait(ctx, companion, []string{"active"}, first)
	if err == nil {
		return "", ""
	}
	if !errors.Is(err, agterm.ErrTimeout) || left() <= 0 {
		return err.Error(), hintLook
	}
	status, err := e.Ctl.Wait(ctx, companion, []string{"active", "completed", "idle", "blocked"}, min(statusCheck, left()))
	if err != nil {
		return err.Error(), hintLook
	}
	switch status {
	case "active":
		return "", ""
	case "completed", "idle":
	case "blocked":
		return "the status is \"blocked\"", hintPrompt
	default:
		return "the status is " + strconv.Quote(status), hintLook
	}
	if left() <= 0 {
		return "no time left to wait", hintLook
	}
	screen, err := e.Ctl.Text(ctx, companion, handshakeLines)
	if err != nil {
		return err.Error(), hintLook
	}
	hint = hintLook
	if lineOnScreen(screen, line) {
		hint = hintInputBox // known to be unsent, until an Enter is typed
		if left() <= 0 {
			return "no time left to wait", hint
		}
		hint = hintLook // the Enter changes what the screen showed
		if err := e.Ctl.Type(ctx, companion, "\r"); err != nil {
			return err.Error(), hint
		}
	}
	if left() <= 0 {
		return "no time left to wait", hint
	}
	status, err = e.Ctl.Wait(ctx, companion, []string{"active", "blocked"}, left())
	switch {
	case err != nil:
		return err.Error(), hint
	case status == "blocked":
		return "the status is \"blocked\"", hintPrompt
	}
	return "", ""
}

// lineOnScreen reports whether line is among the screen's text, ignoring all
// whitespace: codex wraps a long path across rows and indents the next one.
// The screen is read only for this decision and never shown.
func lineOnScreen(screen, line string) bool {
	return strings.Contains(stripSpace(screen), stripSpace(line))
}

func stripSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// rollbackRound takes back round k after its line was never delivered:
// the run's current round returns to prev and the round directory goes.
func rollbackRound(dir string, prev, k int, stderr io.Writer) {
	if err := rundir.SetRound(dir, prev); err != nil {
		fmt.Fprintf(stderr, "agk: warning: %v\n", err)
	}
	os.RemoveAll(rundir.RoundDir(dir, k))
}
