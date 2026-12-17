package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// generationHook runs `agk apply hook generation <args...>` and returns its
// stdout; it must exit 0 and print nothing to stderr.
func generationHook(t *testing.T, args ...string) string {
	t.Helper()
	h := newHarness(t, true)
	h.env.Stdin = strings.NewReader("")
	if code := h.env.Main(context.Background(), append([]string{"apply", "hook", "generation"}, args...)); code != 0 {
		t.Fatalf("hook generation %q: exit %d", args, code)
	}
	if h.err.Len() != 0 {
		t.Fatalf("hook generation %q: stderr %q", args, h.err)
	}
	return h.out.String()
}

func generationMarkerFile(t *testing.T, dir string, k int) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(rundir.RoundDir(dir, k), apply.GenerationLoopFile))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestGenerationHookWritesTheMarkerOfTheKickoffRound(t *testing.T) {
	dir := piHookRun(t, 2, 0) // the run's round file already says 2
	out := generationHook(t, dir, "timeout", kickoffOf(dir, 1), "the tail")
	if out != "stop\n" {
		t.Errorf("stdout = %q", out)
	}
	if got := generationMarkerFile(t, dir, 1); strings.TrimSpace(got) != `{"rule":"timeout","tail":"the tail"}` {
		t.Errorf("round 1 marker = %q", got)
	}
	if generationMarkerFile(t, dir, 2) != "" {
		t.Error("the marker landed in round 2")
	}
}

func TestGenerationHookCutsTheTail(t *testing.T) {
	dir := piHookRun(t, 1, 0)
	tail := strings.Repeat("é", 2500)
	if out := generationHook(t, dir, "length", kickoffOf(dir, 1), tail); out != "stop\n" {
		t.Errorf("stdout = %q", out)
	}
	got := generationMarkerFile(t, dir, 1)
	m, err := apply.ParseGenerationLoop([]byte(got))
	if err != nil {
		t.Fatalf("marker %q: %v", got, err)
	}
	if m.Rule != "length" || len([]rune(m.Tail)) != apply.GenerationTailChars {
		t.Errorf("marker = %+v", m)
	}
	if !strings.HasSuffix(m.Tail, "é") {
		t.Errorf("tail ends with %q", m.Tail)
	}
}

func TestGenerationHookBadInput(t *testing.T) {
	dir := piHookRun(t, 1, 0)
	kick := kickoffOf(dir, 1)
	review, _ := runDir(t)
	for name, args := range map[string][]string{
		"no args":         {},
		"too few":         {dir, "timeout"},
		"too many":        {dir, "timeout", kick, "tail", "x"},
		"unknown rule":    {dir, "loop", kick, "tail"},
		"bad kickoff":     {dir, "timeout", "please go on", "tail"},
		"missing round":   {dir, "timeout", kickoffOf(dir, 9), "tail"},
		"not an apply":    {review, "timeout", kick, "tail"},
	} {
		if out := generationHook(t, args...); out != "" {
			t.Errorf("%s: stdout = %q", name, out)
		}
	}
	if generationMarkerFile(t, dir, 1) != "" || generationMarkerFile(t, dir, 9) != "" {
		t.Error("a bad call wrote a marker")
	}
}
