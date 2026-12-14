package harness

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/shurastik/agterm-kit/internal/config"
)

// Files of a pi applier's configuration directory.
const (
	// PiStatusFile is agk's status extension.
	PiStatusFile = "agk-status.ts"
	// piSessionsDir is pi's session store.
	piSessionsDir = "sessions"
)

// Pi drives the pi coding agent, as an applier only: pi has no sandbox and no
// permission prompts, so agk cannot make it read-only. It was built against pi
// 1.8.0.
type Pi struct {
	Bin string
	rt  Runtime
}

// NewPi returns a pi driver using pi from PATH.
func NewPi(rt Runtime) *Pi { return &Pi{Bin: "pi", rt: rt} }

func (p *Pi) Name() string { return config.Pi }

// piArgs is the argv shared by an interactive session and a headless turn,
// without the binary. pi reads only the run's configuration directory; what
// agk requires comes after the user's tuning: no extension but agk's, no
// skills, prompt templates or project-local resources, no startup network.
func piArgs(w config.Worker, root string, f ApplierFiles, session string) []string {
	args := []string{"--agent-dir", f.AgentDir, "--session-dir", filepath.Join(f.AgentDir, piSessionsDir),
		"--session-id", session, "--provider", w.Provider, "--model", w.Model}
	if w.Effort != "" {
		args = append(args, "--thinking", w.Effort)
	}
	args = append(args, w.ExtraArgs...)
	args = append(args, "--no-extensions", "-e", filepath.Join(f.AgentDir, PiStatusFile),
		"--no-skills", "--no-prompt-templates", "--no-approve", "--offline",
		"--append-system-prompt", f.Rules)
	if claude := shadowedClaudeFile(root); claude != "" {
		args = append(args, "--append-system-prompt", claude)
	}
	return args
}

// shadowedClaudeFile is root's CLAUDE.md when pi would not load it: pi takes
// one instruction file per directory, an AGENTS one before a CLAUDE one. It is
// "" when there is no such pair, or both names are the same file.
func shadowedClaudeFile(root string) string {
	first := func(names ...string) (string, os.FileInfo) {
		for _, n := range names {
			p := filepath.Join(root, n)
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
				return p, fi
			}
		}
		return "", nil
	}
	_, agents := first("AGENTS.override.md", "AGENTS.md", "AGENTS.MD")
	claude, fi := first("CLAUDE.md", "CLAUDE.MD")
	if agents == nil || claude == "" || os.SameFile(agents, fi) {
		return ""
	}
	return claude
}

func (p *Pi) Interactive(w config.Worker, root string, f ApplierFiles, session, kickoff string) []string {
	return append(append([]string{p.Bin}, piArgs(w, root, f, session)...), kickoff)
}

// Headless runs one turn with pi's JSON event stream, the prompt on stdin. pi
// creates the session or continues it, and exits 0 even when the model never
// answered, so the last reply decides.
func (p *Pi) Headless(ctx context.Context, t Turn, f ApplierFiles, term io.Writer) (string, error) {
	if t.Session == "" {
		t.Session = NewSessionID()
	}
	confirmed := t.Resume
	replied, failure := false, ""
	observe := func(ev event) {
		switch {
		case ev["type"] == "session":
			confirmed = true
		case ev["type"] == "message_end" && str(ev, "message", "role") == "assistant":
			replied, failure = true, ""
			if stop := str(ev, "message", "stopReason"); stop == "error" || stop == "aborted" {
				if failure = str(ev, "message", "errorMessage"); failure == "" {
					failure = "the reply was " + stop
				}
			}
		}
	}
	args := append(piArgs(t.Worker, t.Root, f, t.Session), "--mode", "json")
	err := p.rt.stream(ctx, p.Bin, args, t, term, renderPi, observe)
	session := ""
	if confirmed {
		session = t.Session
	}
	switch {
	case err != nil:
		return session, fmt.Errorf("pi failed: %w", err)
	case failure != "":
		return session, fmt.Errorf("pi failed: %s", failure)
	case !replied:
		return session, errors.New("pi failed: no reply from the model")
	}
	return session, nil
}

// InteractiveReviewer and Review are never reached: the configuration refuses
// a pi reviewer.
func (p *Pi) InteractiveReviewer(config.Worker, string, string, ReviewerFiles, string, string) []string {
	return nil
}

func (p *Pi) Review(_ context.Context, t Turn, _ io.Writer) (string, error) {
	return t.Session, errors.New("pi cannot review: agk cannot make it read-only")
}

// renderPi turns a pi --mode json event into display lines: the reply's text,
// bash commands and errors.
func renderPi(ev event) []string {
	switch ev["type"] {
	case "message_end":
		if str(ev, "message", "role") != "assistant" {
			return nil
		}
		msg, _ := ev["message"].(map[string]any)
		parts, _ := msg["content"].([]any)
		var out []string
		for _, part := range parts {
			if m, _ := part.(map[string]any); m["type"] == "text" {
				if s := str(m, "text"); s != "" {
					out = append(out, s)
				}
			}
		}
		if s := str(msg, "errorMessage"); s != "" {
			out = append(out, "error: "+s)
		}
		return out
	case "tool_execution_start":
		if str(ev, "toolName") == "bash" {
			return []string{"$ " + str(ev, "args", "command")}
		}
	case "compaction_end":
		if s := str(ev, "errorMessage"); s != "" {
			return []string{"error: " + s}
		}
	}
	return nil
}
