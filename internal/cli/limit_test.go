package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/agterm/agtermtest"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// limitClock is a companion with one agent status on a scripted clock: a Wait
// for that status answers it, any other wait spends its timeout. The clock
// moves in no other way.
type limitClock struct {
	*agtermtest.Fake
	now    time.Time
	status string
	gone   bool
	typed  []string
	typeAt []time.Time
	// onType runs after a line is typed; onSleep after a wait spent its time.
	onType  func(line string)
	onSleep func()
}

func (c *limitClock) Wait(ctx context.Context, target string, until []string, timeout time.Duration) (string, error) {
	_, _ = c.Fake.Wait(ctx, target, until, timeout)
	if c.gone {
		return "", agterm.ErrGone
	}
	if slices.Contains(until, c.status) {
		return c.status, nil
	}
	c.now = c.now.Add(timeout)
	if c.onSleep != nil {
		c.onSleep()
	}
	return "", agterm.ErrTimeout
}

// newLimitClock puts h on a scripted clock that starts at now, with a companion
// whose turn is over (idle) and which picks a typed line up at once.
func newLimitClock(h *tenv, now time.Time) *limitClock {
	c := &limitClock{Fake: h.ctl, now: now, status: "idle"}
	h.env.Now = func() time.Time { return c.now }
	h.env.Ctl = c
	h.ctl.OnType = func(_, text string) {
		c.typed = append(c.typed, text)
		c.typeAt = append(c.typeAt, c.now)
		// The worker picks the line up.
		c.status = "active"
		if c.onType != nil {
			c.onType(text)
		}
	}
	pollSlice = time.Minute
	return c
}

var limitT0 = time.Date(2026, 12, 24, 18, 30, 0, 0, time.FixedZone("", 2*3600))

// limitRig drives waitLimit directly on a review run at round 1.
type limitRig struct {
	t     *testing.T
	h     *tenv
	c     *limitClock
	dir   string
	hit   limitHit
	holds bool // what current answers
	moved bool // what done answers
	w     limitWatch
}

func newLimitRig(t *testing.T, resetsIn time.Duration) *limitRig {
	t.Helper()
	h := newHarness(t, true)
	r := &limitRig{t: t, h: h, c: newLimitClock(h, limitT0), dir: idir(t), hit: limitHit{limitT0.Add(resetsIn)}, holds: true}
	r.w = limitWatch{
		worker: reviewerWorker, companion: "C-1", dir: r.dir, round: 1,
		current: func(context.Context) (limitHit, bool) { return r.hit, r.holds },
		done:    func() bool { return r.moved },
		until:   []string{"blocked", "active"},
	}
	return r
}

// wait runs waitLimit for up to left and fails on a hard error.
func (r *limitRig) wait(left time.Duration) (*limitOutcome, time.Duration) {
	r.t.Helper()
	out, rest, err := r.h.env.waitLimit(context.Background(), &r.w, r.hit, left)
	if err != nil {
		r.t.Fatal(err)
	}
	return out, rest
}

// goesOn is a wait that must hand back to the caller's loop.
func (r *limitRig) goesOn(left time.Duration) time.Duration {
	r.t.Helper()
	out, rest := r.wait(left)
	if out != nil {
		r.t.Fatalf("outcome = %+v, want to go on", out)
	}
	return rest
}

func (r *limitRig) want(left time.Duration, status, reason string, resets time.Time) {
	r.t.Helper()
	out, _ := r.wait(left)
	want := ""
	if !resets.IsZero() {
		want = resets.Format(time.RFC3339)
	}
	if out == nil || out.status != status || out.reason != reason || out.resetsAt != want {
		r.t.Fatalf("outcome = %+v, want %s %s %q", out, status, reason, want)
	}
}

// line is what agk types after the reset.
func (r *limitRig) line() string {
	return "The usage limit has reset. Continue round 1 where you stopped, do not repeat finished work. The instructions are in " +
		filepath.Join(r.dir, "rounds", "1", "prompt.md") + "\r"
}

func (r *limitRig) wantTyped(at ...time.Time) {
	r.t.Helper()
	if len(r.c.typed) != len(at) {
		r.t.Fatalf("typed %q at %v, want %d lines", r.c.typed, r.c.typeAt, len(at))
	}
	for i, when := range at {
		if r.c.typed[i] != r.line() {
			r.t.Fatalf("typed %q, want %q", r.c.typed[i], r.line())
		}
		if !r.c.typeAt[i].Equal(when) {
			r.t.Fatalf("line %d typed at %v, want %v", i+1, r.c.typeAt[i], when)
		}
	}
}

// stopped puts the worker back: its turn is over and the limit still holds.
func (r *limitRig) stopped() { r.c.status = "idle" }

func TestLimitWithoutAResetTimeNeedsTheUser(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.hit = limitHit{}
	r.want(time.Hour, "needs-human", "limit", time.Time{})
	r.wantTyped()
	if !r.c.now.Equal(limitT0) {
		t.Fatalf("nothing to wait for, yet waited until %v", r.c.now)
	}
}

func TestLimitRoundMovedBeforeItNeedsTheUser(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.hit, r.moved = limitHit{}, true
	r.goesOn(time.Hour)
	r.wantTyped()
}

func TestLimitTimeoutBeforeTheReset(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.want(time.Minute, "running", "limit", r.hit.ResetsAt)
	r.wantTyped()
	if !r.c.now.Equal(limitT0.Add(time.Minute)) {
		t.Fatalf("waited until %v", r.c.now)
	}
	if got := r.h.err.String(); !strings.Contains(got, "usage limit") || !strings.Contains(got, "2026-12-24T19:30:00+02:00") {
		t.Fatalf("stderr = %q", got)
	}
}

func TestLimitSaysOnceThatItWaits(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.c.status = "active" // the worker moves at once, and stops on the same limit again
	r.goesOn(time.Hour)
	r.goesOn(time.Hour)
	if n := strings.Count(r.h.err.String(), "usage limit"); n != 1 {
		t.Fatalf("stderr = %q", r.h.err)
	}
}

func TestLimitWorkerActiveBeforeTheReset(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.c.status = "active"
	if rest := r.goesOn(2 * time.Hour); rest != 2*time.Hour {
		t.Fatalf("rest = %v", rest)
	}
	r.wantTyped()
}

func TestLimitRoundMovedBeforeTheReset(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.c.onSleep = func() { r.moved = true } // the report appears
	pollSlice = 5 * time.Second
	r.goesOn(2 * time.Hour)
	r.wantTyped()
	if got := r.c.now.Sub(limitT0); got > 10*time.Second {
		t.Fatalf("noticed after %v", got)
	}
}

func TestLimitRoundMovedInTheLastSlice(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.c.onSleep = func() { r.moved = true }
	r.goesOn(time.Minute)
}

func TestLimitLineThreeMinutesAfterTheReset(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	due := r.hit.ResetsAt.Add(3 * time.Minute)
	r.want(due.Sub(limitT0)-time.Second, "running", "limit", r.hit.ResetsAt)
	r.wantTyped()
	r.goesOn(time.Hour)
	r.wantTyped(due)
	if got := r.h.err.String(); !strings.Contains(got, "line 1") {
		t.Fatalf("stderr = %q", got)
	}
}

func TestLimitSleptHostIsSeen(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	// The host sleeps through the reset during the first slice.
	r.c.onSleep = func() { r.c.now, r.c.onSleep = limitT0.Add(2*time.Hour), nil }
	r.goesOn(10 * time.Hour)
	r.wantTyped(limitT0.Add(2 * time.Hour))
}

func TestLimitLineAtOnceWhenTheResetIsLongPast(t *testing.T) {
	r := newLimitRig(t, -2*time.Hour)
	r.goesOn(time.Hour)
	r.wantTyped(limitT0)
	if strings.Contains(r.h.err.String(), "waiting") {
		t.Fatalf("nothing to wait for: %q", r.h.err)
	}
}

func TestLimitThreeLinesTenMinutesApartThenTheUser(t *testing.T) {
	r := newLimitRig(t, -2*time.Hour)
	for range 3 {
		r.goesOn(time.Hour)
		r.stopped()
	}
	r.wantTyped(limitT0, limitT0.Add(10*time.Minute), limitT0.Add(20*time.Minute))
	// Ten minutes after the third line it is the user's turn.
	r.want(9*time.Minute, "running", "limit", r.hit.ResetsAt)
	r.want(time.Hour, "needs-human", "limit", r.hit.ResetsAt)
	if !r.c.now.Equal(limitT0.Add(30 * time.Minute)) {
		t.Fatalf("gave up at %v", r.c.now.Sub(limitT0))
	}
	r.wantTyped(limitT0, limitT0.Add(10*time.Minute), limitT0.Add(20*time.Minute))
}

func TestLimitLaterResetStartsANewCount(t *testing.T) {
	r := newLimitRig(t, -2*time.Hour)
	for range 3 {
		r.goesOn(time.Hour)
		r.stopped()
	}
	// The worker ran for hours and hit the next limit.
	r.c.now = limitT0.Add(4 * time.Hour)
	r.hit = limitHit{limitT0.Add(6 * time.Hour)}
	r.goesOn(5 * time.Hour)
	r.stopped()
	r.goesOn(time.Hour)
	at := limitT0.Add(6*time.Hour + 3*time.Minute)
	r.wantTyped(limitT0, limitT0.Add(10*time.Minute), limitT0.Add(20*time.Minute), at, at.Add(10*time.Minute))
}

// A limit that resets earlier than the recorded one (the user lifted a weekly
// limit and hit a shorter one) is waited for until its own reset.
func TestLimitEarlierResetIsWaitedForAsItSays(t *testing.T) {
	r := newLimitRig(t, 72*time.Hour)
	r.want(time.Minute, "running", "limit", r.hit.ResetsAt)
	r.hit = limitHit{limitT0.Add(time.Hour)}
	r.goesOn(2 * time.Hour)
	r.wantTyped(limitT0.Add(time.Hour + 3*time.Minute))
}

func TestLimitRecordSurvivesTheWait(t *testing.T) {
	r := newLimitRig(t, -2*time.Hour)
	r.goesOn(time.Hour)
	var rec limitRecord
	if have, err := rundir.ReadJSON(rundir.RoundDir(r.dir, 1), limitFile, &rec); err != nil || !have {
		t.Fatalf("limit.json: %v %v", have, err)
	}
	if rec.ResetsAt != "2026-12-24T16:30:00+02:00" || rec.Lines != 1 || rec.SeenAt == "" || rec.LastLine == "" {
		t.Fatalf("limit.json = %+v", rec)
	}
}

// A codex reviewer seen limited while its status is still active: active is no
// news there, only the turn's end or the round's files are.
func TestLimitActiveStatusOfASettledScreen(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.c.status = "active"
	r.w.until = []string{"blocked", "completed", "idle"}
	r.w.settle = newSettler("its output file", func() bool { return r.holds })
	r.c.TextOut = "■ You’ve hit your usage limit.\n"
	r.want(30*time.Minute, "running", "limit", r.hit.ResetsAt)
	r.wantTyped()
	// The line falls due while the status never left active: the settled screen
	// ends the turn.
	r.goesOn(time.Hour)
	if len(r.c.typed) != 1 || r.c.typed[0] != r.line() {
		t.Fatalf("typed %q", r.c.typed)
	}
	// The status turning idle instead goes on at once.
	r.c.status = "idle"
	r.hit = limitHit{limitT0.Add(9 * time.Hour)}
	r.goesOn(10 * time.Hour)
}

func TestLimitLineDroppedWhenTheLimitNoLongerHolds(t *testing.T) {
	for name, change := range map[string]func(r *limitRig){
		"worker started": func(r *limitRig) { r.holds = false },
		"round finished": func(r *limitRig) { r.moved = true },
		"different limit": func(r *limitRig) {
			r.w.current = func(context.Context) (limitHit, bool) { return limitHit{limitT0}, true }
		},
	} {
		r := newLimitRig(t, -2*time.Hour)
		// The change lands between the due time and the line.
		r.w.until = []string{"blocked"}
		change(r)
		r.goesOn(time.Hour)
		r.wantTyped()
		var rec limitRecord
		if _, err := rundir.ReadJSON(rundir.RoundDir(r.dir, 1), limitFile, &rec); err != nil || rec.Lines != 0 {
			t.Errorf("%s: limit.json = %+v %v", name, rec, err)
		}
	}
}

func TestLimitPermissionPrompt(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.c.status = "blocked"
	out, _ := r.wait(time.Hour)
	if out == nil || out.status != "needs-human" || out.reason != "permission" || out.resetsAt != "" || out.agentStatus != "blocked" {
		t.Fatalf("outcome = %+v", out)
	}
	r.wantTyped()
}

func TestLimitCompanionGone(t *testing.T) {
	for _, resetsIn := range []time.Duration{time.Hour, -2 * time.Hour} {
		r := newLimitRig(t, resetsIn)
		r.c.gone = true
		r.want(time.Hour, "cancelled", "", time.Time{})
		r.wantTyped()
	}
}

func TestLimitSpentBudget(t *testing.T) {
	r := newLimitRig(t, -2*time.Hour)
	r.want(0, "running", "limit", r.hit.ResetsAt)
	r.wantTyped()
}

func TestLimitWaitKeepsTheAutopilotLine(t *testing.T) {
	r := newLimitRig(t, time.Hour)
	r.h.env.autopilotOn(context.Background(), "SELF")
	r.h.env.armBeat(true, "SELF")
	r.h.env.beatNow(context.Background())
	r.c.Calls = nil
	r.want(10*time.Minute, "running", "limit", r.hit.ResetsAt)
	if n := lineSets(r.h); n < 8 {
		t.Fatalf("%d beats in a 10 minute wait", n)
	}
}

func limitRecordOf(resets, seen time.Time, lines int, last time.Time) limitRecord {
	return limitRecord{ResetsAt: resets.Format(time.RFC3339), SeenAt: seen.Format(time.RFC3339Nano), Lines: lines, LastLine: last.Format(time.RFC3339Nano)}
}

// The recorded reset of a codex limit is used again for the same time of day,
// however late the message is read.
func TestCodexHitKeepsTheRecordedReset(t *testing.T) {
	riga, err := time.LoadLocation("Europe/Riga")
	if err != nil {
		t.Fatal(err)
	}
	at := func(d, h, min int) time.Time { return time.Date(2026, 12, d, h, min, 0, 0, riga) }
	h := newHarness(t, true)
	dir := idir(t)
	prompt := filepath.Join(rundir.RoundDir(dir, 1), "prompt.md")
	if err := os.Chtimes(prompt, at(24, 18, 26), at(24, 18, 26)); err != nil {
		t.Fatal(err)
	}
	now := at(24, 21, 0)
	h.env.Now = func() time.Time { return now }
	const msg = "■ You’ve hit your usage limit. Try again at 7:28 PM."
	// No record: counted from the start of the round, so it has just passed.
	if got := h.env.codexHit(dir, 1, msg); !got.ResetsAt.Equal(at(24, 19, 28)) {
		t.Fatalf("first read = %v", got.ResetsAt)
	}
	// A line typed at 21:00 never started; the same message is read again, later
	// that night and the next day.
	writeLimitRecord(dir, 1, limitRecordOf(at(24, 19, 28), at(24, 21, 0), 1, at(24, 21, 0)))
	for _, later := range []time.Time{at(24, 21, 10), at(25, 9, 0)} {
		now = later
		if got := h.env.codexHit(dir, 1, msg); !got.ResetsAt.Equal(at(24, 19, 28)) {
			t.Fatalf("read at %v = %v", later, got.ResetsAt)
		}
	}
	// A different time was printed after the line: counted from there.
	if got := h.env.codexHit(dir, 1, "■ … try again at 1:00 AM."); !got.ResetsAt.Equal(at(25, 1, 0)) {
		t.Fatalf("a new message = %v", got.ResetsAt)
	}
	// A message with a date needs no anchor, one without a time gives none.
	if got := h.env.codexHit(dir, 1, "■ … try again at Dec 27th, 2026 2:13 AM."); !got.ResetsAt.Equal(at(27, 2, 13)) {
		t.Fatalf("dated = %v", got.ResetsAt)
	}
	if got := h.env.codexHit(dir, 1, "■ … or try again later."); !got.ResetsAt.IsZero() {
		t.Fatalf("no time = %v", got.ResetsAt)
	}
}
