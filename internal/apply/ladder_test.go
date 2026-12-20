package apply

import (
	"reflect"
	"testing"

	"github.com/shurastik/agterm-kit/internal/agterm"
)

// ladderHistory is a helper for the ladder table tests.
func ladderHistory(streak int, fresh bool, prevGen bool, freshSessions bool, compactionRule string) History {
	return History{Streak: streak, Fresh: fresh, PrevGeneration: prevGen, FreshSessions: freshSessions, CompactionRule: compactionRule}
}

func TestDecideLadder(t *testing.T) {
	done := []byte(`{"status":"done","summary":"all green"}`)
	blocked := []byte(`{"status":"blocked","summary":"s","problem":"p","artifact":"specs"}`)
	gen := &GenerationLoop{Rule: GenerationRuleTimeout, Tail: "the tail"}
	first := Outcome{Status: "blocked", Round: 3, Reason: ReasonGenerationLoop, Problem: "stopped in a generation loop (timeout); end of the response:the tail"}
	second := Outcome{Status: "blocked", Round: 3, Reason: ReasonGenerationLoop, Fresh: true, Problem: "stopped in a generation loop (timeout); end of the response:the tail"}
	compaction := Outcome{Status: "blocked", Round: 3, Reason: ReasonCompactionLoop, Fresh: true, Problem: "stopped in a compaction loop (no-progress)"}
	compactionNoRule := Outcome{Status: "blocked", Round: 3, Reason: ReasonCompactionLoop, Fresh: true, Problem: "stopped in a compaction loop"}
	freshRound := Outcome{Status: "needs-human", Round: 3, Reason: ReasonGenerationLoop}
	freshRoundCompaction := Outcome{Status: "needs-human", Round: 3, Reason: ReasonCompactionLoop}
	gone := Outcome{Status: "cancelled", Round: 3}
	cases := []struct {
		name   string
		report []byte
		status string
		err    error
		turn   *Turn
		loop   bool
		gen    *GenerationLoop
		h      History
		want   Outcome
	}{
		// First generation loop: blocked, no fresh.
		{"first loop", nil, "completed", nil, nil, false, gen, ladderHistory(1, false, false, true, ""), Outcome{Status: "blocked", Round: 3, Reason: ReasonGenerationLoop, Problem: "stopped in a generation loop (timeout); end of the response:the tail"}},
		// Second generation loop in a row: blocked, fresh true.
		{"second loop", nil, "completed", nil, nil, false, gen, ladderHistory(2, false, false, true, ""), second},
		// Compaction loop: blocked, fresh true, problem naming the rule.
		{"compaction loop", nil, "completed", nil, nil, true, nil, ladderHistory(1, false, false, true, "no-progress"), compaction},
		// Compaction loop without a rule: problem names no rule.
		{"compaction loop no rule", nil, "completed", nil, nil, true, nil, ladderHistory(1, false, false, true, ""), compactionNoRule},
		// Compaction loop wins over a generation loop.
		{"compaction loop wins", nil, "completed", nil, nil, true, gen, ladderHistory(1, false, false, true, "turns"), Outcome{Status: "blocked", Round: 3, Reason: ReasonCompactionLoop, Fresh: true, Problem: "stopped in a compaction loop (turns)"}},
		// A fresh round in the streak: needs-human with round k's reason.
		{"loop in a fresh round", nil, "completed", nil, nil, false, gen, ladderHistory(1, true, false, true, ""), freshRound},
		{"loop right after a looping fresh round", nil, "completed", nil, nil, false, gen, ladderHistory(2, true, false, true, ""), freshRound},
		{"fresh streak with compaction loop", nil, "completed", nil, nil, true, nil, ladderHistory(2, true, false, true, "turns"), freshRoundCompaction},
		// Streak of 2 with a compaction loop at k: compaction rule wins.
		{"streak of 2 with compaction at k", nil, "completed", nil, nil, true, nil, ladderHistory(2, false, false, true, "turns"), Outcome{Status: "blocked", Round: 3, Reason: ReasonCompactionLoop, Fresh: true, Problem: "stopped in a compaction loop (turns)"}},
		// Gone companion decides as before, without the ladder.
		{"gone stays cancelled", nil, "", agterm.ErrGone, nil, true, gen, ladderHistory(2, true, false, true, "turns"), gone},
		// A valid report wins.
		{"done report wins", done, "completed", nil, nil, true, gen, ladderHistory(2, true, false, true, "turns"), Outcome{Status: "done", Round: 3, Summary: "all green"}},
		{"blocked report wins", blocked, "", agterm.ErrTimeout, nil, true, gen, ladderHistory(1, false, false, true, ""), Outcome{Status: "blocked", Round: 3, Summary: "s", Problem: "p", Artifact: "specs"}},
		// Invalid report stays invalid-report.
		{"invalid report", []byte(`{}`), "completed", nil, nil, true, gen, ladderHistory(2, true, false, true, "turns"), Outcome{Status: "needs-human", Round: 3, Reason: "invalid-report"}},
		// Old run without fresh sessions: compaction loop is needs-human.
		{"old run compaction loop", nil, "completed", nil, nil, true, nil, ladderHistory(1, false, false, false, "turns"), Outcome{Status: "needs-human", Round: 3, Reason: ReasonCompactionLoop}},
		// Old run: generation loop after a generation loop is needs-human.
		{"old run second loop", nil, "completed", nil, nil, false, gen, ladderHistory(2, false, true, false, ""), Outcome{Status: "needs-human", Round: 3, Reason: ReasonGenerationLoop}},
		// Old run: generation loop after a compaction loop is blocked.
		{"old run mixed streak", nil, "completed", nil, nil, false, gen, ladderHistory(2, false, false, false, ""), Outcome{Status: "blocked", Round: 3, Reason: ReasonGenerationLoop, Problem: "stopped in a generation loop (timeout); end of the response:the tail"}},
		// Old run: first generation loop is blocked.
		{"old run first loop", nil, "completed", nil, nil, false, gen, ladderHistory(1, false, false, false, ""), first},
		// No marker: the status rules.
		{"no marker stays the status rules", nil, "completed", nil, nil, false, nil, ladderHistory(0, false, false, true, ""), Outcome{Status: "needs-human", Round: 3, Reason: "no-report"}},
		// Running turn with a generation loop.
		{"running turn with a generation loop", nil, "completed", nil, &Turn{Round: 3, State: TurnRunning}, false, gen, ladderHistory(1, false, false, true, ""), Outcome{Status: "blocked", Round: 3, Reason: ReasonGenerationLoop, Problem: "stopped in a generation loop (timeout); end of the response:the tail"}},
	}
	for _, c := range cases {
		if got := Decide(3, c.report, c.status, c.err, c.turn, c.loop, c.gen, c.h); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	// the fresh-round-broke-the-streak case is round 5, so check it separately
	got := Decide(5, nil, "completed", nil, nil, false, gen, ladderHistory(1, false, false, true, ""))
	if want := (Outcome{Status: "blocked", Round: 5, Reason: ReasonGenerationLoop, Problem: "stopped in a generation loop (timeout); end of the response:the tail"}); !reflect.DeepEqual(got, want) {
		t.Errorf("fresh round broke the streak: %+v, want %+v", got, want)
	}
}
