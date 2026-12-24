package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/shurastik/agterm-kit/internal/fsx"
	"github.com/shurastik/agterm-kit/internal/rundir"
)

// reviewerSettingsFile is the claude reviewer's settings in the run directory.
const reviewerSettingsFile = "reviewer-settings.json"

// hookStates are the agent states `agk review hook` sets.
var hookStates = []string{"active", "completed", "blocked"}

type hookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

type hookEntry struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []hookCommand `json:"hooks"`
}

// limitHitFile is the run-level record that a usage limit ended the claude
// reviewer's last turn: the failed hook writes it, the next turn removes it.
const limitHitFile = "limit-hit.json"

// limitHitRecord is the content of limitHitFile: times only, never the message.
type limitHitRecord struct {
	FailedAt string `json:"failed_at"`           // RFC 3339 with nanoseconds
	ResetsAt string `json:"resets_at,omitempty"` // RFC 3339; absent when not readable
}

// hookFailed is the `agk review hook` of a turn that ended on an API error.
const hookFailed = "failed"

const reviewHookUsage = "usage: agk review hook <active|completed|blocked> [<run-dir>] | failed <run-dir>"

// reviewerSettings is the settings layer of a claude reviewer. `--restricted`
// drops the user's settings and with them agterm's agent-status hooks, so
// agk's own hooks set the companion's status: active when a turn starts,
// completed when it ends, on an API error too, and blocked on a permission
// request. Each hook gets the run directory, where a usage limit is recorded.
func reviewerSettings(exe, dir string) ([]byte, error) {
	qe, err := shellQuote(exe)
	if err != nil {
		return nil, err
	}
	qd, err := shellQuote(dir)
	if err != nil {
		return nil, err
	}
	hook := func(state string) []hookCommand {
		return []hookCommand{{Type: "command", Command: qe + " review hook " + state + " " + qd}}
	}
	s := map[string]any{"hooks": map[string][]hookEntry{
		"UserPromptSubmit": {{Hooks: hook("active")}},
		"Stop":             {{Hooks: hook("completed")}},
		// An API error ends the turn with StopFailure instead of Stop.
		"StopFailure":  {{Hooks: hook(hookFailed)}},
		"Notification": {{Matcher: "permission_prompt", Hooks: hook("blocked")}},
	}}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// writeReviewerSettings writes <run>/reviewer-settings.json for the resolved
// agk executable and returns its path.
func (e *Env) writeReviewerSettings(dir string) (string, error) {
	exe, err := e.Executable()
	if err != nil {
		return "", fmt.Errorf("locate agk binary: %v", err)
	}
	b, err := reviewerSettings(exe, dir)
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, reviewerSettingsFile)
	return p, fsx.ReplaceFile(p, b, 0o644)
}

// ReviewHook implements the hidden `agk review hook <state> [<run-dir>]`: it
// sets the agent status of the caller's own agterm session. Claude runs it
// from the reviewer's hooks (and from those of an applier on a provider, which
// pass no run directory). Outside agterm it does nothing.
//
// The wait looks at the status first, so the order around the limit record
// matters: `failed` writes it before it sets completed, `active` removes it
// after it set active. The wait never sees completed without the record.
func (e *Env) ReviewHook(ctx context.Context, args []string) int {
	var state, dir string
	switch {
	case len(args) == 1 && slices.Contains(hookStates, args[0]):
		state = args[0]
	case len(args) == 2 && (slices.Contains(hookStates, args[0]) || args[0] == hookFailed):
		state, dir = args[0], args[1]
	default:
		return e.errorf(reviewHookUsage)
	}
	target := e.Getenv("AGTERM_SESSION_ID")
	if target == "" {
		return ExitOK
	}
	if dir != "" {
		if _, err := rundir.Root(dir, rundir.Reviews); err != nil {
			dir = "" // not a review run: only the status
		}
	}
	status := state
	if state == hookFailed {
		status = "completed"
		if dir != "" {
			e.recordReviewerLimit(dir)
		}
	}
	err := e.Ctl.Status(ctx, target, status)
	if state == "active" && dir != "" {
		_ = os.Remove(filepath.Join(dir, limitHitFile))
	}
	if err != nil {
		return e.errorf("set status %s: %v", status, err)
	}
	return ExitOK
}

// recordReviewerLimit writes the limit record when the StopFailure input on
// stdin says a usage limit ended the turn. A record that cannot be written
// does not keep the hook from setting the status.
func (e *Env) recordReviewerLimit(dir string) {
	input, err := io.ReadAll(io.LimitReader(e.Stdin, hookInputLimit))
	if err != nil {
		return
	}
	now := e.Now()
	hit, resetsAt := failureLimit(input, now)
	if !hit {
		return
	}
	rec := limitHitRecord{FailedAt: now.UTC().Format(time.RFC3339Nano)}
	if !resetsAt.IsZero() {
		rec.ResetsAt = resetsAt.Format(time.RFC3339)
	}
	_ = rundir.WriteJSON(dir, limitHitFile, rec)
}

// checkReviewerSettings checks that the hook commands can be built for the
// resolved agk binary and a run directory under root, without writing anything.
func (e *Env) checkReviewerSettings(root string) error {
	exe, err := e.Executable()
	if err != nil {
		return fmt.Errorf("locate agk binary: %v", err)
	}
	_, err = reviewerSettings(exe, root)
	return err
}
