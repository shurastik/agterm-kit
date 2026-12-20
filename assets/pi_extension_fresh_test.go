package assets

import (
	"reflect"
	"testing"
)

func extMessages(specs ...map[string]any) []map[string]any {
	return specs
}

func TestPiExtensionDropsAbortedMessages(t *testing.T) {
	user := map[string]any{"role": "user", "content": "u1"}
	aborted := map[string]any{"role": "assistant", "stopReason": "aborted", "content": "x"}
	ok := map[string]any{"role": "assistant", "stopReason": "stop", "content": "y"}
	r := runExtension(t, extScenario{
		Steps: []extStep{{On: "context", Messages: extMessages(user, aborted, ok)}},
	})
	if len(r.ContextResults) != 1 {
		t.Fatalf("context results = %+v", r.ContextResults)
	}
	got := r.ContextResults[0].Messages
	if len(got) != 2 || got[0]["role"] != "user" || got[1]["role"] != "assistant" || got[1]["content"] != "y" {
		t.Errorf("messages = %+v", got)
	}
}

func TestPiExtensionUnchangedContextGoesOutUntouched(t *testing.T) {
	user := map[string]any{"role": "user", "content": "u1"}
	ok := map[string]any{"role": "assistant", "stopReason": "stop", "content": "y"}
	r := runExtension(t, extScenario{
		Steps: []extStep{{On: "context", Messages: extMessages(user, ok)}},
	})
	if len(r.ContextResults) != 0 {
		t.Errorf("context results = %+v", r.ContextResults)
	}
}

func TestPiExtensionSessionStartNewRecordsTheId(t *testing.T) {
	r := runExtension(t, extScenario{
		SessionID: "S-2",
		Steps:     []extStep{{On: "session_start", Reason: "new"}},
	})
	want := []extExec{{Command: extAgk, Args: []string{"apply", "hook", "session", extRun, "S-2"}}}
	if !reflect.DeepEqual(r.Execs, want) {
		t.Errorf("execs = %+v\nwant %+v", r.Execs, want)
	}
}

func TestPiExtensionSessionStartOtherReasonsDoNothing(t *testing.T) {
	for _, reason := range []string{"startup", "reload", "resume", "fork"} {
		r := runExtension(t, extScenario{
			Steps: []extStep{{On: "session_start", Reason: reason}},
		})
		if len(r.Execs) != 0 {
			t.Errorf("%s: execs = %+v", reason, r.Execs)
		}
	}
}

func TestPiExtensionFreshCommandStartsNewSession(t *testing.T) {
	prompt := extRun + "/rounds/4/prompt.md"
	r := runExtension(t, extScenario{
		Steps: []extStep{{On: "command", Name: "agk-fresh", Args: prompt}},
	})
	if len(r.NewSessions) != 1 {
		t.Fatalf("newSessions = %+v", r.NewSessions)
	}
	ns := r.NewSessions[0]
	if ns.ParentSession != "/repo/.agk/applies/20261215-181757/pi/sessions/S-1.json" {
		t.Errorf("parentSession = %v", ns.ParentSession)
	}
	if ns.UserMessage == nil || *ns.UserMessage != "Read "+prompt+" and follow it." {
		t.Errorf("userMessage = %v", ns.UserMessage)
	}
	if len(r.Execs) != 0 {
		t.Errorf("execs = %+v", r.Execs)
	}
}

func TestPiExtensionFreshCommandWithExplicitParent(t *testing.T) {
	prompt := extRun + "/rounds/2/prompt.md"
	r := runExtension(t, extScenario{
		SessionFile: "/repo/.agk/applies/20261215-181757/pi/sessions/S-7.json",
		Steps:       []extStep{{On: "command", Name: "agk-fresh", Args: prompt}},
	})
	if len(r.NewSessions) != 1 {
		t.Fatalf("newSessions = %+v", r.NewSessions)
	}
	if r.NewSessions[0].ParentSession != "/repo/.agk/applies/20261215-181757/pi/sessions/S-7.json" {
		t.Errorf("parentSession = %v", r.NewSessions[0].ParentSession)
	}
}

func TestPiExtensionFreshCommandRejectsAnythingElse(t *testing.T) {
	for _, args := range []string{
		"",
		"/tmp/other/rounds/2/prompt.md",
		extRun + "/rounds/02/prompt.md", // leading zero
		extRun + "/rounds/0/prompt.md",   // round zero
		extRun + "/rounds/1/prompt.md/extra",
		"Read " + extRun + "/rounds/1/prompt.md and follow it.", // the kickoff line, not the path
		"/repo/.agk/applies/20261215-181758/rounds/1/prompt.md", // another run
	} {
		r := runExtension(t, extScenario{
			Steps: []extStep{{On: "command", Name: "agk-fresh", Args: args}},
		})
		if len(r.NewSessions) != 0 {
			t.Errorf("args %q: newSessions = %+v", args, r.NewSessions)
		}
		if len(r.Execs) != 0 {
			t.Errorf("args %q: execs = %+v", args, r.Execs)
		}
	}
}

func TestPiExtensionFreshCommandTrimsTheArgument(t *testing.T) {
	prompt := extRun + "/rounds/3/prompt.md"
	r := runExtension(t, extScenario{
		Steps: []extStep{{On: "command", Name: "agk-fresh", Args: "  " + prompt + "\n"}},
	})
	if len(r.NewSessions) != 1 {
		t.Fatalf("newSessions = %+v", r.NewSessions)
	}
	if r.NewSessions[0].UserMessage == nil || *r.NewSessions[0].UserMessage != "Read "+prompt+" and follow it." {
		t.Errorf("userMessage = %v", r.NewSessions[0].UserMessage)
	}
}

func TestPiExtensionInputFromExtensionSetsTheKickoff(t *testing.T) {
	r := runExtension(t, extScenario{
		Steps: []extStep{
			{On: "input", Text: kickoffLine("4"), Source: "extension"},
			{On: "session_compact", Summary: "summary"},
		},
		Answers: []extAnswer{{Stdout: "stop"}},
	})
	if len(r.Execs) != 1 {
		t.Fatalf("execs = %+v", r.Execs)
	}
	if r.Execs[0].Args[6] != kickoffLine("4") {
		t.Errorf("execs = %+v", r.Execs)
	}
	if r.Aborts != 1 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionFreshCommandKicksOffTheNewInstance(t *testing.T) {
	prompt := extRun + "/rounds/4/prompt.md"
	r := runExtension(t, extScenario{
		Answers: []extAnswer{{Stdout: "stop"}},
		Steps: []extStep{
			{On: "command", Name: "agk-fresh", Args: prompt},
			{On: "session_compact", Summary: "summary"},
		},
	})
	if len(r.NewSessions) != 1 {
		t.Fatalf("newSessions = %+v", r.NewSessions)
	}
	if len(r.Execs) != 1 {
		t.Fatalf("execs = %+v", r.Execs)
	}
	if r.Execs[0].Args[3] != extRun || r.Execs[0].Args[6] != kickoffLine("4") {
		t.Errorf("execs = %+v", r.Execs)
	}
	if r.Aborts != 1 {
		t.Errorf("aborts = %d", r.Aborts)
	}
}

func TestPiExtensionSessionStartHookFailureIsSwallowed(t *testing.T) {
	r := runExtension(t, extScenario{
		Answers: []extAnswer{{Throw: true}},
		Steps:   []extStep{{On: "session_start", Reason: "new"}},
	})
	if len(r.Errors) != 0 {
		t.Errorf("errors = %+v", r.Errors)
	}
}
