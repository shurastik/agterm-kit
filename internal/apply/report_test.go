package apply

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
)

func TestParseReport(t *testing.T) {
	ok := map[string]Report{
		`{"status":"done","summary":"s","progress":"5/7"}`:                              {Status: "done", Summary: "s", Progress: "5/7"},
		`{"status":"blocked","summary":"s","problem":"p","artifact":"tasks","extra":1}`: {Status: "blocked", Summary: "s", Problem: "p", Artifact: "tasks"},
	}
	for in, want := range ok {
		got, err := ParseReport([]byte(in))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %v", in, got, err)
		}
	}
	for _, in := range []string{
		``, `nope`, `[]`, `{"status":"ok","summary":"s"}`, `{"status":"done"}`, `{"status":"done","summary":""}`,
		`{"status":"done","summary":5}`,
		`{"status":"blocked","summary":"s","artifact":"tasks"}`,
		`{"status":"blocked","summary":"s","problem":"p","artifact":"code"}`,
		`{"status":"blocked","summary":"s","problem":"p"}`,
	} {
		if _, err := ParseReport([]byte(in)); err == nil {
			t.Errorf("%q: want error", in)
		}
	}
}

func TestDecide(t *testing.T) {
	done := []byte(`{"status":"done","summary":"all green"}`)
	blocked := []byte(`{"status":"blocked","summary":"s","problem":"p","artifact":"specs"}`)
	cases := []struct {
		name   string
		report []byte
		status string
		err    error
		want   Outcome
	}{
		{"done", done, "", nil, Outcome{Status: "done", Round: 2, Summary: "all green"}},
		{"done beats a gone companion", done, "", agterm.ErrGone, Outcome{Status: "done", Round: 2, Summary: "all green"}},
		{"blocked", blocked, "completed", nil, Outcome{Status: "blocked", Round: 2, Summary: "s", Problem: "p", Artifact: "specs"}},
		{"invalid report", []byte(`{}`), "completed", nil, Outcome{Status: "needs-human", Round: 2, Reason: "invalid-report"}},
		{"permission", nil, "blocked", nil, Outcome{Status: "needs-human", Round: 2, Reason: "permission"}},
		{"turn over, no report", nil, "completed", nil, Outcome{Status: "needs-human", Round: 2, Reason: "no-report"}},
		{"idle, no report", nil, "idle", nil, Outcome{Status: "needs-human", Round: 2, Reason: "no-report"}},
		{"gone", nil, "", agterm.ErrGone, Outcome{Status: "cancelled", Round: 2}},
		{"timeout", nil, "", agterm.ErrTimeout, Outcome{Status: "running", Round: 2}},
		{"wrapped gone", nil, "", errors.Join(agterm.ErrGone, errors.New("x")), Outcome{Status: "cancelled", Round: 2}},
	}
	for _, c := range cases {
		got := Decide(2, c.report, c.status, c.err, nil, false, nil, History{})
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestDecideWithTurnState(t *testing.T) {
	done := []byte(`{"status":"done","summary":"all green"}`)
	running := &Turn{Round: 2, State: TurnRunning}
	stopped0 := &Turn{Round: 2, State: TurnStopped}
	paused := &Turn{Round: 2, State: TurnStopped, Background: 2, Wakeups: 1}
	wakeups := &Turn{Round: 2, State: TurnStopped, Wakeups: 1}
	earlier := &Turn{Round: 1, State: TurnStopped}
	earlierPaused := &Turn{Round: 1, State: TurnStopped, Background: 1}
	later := &Turn{Round: 3, State: TurnStopped, Background: 1}
	failed := &Turn{Round: 2, State: TurnStopped, FailedAt: time.Date(2026, 12, 6, 23, 0, 0, 0, time.UTC)}
	retrying := Outcome{Status: "running", Round: 2, Reason: "retry"}
	noReport := Outcome{Status: "needs-human", Round: 2, Reason: "no-report"}
	pause := Outcome{Status: "running", Round: 2, Reason: "background", Background: 3}
	plain := Outcome{Status: "running", Round: 2}
	cases := []struct {
		name   string
		report []byte
		status string
		err    error
		turn   *Turn
		want   Outcome
	}{
		{"report beats a pause", done, "completed", nil, paused, Outcome{Status: "done", Round: 2, Summary: "all green"}},
		{"report beats a running turn", done, "completed", nil, running, Outcome{Status: "done", Round: 2, Summary: "all green"}},
		{"paused, status completed: keep waiting", nil, "completed", nil, paused, pause},
		{"paused, status idle: keep waiting", nil, "idle", nil, paused, pause},
		{"paused on wakeups only", nil, "completed", nil, wakeups, Outcome{Status: "running", Round: 2, Reason: "background", Background: 1}},
		{"paused, timeout", nil, "", agterm.ErrTimeout, paused, pause},
		{"paused, no status yet", nil, "", nil, paused, pause},
		{"stopped with nothing in flight, completed", nil, "completed", nil, stopped0, noReport},
		{"stopped with nothing in flight, idle", nil, "idle", nil, stopped0, noReport},
		{"stopped with nothing in flight, timeout", nil, "", agterm.ErrTimeout, stopped0, plain},
		{"running turn, status completed: the hook lags", nil, "completed", nil, running, plain},
		{"running turn, status idle", nil, "idle", nil, running, plain},
		{"running turn, timeout", nil, "", agterm.ErrTimeout, running, plain},
		{"permission while paused", nil, "blocked", nil, paused, Outcome{Status: "needs-human", Round: 2, Reason: "permission"}},
		{"permission while running", nil, "blocked", nil, running, Outcome{Status: "needs-human", Round: 2, Reason: "permission"}},
		{"gone while paused", nil, "", agterm.ErrGone, paused, Outcome{Status: "cancelled", Round: 2}},
		{"gone after stopped with nothing", nil, "", agterm.ErrGone, stopped0, Outcome{Status: "cancelled", Round: 2}},
		{"earlier round's stopped state counts as missing", nil, "completed", nil, earlier, noReport},
		{"earlier round's pause counts as missing", nil, "completed", nil, earlierPaused, noReport},
		{"earlier round's pause, timeout", nil, "", agterm.ErrTimeout, earlierPaused, plain},
		{"later round's state counts as missing", nil, "completed", nil, later, noReport},
		{"no turn state: status only", nil, "completed", nil, nil, noReport},
		{"failed turn, status completed: not no-report", nil, "completed", nil, failed, retrying},
		{"failed turn, status idle: not no-report", nil, "idle", nil, failed, retrying},
		{"failed turn, timeout", nil, "", agterm.ErrTimeout, failed, retrying},
		{"failed turn, permission prompt", nil, "blocked", nil, failed, Outcome{Status: "needs-human", Round: 2, Reason: "permission"}},
		{"failed turn, gone", nil, "", agterm.ErrGone, failed, Outcome{Status: "cancelled", Round: 2}},
		{"report beats a failed turn", done, "completed", nil, failed, Outcome{Status: "done", Round: 2, Summary: "all green"}},
	}
	for _, c := range cases {
		got := Decide(2, c.report, c.status, c.err, c.turn, false, nil, History{})
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestOutcomeJSONOfARetry(t *testing.T) {
	o := Outcome{Status: "running", Round: 3, Reason: ReasonRetry, Retries: 2}
	b, err := json.Marshal(o)
	if err != nil || string(b) != `{"status":"running","round":3,"reason":"retry","retries":2}` {
		t.Fatalf("%s, %v", b, err)
	}
	b, _ = json.Marshal(Outcome{Status: "needs-human", Round: 3, Reason: ReasonAPIError})
	if string(b) != `{"status":"needs-human","round":3,"reason":"api-error"}` {
		t.Fatalf("%s", b)
	}
}

func TestOutcomeJSONOfAPause(t *testing.T) {
	b, err := json.Marshal(Decide(1, nil, "", agterm.ErrTimeout, &Turn{Round: 1, State: TurnStopped, Background: 2}, false, nil, History{}))
	if err != nil || string(b) != `{"status":"running","round":1,"reason":"background","background":2}` {
		t.Fatalf("%s, %v", b, err)
	}
}

func TestDecideWithACompactionLoop(t *testing.T) {
	done := []byte(`{"status":"done","summary":"all green"}`)
	blocked := []byte(`{"status":"blocked","summary":"s","problem":"p","artifact":"specs"}`)
	loop := Outcome{Status: "needs-human", Round: 2, Reason: ReasonCompactionLoop}
	running := &Turn{Round: 2, State: TurnRunning}
	cases := []struct {
		name   string
		report []byte
		status string
		err    error
		turn   *Turn
		want   Outcome
	}{
		{"completed", nil, "completed", nil, nil, loop},
		{"idle", nil, "idle", nil, nil, loop},
		{"blocked", nil, "blocked", nil, nil, loop},
		{"active", nil, "active", nil, nil, loop},
		{"no status yet", nil, "", nil, nil, loop},
		{"timeout", nil, "", agterm.ErrTimeout, nil, loop},
		{"running turn", nil, "completed", nil, running, loop},
		{"gone stays cancelled", nil, "", agterm.ErrGone, nil, Outcome{Status: "cancelled", Round: 2}},
		{"done report wins", done, "completed", nil, nil, Outcome{Status: "done", Round: 2, Summary: "all green"}},
		{"blocked report wins", blocked, "", agterm.ErrTimeout, nil, Outcome{Status: "blocked", Round: 2, Summary: "s", Problem: "p", Artifact: "specs"}},
		{"invalid report stays invalid-report", []byte(`{}`), "completed", nil, nil, Outcome{Status: "needs-human", Round: 2, Reason: "invalid-report"}},
	}
	for _, c := range cases {
		if got := Decide(2, c.report, c.status, c.err, c.turn, true, nil, History{}); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	if ReasonCompactionLoop != "compaction-loop" {
		t.Errorf("reason = %q", ReasonCompactionLoop)
	}
}

// A turn stopped by a usage limit is waited for, not retried and not a missing
// report.
func TestDecideWithAUsageLimit(t *testing.T) {
	failed := time.Date(2026, 12, 24, 16, 30, 0, 0, time.UTC)
	resets := time.Date(2026, 12, 24, 20, 40, 0, 0, time.FixedZone("", 2*3600))
	turn := &Turn{Round: 3, State: TurnStopped, FailedAt: failed, Limit: true, LimitResetsAt: resets}
	noTime := &Turn{Round: 3, State: TurnStopped, FailedAt: failed, Limit: true}
	want := Outcome{Status: "running", Round: 3, Reason: ReasonLimit, ResetsAt: "2026-12-24T20:40:00+02:00"}
	for _, c := range []struct {
		status string
		err    error
	}{{"", agterm.ErrTimeout}, {"completed", nil}, {"idle", nil}} {
		if got := Decide(3, nil, c.status, c.err, turn, false, nil, History{}); got != want {
			t.Errorf("status %q err %v: %+v, want %+v", c.status, c.err, got, want)
		}
	}
	if got := Decide(3, nil, "", agterm.ErrTimeout, noTime, false, nil, History{}); got != (Outcome{Status: "running", Round: 3, Reason: ReasonLimit}) {
		t.Errorf("no reset time: %+v", got)
	}
	if got := Decide(3, nil, "blocked", nil, turn, false, nil, History{}); got.Reason != "permission" || got.ResetsAt != "" {
		t.Errorf("permission: %+v", got)
	}
	b, err := json.Marshal(want)
	if err != nil || string(b) != `{"status":"running","round":3,"reason":"limit","resets_at":"2026-12-24T20:40:00+02:00"}` {
		t.Errorf("json = %s %v", b, err)
	}
}
