// Package assets holds files embedded into the agk binary.
package assets

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
)

// ReviewSchema is the JSON schema codex output must follow (copied from the
// codex Claude Code plugin's review-output.schema.json).
//
//go:embed review-output.schema.json
var ReviewSchema []byte

// ReviewPrompt is the text/template for the codex review prompt.
//
//go:embed review-prompt.md
var ReviewPrompt string

// ReviewerTools is the allowlist of tools for a claude reviewer, one per line;
// blank lines and # comments are ignored.
//
//go:embed reviewer-tools.txt
var ReviewerTools string

// RereviewPrompt is the text/template wrapped around the review prompt for
// a later round that resumes the reviewer's session.
//
//go:embed rereview-prompt.md
var RereviewPrompt string

// ApplierRules are the applier's standing rules: the claude applier gets them
// as an appended system prompt, the codex applier at the top of each prompt.
//
//go:embed applier-rules.md
var ApplierRules string

// ApplierRulesPi is the section a pi applier's rules add to ApplierRules: its
// window is small, so it reads per task and keeps notes. A text/template with
// the notes file path in {{.Notes}}.
//
//go:embed applier-rules-pi.md
var ApplierRulesPi string

// ApplyPromptPi is the text/template of a pi applier's first round: no step
// that reads every context file, a notes file instead.
//
//go:embed apply-prompt-pi.md
var ApplyPromptPi string

// ApplyPrompt is the text/template of the applier's first round.
//
//go:embed apply-prompt.md
var ApplyPrompt string

// FixPrompt is the text/template of a later applier round.
//
//go:embed fix-prompt.md
var FixPrompt string

// FreshPrompt is the text/template of a later applier round that starts in a
// new session: the earlier session was set aside after a loop.
//
//go:embed fresh-prompt-pi.md
var FreshPrompt string

// ClaudeApplierSettings is the claude applier's settings layer: deny rules
// for committing, pushing and rewriting history.
//
//go:embed claude-applier-settings.json
var ClaudeApplierSettings []byte

// SandboxDomains is the default network allowlist of a sandboxed claude
// applier on a provider, one host per line; blank lines and # comments are
// ignored.
//
//go:embed sandbox-domains.txt
var SandboxDomains string

// DefaultSandboxDomains is SandboxDomains as a list.
func DefaultSandboxDomains() []string {
	var out []string
	for _, l := range strings.Split(SandboxDomains, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

// PlanReviewPrompt is the text/template for the review of an OpenSpec
// change's planning artifacts (`agk review start --change`).
//
//go:embed plan-review-prompt.md
var PlanReviewPrompt string

// ReviewFixupPrompt is the text/template typed to an interactive reviewer
// whose output file failed validation.
//
//go:embed review-fixup-prompt.md
var ReviewFixupPrompt string

//go:embed pi-status-extension.ts
var piStatusExtension string

// Placeholders of the extension: the agk executable path, the apply run
// directory and the generation timeout.
const (
	piAgkPlaceholder    = "__AGK__"
	piRunPlaceholder    = "__AGK_RUN__"
	piTimeoutPlaceholder = "__AGK_TIMEOUT__"
)

// PiStatusExtension is the pi extension of a pi applier: it sets the agent
// status, reports every compaction by running the agk binary at path agk for
// the apply run in directory run, and guards the run's generation by
// stopping pi when the timeout, a repeated paragraph or a length cut is
// reached. agk and run are written into it as JSON strings and timeout as a
// number, in one pass, so neither value is substituted again.
func PiStatusExtension(agk, run string, timeout int64) string {
	return strings.NewReplacer(
		piRunPlaceholder, jsString(run),
		piAgkPlaceholder, jsString(agk),
		piTimeoutPlaceholder, strconv.FormatInt(timeout, 10),
	).Replace(piStatusExtension)
}

// jsString is s as a JSON string literal, which is also a JavaScript one.
func jsString(s string) string {
	var q bytes.Buffer
	enc := json.NewEncoder(&q)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return strings.TrimSuffix(q.String(), "\n")
}
