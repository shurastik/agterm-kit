package apply

import (
	"reflect"
	"testing"
	"time"
)

func TestTurnFromStop(t *testing.T) {
	// The spike's inputs (claude 2.1.325): paused on a shell, then the final Stop.
	paused := `{"session_id":"s","hook_event_name":"Stop","stop_hook_active":false,
	"background_tasks":[{"id":"b1","type":"shell","status":"running","description":"d","command":"sleep 60"}],
	"session_crons":[]}`
	final := `{"hook_event_name":"Stop","background_tasks":[],"session_crons":[]}`
	cases := map[string]struct {
		in   string
		want Turn
	}{
		"paused on a shell":      {paused, Turn{Round: 3, State: TurnStopped, Background: 1}},
		"final stop":             {final, Turn{Round: 3, State: TurnStopped}},
		"tasks and wakeups":      {`{"background_tasks":[{},{}],"session_crons":[{"id":"c"}]}`, Turn{Round: 3, State: TurnStopped, Background: 2, Wakeups: 1}},
		"missing fields":         {`{"hook_event_name":"Stop"}`, Turn{Round: 3, State: TurnStopped}},
		"null fields":            {`{"background_tasks":null,"session_crons":null}`, Turn{Round: 3, State: TurnStopped}},
		"unknown fields ignored": {`{"x":1,"background_tasks":[{"a":[1,2]}]}`, Turn{Round: 3, State: TurnStopped, Background: 1}},
	}
	for name, c := range cases {
		got, err := TurnFromStop(3, []byte(c.in))
		if err != nil || got != c.want {
			t.Errorf("%s: %+v, %v, want %+v", name, got, err, c.want)
		}
	}
	for _, in := range []string{``, `nope`, `[]`, `{"background_tasks":"x"}`, `{"session_crons":{}}`, `{"background_tasks":[1`} {
		if _, err := TurnFromStop(3, []byte(in)); err == nil {
			t.Errorf("%q: want error", in)
		}
	}
}

func TestTurnInFlight(t *testing.T) {
	cases := []struct {
		t        Turn
		inFlight int
		paused   bool
	}{
		{Turn{Round: 1, State: TurnRunning}, 0, false},
		{Turn{Round: 1, State: TurnStopped}, 0, false},
		{Turn{Round: 1, State: TurnStopped, Background: 2}, 2, true},
		{Turn{Round: 1, State: TurnStopped, Wakeups: 1}, 1, true},
		{Turn{Round: 1, State: TurnStopped, Background: 1, Wakeups: 2}, 3, true},
	}
	for _, c := range cases {
		if c.t.InFlight() != c.inFlight || c.t.Paused() != c.paused {
			t.Errorf("%+v: inflight %d paused %v", c.t, c.t.InFlight(), c.t.Paused())
		}
	}
}

func TestParseTurn(t *testing.T) {
	ok := map[string]Turn{
		`{"round":1,"state":"running"}`:                                  {Round: 1, State: TurnRunning},
		`{"round":2,"state":"stopped","background":1,"wakeups":2}`:       {Round: 2, State: TurnStopped, Background: 1, Wakeups: 2},
		`{"round":2,"state":"stopped","background":0,"extra":"ignored"}`: {Round: 2, State: TurnStopped},
	}
	for in, want := range ok {
		got, err := ParseTurn([]byte(in))
		if err != nil || got != want {
			t.Errorf("%s: %+v, %v", in, got, err)
		}
	}
	for _, in := range []string{
		``, `nope`, `[]`, `{}`, `{"round":0,"state":"running"}`, `{"round":-1,"state":"running"}`,
		`{"round":1}`, `{"round":1,"state":"paused"}`, `{"round":"1","state":"running"}`,
		`{"round":1,"state":"stopped","background":-1}`, `{"round":1,"state":"stopped","wakeups":-2}`,
	} {
		if _, err := ParseTurn([]byte(in)); err == nil {
			t.Errorf("%q: want error", in)
		}
	}
}

func TestTurnMarshalRoundTrip(t *testing.T) {
	for _, tn := range []Turn{
		{Round: 1, State: TurnRunning},
		{Round: 2, State: TurnStopped},
		{Round: 4, State: TurnStopped, Background: 2, Wakeups: 1},
	} {
		got, err := ParseTurn(tn.Marshal())
		if err != nil || !reflect.DeepEqual(got, tn) {
			t.Errorf("%+v: round trip %+v, %v", tn, got, err)
		}
	}
	if got := string((Turn{Round: 1, State: TurnRunning}).Marshal()); got != `{"round":1,"state":"running"}`+"\n" {
		t.Errorf("running = %q", got)
	}
}

func TestTurnFailedAtRoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 6, 23, 15, 7, 123456789, time.UTC)
	tn := Turn{Round: 3, State: TurnStopped, FailedAt: at}
	b := tn.Marshal()
	if got, want := string(b), `{"round":3,"state":"stopped","failed_at":"2026-12-06T23:15:07.123456789Z"}`+"\n"; got != want {
		t.Fatalf("marshal = %q, want %q", got, want)
	}
	got, err := ParseTurn(b)
	if err != nil || got.Round != 3 || got.State != TurnStopped || !got.FailedAt.Equal(at) || !got.Failed() {
		t.Fatalf("parse = %+v, %v", got, err)
	}
	// a non-UTC time is stored in UTC and is the same instant
	zone := time.FixedZone("x", 2*3600)
	got, err = ParseTurn(Turn{Round: 1, State: TurnStopped, FailedAt: at.In(zone)}.Marshal())
	if err != nil || !got.FailedAt.Equal(at) {
		t.Fatalf("zone round trip = %+v, %v", got, err)
	}
	// zero is omitted, and a plain turn is not failed
	if s := string(Turn{Round: 1, State: TurnStopped}.Marshal()); s != `{"round":1,"state":"stopped"}`+"\n" {
		t.Fatalf("no failure = %q", s)
	}
	plain, _ := ParseTurn([]byte(`{"round":1,"state":"stopped"}`))
	if plain.Failed() || !plain.FailedAt.IsZero() {
		t.Fatalf("plain turn failed: %+v", plain)
	}
	if (Turn{Round: 1, State: TurnRunning, FailedAt: at}).Failed() {
		t.Fatal("a running turn is not failed")
	}
}

func TestParseTurnRejectsBadFailedAt(t *testing.T) {
	for _, in := range []string{
		`{"round":1,"state":"stopped","failed_at":"yesterday"}`,
		`{"round":1,"state":"stopped","failed_at":"2026-12-06"}`,
		`{"round":1,"state":"stopped","failed_at":5}`,
	} {
		if _, err := ParseTurn([]byte(in)); err == nil {
			t.Errorf("%q: want error", in)
		}
	}
}

func TestTurnLimitRoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 24, 16, 30, 0, 0, time.UTC)
	resets := time.Date(2026, 12, 24, 20, 40, 0, 0, time.FixedZone("", 2*3600))
	tn := Turn{Round: 3, State: TurnStopped, FailedAt: at, Limit: true, LimitResetsAt: resets}
	b := tn.Marshal()
	want := `{"round":3,"state":"stopped","failed_at":"2026-12-24T16:30:00Z","limit":true,"limit_resets_at":"2026-12-24T20:40:00+02:00"}` + "\n"
	if string(b) != want {
		t.Fatalf("marshal = %q, want %q", b, want)
	}
	got, err := ParseTurn(b)
	if err != nil || !got.Limit || !got.LimitResetsAt.Equal(resets) || !got.LimitHit() {
		t.Fatalf("parse = %+v, %v", got, err)
	}
	if got.LimitResetsAt.Format(time.RFC3339) != "2026-12-24T20:40:00+02:00" {
		t.Fatalf("the offset is lost: %v", got.LimitResetsAt)
	}
	noTime := Turn{Round: 1, State: TurnStopped, FailedAt: at, Limit: true}
	if s := string(noTime.Marshal()); s != `{"round":1,"state":"stopped","failed_at":"2026-12-24T16:30:00Z","limit":true}`+"\n" {
		t.Fatalf("limit without a time = %q", s)
	}
	old, err := ParseTurn([]byte(`{"round":1,"state":"stopped","failed_at":"2026-12-24T16:30:00Z"}`))
	if err != nil || old.Limit || !old.LimitResetsAt.IsZero() || old.LimitHit() || !old.Failed() {
		t.Fatalf("turn state without a limit = %+v, %v", old, err)
	}
	if (Turn{Round: 1, State: TurnRunning, FailedAt: at, Limit: true}).LimitHit() {
		t.Fatal("a running turn is not stopped by a limit")
	}
	if _, err := ParseTurn([]byte(`{"round":1,"state":"stopped","limit_resets_at":"8pm"}`)); err == nil {
		t.Fatal("a bad reset time must not parse")
	}
}
