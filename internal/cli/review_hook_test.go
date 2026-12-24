package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm/agtermtest"
)

type settingsHooks struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

func TestReviewerSettingsHooks(t *testing.T) {
	b, err := reviewerSettings("/usr/local/bin/agk", "/repo/.agk/reviews/20261105-100000")
	if err != nil {
		t.Fatal(err)
	}
	var s settingsHooks
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, b)
	}
	cmd := func(state string) string {
		return "'/usr/local/bin/agk' review hook " + state + " '/repo/.agk/reviews/20261105-100000'"
	}
	want := map[string]struct{ matcher, cmd string }{
		"UserPromptSubmit": {"", cmd("active")},
		"Stop":             {"", cmd("completed")},
		"StopFailure":      {"", cmd("failed")},
		"Notification":     {"permission_prompt", cmd("blocked")},
	}
	if len(s.Hooks) != len(want) {
		t.Fatalf("hook events = %v", s.Hooks)
	}
	for event, w := range want {
		entries := s.Hooks[event]
		if len(entries) != 1 || entries[0].Matcher != w.matcher || len(entries[0].Hooks) != 1 {
			t.Fatalf("%s = %+v", event, entries)
		}
		if h := entries[0].Hooks[0]; h.Type != "command" || h.Command != w.cmd {
			t.Fatalf("%s hook = %+v, want %q", event, h, w.cmd)
		}
	}
}

func TestReviewerSettingsQuotesAndRefuses(t *testing.T) {
	b, err := reviewerSettings("/opt/it's/agk", "/my repo/run")
	if err != nil || !strings.Contains(string(b), `'/opt/it'\\''s/agk' review hook active '/my repo/run'`) {
		t.Fatalf("quoting: %v\n%s", err, b)
	}
	for _, bad := range [][2]string{{`/opt/a\b/agk`, "/run"}, {"/agk", `/a\b/run`}, {"/agk", "/a\nb/run"}} {
		if _, err := reviewerSettings(bad[0], bad[1]); err == nil {
			t.Fatalf("%q must be refused", bad)
		}
	}
}

func TestWriteReviewerSettings(t *testing.T) {
	h := newHarness(t, true)
	_, dir := runDir(t)
	p, err := h.env.writeReviewerSettings(dir)
	if err != nil || p != filepath.Join(dir, "reviewer-settings.json") {
		t.Fatalf("path %q err %v", p, err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "/usr/local/bin/agk' review hook completed '"+dir+"'") {
		t.Fatalf("settings = %s", b)
	}
}

// The form without a run directory is what a live reviewer of an older agk
// calls.
func TestReviewHook(t *testing.T) {
	for _, state := range []string{"active", "completed", "blocked"} {
		h := newHarness(t, true)
		h.vars["AGTERM_SESSION_ID"] = "COMP-9"
		if code := h.env.Main(context.Background(), []string{"review", "hook", state}); code != 0 {
			t.Fatalf("%s: exit %d: %s", state, code, h.err)
		}
		assertCalls(t, h.ctl, agtermtest.Call{Method: "Status", Args: []string{"COMP-9", state}})
		if h.out.Len() != 0 {
			t.Fatalf("a hook prints nothing: %q", h.out)
		}
	}
}

type limitHitRec struct {
	FailedAt string `json:"failed_at"`
	ResetsAt string `json:"resets_at"`
}

// reviewHookRun runs `agk review hook <args>` as session COMP-9 with stdin at
// now and reports, at the time of each status call, whether dir holds the limit
// record.
func reviewHookRun(t *testing.T, stdin string, now time.Time, record string, args ...string) (h *tenv, seen []string) {
	t.Helper()
	h = newHarness(t, true)
	h.vars["AGTERM_SESSION_ID"] = "COMP-9"
	h.env.Stdin = strings.NewReader(stdin)
	h.env.Now = func() time.Time { return now }
	h.ctl.OnStatus = func(state string) error {
		seen = append(seen, fmt.Sprintf("%s record=%v", state, exists(record)))
		return nil
	}
	if code := h.env.Main(context.Background(), append([]string{"review", "hook"}, args...)); code != 0 {
		t.Fatalf("%v: exit %d: %s", args, code, h.err)
	}
	if h.out.Len() != 0 {
		t.Fatalf("a hook prints nothing: %q", h.out)
	}
	return h, seen
}

func TestReviewHookFailedRecordsALimitBeforeTheStatus(t *testing.T) {
	_, dir := runDir(t)
	record := filepath.Join(dir, "limit-hit.json")
	at := time.Date(2026, 12, 24, 16, 30, 0, 0, time.UTC)
	_, seen := reviewHookRun(t, limitInput("rate_limit", "You've hit your 5-hour limit · resets 8:40pm (Europe/Riga)"), at, record, "failed", dir)
	if !reflect.DeepEqual(seen, []string{"completed record=true"}) {
		t.Fatalf("status calls = %q", seen)
	}
	b := readFile(t, record)
	var rec limitHitRec
	if err := json.Unmarshal([]byte(b), &rec); err != nil {
		t.Fatal(err)
	}
	if rec.FailedAt != "2026-12-24T16:30:00Z" || rec.ResetsAt != "2026-12-24T20:40:00+02:00" {
		t.Fatalf("record = %s", b)
	}
	if strings.Contains(b, "hit your") || strings.Contains(b, "Europe") {
		t.Fatalf("the message is in the record: %s", b)
	}

	// A new turn: the status first, then the record goes.
	_, seen = reviewHookRun(t, "", at, record, "active", dir)
	if !reflect.DeepEqual(seen, []string{"active record=true"}) || exists(record) {
		t.Fatalf("status calls = %q, record left %v", seen, exists(record))
	}
}

func TestReviewHookFailedWithoutAResetTime(t *testing.T) {
	_, dir := runDir(t)
	record := filepath.Join(dir, "limit-hit.json")
	reviewHookRun(t, limitInput("rate_limit", "You've hit your limit"), time.Now(), record, "failed", dir)
	if b := readFile(t, record); strings.Contains(b, "resets_at") {
		t.Fatalf("record = %s", b)
	}
}

func TestReviewHookFailedWithoutALimitSetsTheStatusOnly(t *testing.T) {
	for name, input := range map[string]string{
		"other error": limitInput("server_error", "API Error: overloaded"),
		"other 429":   limitInput("rate_limit", "API Error: Request rejected (429)"),
		"garbage":     "garbage",
		"nothing":     "",
	} {
		_, dir := runDir(t)
		record := filepath.Join(dir, "limit-hit.json")
		_, seen := reviewHookRun(t, input, time.Now(), record, "failed", dir)
		if !reflect.DeepEqual(seen, []string{"completed record=false"}) || exists(record) {
			t.Errorf("%s: status calls = %q", name, seen)
		}
	}
}

func TestReviewHookFailedRecordThatCannotBeWritten(t *testing.T) {
	_, dir := runDir(t)
	record := filepath.Join(dir, "limit-hit.json")
	if err := os.MkdirAll(filepath.Join(record, "in-the-way"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, seen := reviewHookRun(t, limitInput("rate_limit", "You've hit your limit · resets 8pm"), time.Now(), record, "failed", dir)
	if len(seen) != 1 || !strings.HasPrefix(seen[0], "completed") {
		t.Fatalf("status calls = %q", seen)
	}
}

func TestReviewHookOutsideAReviewRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	record := filepath.Join(dir, "limit-hit.json")
	input := limitInput("rate_limit", "You've hit your limit · resets 8pm")
	if _, seen := reviewHookRun(t, input, time.Now(), record, "failed", dir); !reflect.DeepEqual(seen, []string{"completed record=false"}) || exists(record) {
		t.Fatalf("status calls = %q", seen)
	}
	if err := os.WriteFile(record, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	reviewHookRun(t, "", time.Now(), record, "active", dir)
	if readFile(t, record) != "keep" {
		t.Fatal("a file outside a review run must stay")
	}
}

func TestReviewHookWithoutSessionDoesNothing(t *testing.T) {
	h := newHarness(t, false)
	if code := h.env.Main(context.Background(), []string{"review", "hook", "completed"}); code != 0 {
		t.Fatalf("exit %d: %s", code, h.err)
	}
	if len(h.ctl.Calls) != 0 {
		t.Fatalf("agterm must not be called: %v", h.ctl.Calls)
	}
}

func TestReviewHookRefusals(t *testing.T) {
	for name, args := range map[string][]string{
		"unknown state": {"review", "hook", "dancing"},
		"no state":      {"review", "hook"},
		"too many":      {"review", "hook", "active", "/run", "more"},
		"failed alone":  {"review", "hook", "failed"},
	} {
		h := newHarness(t, true)
		if code := h.env.Main(context.Background(), args); code != ExitError {
			t.Errorf("%s: exit %d", name, code)
		}
		if len(h.ctl.Calls) != 0 {
			t.Errorf("%s: agterm called: %v", name, h.ctl.Calls)
		}
	}
	h := newHarness(t, true)
	h.ctl.StatusErr = os.ErrPermission
	if code := h.env.Main(context.Background(), []string{"review", "hook", "active"}); code != ExitError || !reflect.DeepEqual(h.ctl.Methods(), []string{"Status"}) {
		t.Fatalf("a failing status exits 1: %d %v", code, h.ctl.Methods())
	}
}
