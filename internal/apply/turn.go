package apply

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// TurnFile is the run-level turn state of a claude applier: the hooks write
// it, `agk apply wait` reads it.
const TurnFile = "turn.json"

// Turn states.
const (
	TurnRunning = "running" // a turn is on
	TurnStopped = "stopped" // the turn ended; Background and Wakeups say what is still in flight
)

// Turn is the applier's turn state with the round the turn belongs to. It
// holds counts and a time only, never model text.
type Turn struct {
	Round      int
	State      string
	Background int
	Wakeups    int
	// FailedAt is the time of the API error that ended the turn (the
	// StopFailure hook); zero for a turn that did not fail. It is the identity
	// of one failure: two failures of a round never share it.
	FailedAt time.Time
	// Limit says the failure is the subscription's usage limit, and
	// LimitResetsAt when it resets; zero when the message carried no readable
	// time.
	Limit         bool
	LimitResetsAt time.Time
}

// turnWire is the file form of Turn; the failure time is RFC 3339 with
// nanoseconds, the reset time RFC 3339, each omitted when there is none.
type turnWire struct {
	Round      int    `json:"round"`
	State      string `json:"state"`
	Background int    `json:"background,omitempty"`
	Wakeups    int    `json:"wakeups,omitempty"`
	FailedAt   string `json:"failed_at,omitempty"`
	Limit      bool   `json:"limit,omitempty"`
	ResetsAt   string `json:"limit_resets_at,omitempty"`
}

// Failed reports a turn that ended on an API error.
func (t Turn) Failed() bool { return t.State == TurnStopped && !t.FailedAt.IsZero() }

// LimitHit reports a turn that a usage limit stopped.
func (t Turn) LimitHit() bool { return t.Failed() && t.Limit }

// InFlight is the number of background tasks and scheduled wakeups still
// pending when the turn ended.
func (t Turn) InFlight() int { return t.Background + t.Wakeups }

// Paused reports a turn that ended with work in flight: the applier is
// waiting for something to wake it up, not done.
func (t Turn) Paused() bool { return t.State == TurnStopped && t.InFlight() > 0 }

// Marshal is the file content of t.
func (t Turn) Marshal() []byte {
	w := turnWire{Round: t.Round, State: t.State, Background: t.Background, Wakeups: t.Wakeups, Limit: t.Limit}
	if !t.FailedAt.IsZero() {
		w.FailedAt = t.FailedAt.UTC().Format(time.RFC3339Nano)
	}
	if !t.LimitResetsAt.IsZero() {
		w.ResetsAt = t.LimitResetsAt.Format(time.RFC3339) // keeps the offset
	}
	b, _ := json.Marshal(w) // plain struct of ints and strings
	return append(b, '\n')
}

// ParseTurn validates the content of turn.json.
func ParseTurn(b []byte) (Turn, error) {
	var w turnWire
	if err := json.Unmarshal(b, &w); err != nil {
		return Turn{}, fmt.Errorf("turn state is not a JSON object: %v", err)
	}
	t := Turn{Round: w.Round, State: w.State, Background: w.Background, Wakeups: w.Wakeups, Limit: w.Limit}
	if w.FailedAt != "" {
		at, err := time.Parse(time.RFC3339Nano, w.FailedAt)
		if err != nil {
			return Turn{}, fmt.Errorf("turn state failed_at %q is not an RFC 3339 time", w.FailedAt)
		}
		t.FailedAt = at.UTC()
	}
	if w.ResetsAt != "" {
		at, err := time.Parse(time.RFC3339, w.ResetsAt)
		if err != nil {
			return Turn{}, fmt.Errorf("turn state limit_resets_at %q is not an RFC 3339 time", w.ResetsAt)
		}
		t.LimitResetsAt = at
	}
	switch {
	case t.Round < 1:
		return Turn{}, fmt.Errorf("turn state round %d is not a round number", t.Round)
	case t.State != TurnRunning && t.State != TurnStopped:
		return Turn{}, fmt.Errorf("turn state %q is not %s or %s", t.State, TurnRunning, TurnStopped)
	case t.Background < 0 || t.Wakeups < 0:
		return Turn{}, errors.New("turn state has a negative count")
	}
	return t, nil
}

// stopInput is the part of a claude `Stop` hook input that matters here: what
// is still in flight when the turn ends. Entries are counted, never read.
type stopInput struct {
	BackgroundTasks []json.RawMessage `json:"background_tasks"`
	SessionCrons    []json.RawMessage `json:"session_crons"`
}

// TurnFromStop builds round k's stopped turn state from a `Stop` hook input.
// A missing field counts as empty, so an older Claude Code reads as nothing
// in flight.
func TurnFromStop(k int, input []byte) (Turn, error) {
	var in stopInput
	if err := json.Unmarshal(input, &in); err != nil {
		return Turn{}, fmt.Errorf("stop hook input: %v", err)
	}
	return Turn{Round: k, State: TurnStopped, Background: len(in.BackgroundTasks), Wakeups: len(in.SessionCrons)}, nil
}
