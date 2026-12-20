package cli

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// piHookRun makes a pi apply run directory at round `round` with the given
// max_context (0: unset).
func piHookRun(t *testing.T, round int, maxContext int64) string {
	t.Helper()
	dir := hookRunDir(t, round)
	w := config.Worker{Harness: "pi", Provider: config.Ollama, Model: "m", MaxContext: maxContext}
	if err := rundir.WriteJSON(dir, workerFile, applyState{Worker: w, Change: "c", FreshSessions: true}); err != nil {
		t.Fatal(err)
	}
	return dir
}

// compactionHook runs `agk apply hook compaction <args...>` and returns its
// stdout; it must exit 0 and print nothing to stderr.
func compactionHook(t *testing.T, args ...string) string {
	t.Helper()
	h := newHarness(t, true)
	h.env.Stdin = strings.NewReader("")
	if code := h.env.Main(context.Background(), append([]string{"apply", "hook", "compaction"}, args...)); code != 0 {
		t.Fatalf("hook compaction %q: exit %d", args, code)
	}
	if h.err.Len() != 0 {
		t.Fatalf("hook compaction %q: stderr %q", args, h.err)
	}
	return h.out.String()
}

// compacted reports one compaction of round k.
func compacted(t *testing.T, dir string, k, turns int, chars int64) string {
	t.Helper()
	return compactionHook(t, dir, strconv.Itoa(turns), strconv.FormatInt(chars, 10), kickoffOf(dir, k))
}

func readRecords(t *testing.T, dir string, k int) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(rundir.RoundDir(dir, k), apply.CompactionsFile))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func loopMarked(dir string, k int) bool {
	return exists(filepath.Join(rundir.RoundDir(dir, k), apply.CompactionLoopFile))
}

func TestCompactionHookRecords(t *testing.T) {
	dir := piHookRun(t, 2, 75000)
	if out := compacted(t, dir, 2, 5, 12000); out != "" {
		t.Errorf("stdout = %q", out)
	}
	if got := readRecords(t, dir, 2); got != `{"turns":5,"summary_chars":12000}`+"\n" {
		t.Errorf("records = %q", got)
	}
	compacted(t, dir, 2, 7, 9000)
	if got := readRecords(t, dir, 2); got != `{"turns":5,"summary_chars":12000}`+"\n"+`{"turns":7,"summary_chars":9000}`+"\n" {
		t.Errorf("records = %q", got)
	}
	if loopMarked(dir, 2) || readRecords(t, dir, 1) != "" {
		t.Error("marker or a record of another round")
	}
}

func TestCompactionHookRoundFromTheKickoffWhileASendWaits(t *testing.T) {
	dir := piHookRun(t, 2, 75000) // the run's round file already says 2
	for _, turns := range []int{1, 1, 1} {
		compacted(t, dir, 1, turns, 100)
	}
	if got := readRecords(t, dir, 1); strings.Count(got, "\n") != 3 {
		t.Errorf("round 1 records = %q", got)
	}
	if !loopMarked(dir, 1) || loopMarked(dir, 2) || readRecords(t, dir, 2) != "" {
		t.Error("the record and marker belong to round 1 only")
	}
}

func TestCompactionHookIgnoresOtherInput(t *testing.T) {
	dir := piHookRun(t, 1, 75000)
	other := piHookRun(t, 1, 75000)
	for name, kick := range map[string]string{
		"another run's kickoff": kickoffOf(other, 1),
		"other text":            "please go on",
		"empty":                 "",
		"kickoff plus text":     kickoffOf(dir, 1) + " now",
		"missing round":         kickoffOf(dir, 9),
	} {
		if out := compactionHook(t, dir, "1", "100", kick); out != "" {
			t.Errorf("%s: stdout = %q", name, out)
		}
	}
	if readRecords(t, dir, 1) != "" || exists(rundir.RoundDir(dir, 9)) {
		t.Error("something was recorded")
	}
	// surrounding blanks are trimmed, as for the claude kickoff
	compactionHook(t, dir, "1", "100", "  "+kickoffOf(dir, 1)+"\n")
	if readRecords(t, dir, 1) == "" {
		t.Error("a trimmed kickoff was not recorded")
	}
}

func TestCompactionHookLoop(t *testing.T) {
	type rec struct {
		turns int
		chars int64
	}
	for name, c := range map[string]struct {
		max   int64
		prior []rec
		turns int
		chars int64
		rule  string
	}{
		"compactions every turn":          {75000, []rec{{9, 30000}, {2, 41000}, {1, 45000}}, 1, 47000, apply.LoopRuleTurns},
		"three turns apart":               {75000, []rec{{3, 42361}, {3, 44493}}, 3, 45948, apply.LoopRuleTurns},
		"shrinking summary is not a loop": {75000, []rec{{3, 52155}, {3, 55304}}, 2, 25336, ""},
		"summary fills window":            {75000, []rec{{9, 100}}, 6, 80000, apply.LoopRuleSummary},
		"first large summary":             {75000, nil, 6, 80000, apply.LoopRuleSummary},
		"turns rule without max":          {0, []rec{{1, 100}, {1, 100}}, 1, 100, apply.LoopRuleTurns},
		"healthy":                         {60000, []rec{{7, 100}, {4, 100}}, 3, 15000, ""},
		"no max: summary off":             {0, []rec{{9, 100}}, 6, 1 << 30, ""},
	} {
		dir := piHookRun(t, 1, c.max)
		for _, p := range c.prior {
			if out := compacted(t, dir, 1, p.turns, p.chars); out != "" {
				t.Fatalf("%s: prior record printed %q", name, out)
			}
		}
		out := compacted(t, dir, 1, c.turns, c.chars)
		if c.rule == "" {
			if out != "" || loopMarked(dir, 1) {
				t.Errorf("%s: stdout %q, marker %v", name, out, loopMarked(dir, 1))
			}
			continue
		}
		if out != "stop\n" {
			t.Errorf("%s: stdout = %q", name, out)
		}
		b, err := os.ReadFile(filepath.Join(rundir.RoundDir(dir, 1), apply.CompactionLoopFile))
		if err != nil || strings.TrimSpace(string(b)) != `{"rule":"`+c.rule+`"}` {
			t.Errorf("%s: marker = %q, %v", name, b, err)
		}
	}
}

func TestCompactionHookEarlierRoundsDoNotCount(t *testing.T) {
	dir := piHookRun(t, 1, 75000)
	for range 3 {
		compacted(t, dir, 1, 1, 100)
	}
	if !loopMarked(dir, 1) {
		t.Fatal("round 1 should have looped")
	}
	rundir.MakeRound(dir, 2)
	os.WriteFile(filepath.Join(rundir.RoundDir(dir, 2), "prompt.md"), []byte("P"), 0o644)
	rundir.SetRound(dir, 2)
	if out := compacted(t, dir, 2, 1, 100); out != "" || loopMarked(dir, 2) {
		t.Errorf("round 2: stdout %q, marker %v", out, loopMarked(dir, 2))
	}
}

func TestCompactionHookBadInput(t *testing.T) {
	dir := piHookRun(t, 1, 75000)
	kick := kickoffOf(dir, 1)
	noWorker := hookRunDir(t, 1) // no worker.json
	review, _ := runDir(t)
	for name, args := range map[string][]string{
		"no args":         {},
		"too few":         {dir, "1", "100"},
		"too many":        {dir, "1", "100", kick, "x"},
		"bad turns":       {dir, "x", "100", kick},
		"negative turns":  {dir, "-1", "100", kick},
		"bad chars":       {dir, "1", "1e3", kick},
		"negative chars":  {dir, "1", "-5", kick},
		"missing run dir": {filepath.Join(dir, "nope"), "1", "100", kick},
		"not an apply":    {review, "1", "100", kick},
		"no worker.json":  {noWorker, "1", "100", kickoffOf(noWorker, 1)},
	} {
		if out := compactionHook(t, args...); out != "" {
			t.Errorf("%s: stdout = %q", name, out)
		}
	}
	if readRecords(t, dir, 1) != "" || readRecords(t, noWorker, 1) != "" {
		t.Error("a bad call recorded something")
	}
}
