package apply

import (
	"reflect"
	"testing"

	"github.com/shurastik/agterm-kit/internal/agterm"
)

func TestDecideWithAGenerationLoop(t *testing.T) {
	done := []byte(`{"status":"done","summary":"all green"}`)
	blocked := []byte(`{"status":"blocked","summary":"s","problem":"p","artifact":"specs"}`)
	marker := &GenerationLoop{Rule: GenerationRuleTimeout, Tail: "the tail"}
	first := Outcome{Status: "blocked", Round: 2, Reason: ReasonGenerationLoop, Problem: "stopped in a generation loop (timeout); end of the response:the tail"}
	second := Outcome{Status: "needs-human", Round: 2, Reason: ReasonGenerationLoop}
	cases := []struct {
		name   string
		report []byte
		status string
		err    error
		turn   *Turn
		loop   bool
		gen    *GenerationLoop
		prev   bool
		want   Outcome
	}{
		{"first loop", nil, "completed", nil, nil, false, marker, false, first},
		{"gone stays cancelled", nil, "", agterm.ErrGone, nil, false, marker, false, Outcome{Status: "cancelled", Round: 2}},
		{"second loop", nil, "completed", nil, nil, false, marker, true, second},
		{"done report wins", done, "completed", nil, nil, false, marker, false, Outcome{Status: "done", Round: 2, Summary: "all green"}},
		{"blocked report wins", blocked, "", agterm.ErrTimeout, nil, false, marker, false, Outcome{Status: "blocked", Round: 2, Summary: "s", Problem: "p", Artifact: "specs"}},
		{"compaction loop wins", nil, "completed", nil, nil, true, marker, false, Outcome{Status: "needs-human", Round: 2, Reason: ReasonCompactionLoop}},
		{"compaction loop wins over a second generation loop", nil, "completed", nil, nil, true, marker, true, Outcome{Status: "needs-human", Round: 2, Reason: ReasonCompactionLoop}},
		{"invalid report stays invalid-report", []byte(`{}`), "completed", nil, nil, false, marker, false, Outcome{Status: "needs-human", Round: 2, Reason: "invalid-report"}},
		{"no marker stays the status rules", nil, "completed", nil, nil, false, nil, false, Outcome{Status: "needs-human", Round: 2, Reason: "no-report"}},
		{"running turn with a generation loop", nil, "completed", nil, &Turn{Round: 2, State: TurnRunning}, false, marker, false, first},
	}
	for _, c := range cases {
		if got := Decide(2, c.report, c.status, c.err, c.turn, c.loop, c.gen, c.prev); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	if ReasonGenerationLoop != "generation-loop" {
		t.Errorf("reason = %q", ReasonGenerationLoop)
}
}
