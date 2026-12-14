package harness

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/shurastik/agterm-kit/internal/config"
)

// Reviewer arguments that would widen its permissions. long flags match by
// exact name or `name=value`; short flags also match with the value attached
// (`-sread-only`).
var (
	codexForbiddenLong = []string{"--sandbox", "--ask-for-approval", "--full-auto",
		"--dangerously-bypass-approvals-and-sandbox", "--yolo", "--add-dir", "--cd"}
	codexForbiddenShort = []string{"-s", "-a", "-C"}
	claudeForbidden     = []string{"--dangerously-skip-permissions", "--permission-mode", "--allowedTools",
		"--allowed-tools", "--tools", "--add-dir", "--settings", "--setting-sources", "--mcp-config"}
)

// CheckReviewerArgs refuses extra_args of a reviewer that change its sandbox,
// approvals, permission mode, allowed tools, extra directories or settings.
// agk puts its own flags after the user's tuning, which is the second line of
// defence; this is the first.
func CheckReviewerArgs(name string, args []string) error {
	switch name {
	case config.Codex:
		return checkCodexArgs(args)
	case config.Claude:
		for _, a := range args {
			if matchLong(a, claudeForbidden) {
				return refused(a)
			}
		}
	}
	return nil
}

func refused(a string) error {
	return fmt.Errorf("reviewer extra_args contain %q, which would change the reviewer's permissions; remove it", a)
}

func matchLong(a string, flags []string) bool {
	for _, f := range flags {
		if a == f || strings.HasPrefix(a, f+"=") {
			return true
		}
	}
	return false
}

func checkCodexArgs(args []string) error {
	for i, a := range args {
		if matchLong(a, codexForbiddenLong) {
			return refused(a)
		}
		for _, s := range codexForbiddenShort {
			if strings.HasPrefix(a, s) && !strings.HasPrefix(a, "--") {
				return refused(a)
			}
		}
		if key := codexConfigKey(args, i); strings.HasPrefix(key, "sandbox") || strings.HasPrefix(key, "approval") {
			return fmt.Errorf("reviewer extra_args set %q, which would change the reviewer's permissions; remove it", key)
		}
	}
	return nil
}

// codexConfigKey is the key of the -c / --config override that args[i] starts
// (`-c k=v`, `--config k=v`, `--config=k=v`, `-c=k=v`, `-ck=v`), or "".
func codexConfigKey(args []string, i int) string {
	a := args[i]
	var kv string
	switch {
	case a == "-c" || a == "--config":
		if i+1 < len(args) {
			kv = args[i+1]
		}
	case strings.HasPrefix(a, "--config="):
		kv = strings.TrimPrefix(a, "--config=")
	case strings.HasPrefix(a, "-c") && !strings.HasPrefix(a, "--"):
		kv = strings.TrimPrefix(strings.TrimPrefix(a, "-c"), "=")
	}
	if kv == "" {
		return ""
	}
	return strings.TrimSpace(strings.SplitN(kv, "=", 2)[0])
}

// Arguments that would reroute a worker on a provider: change its model,
// endpoint, settings or confinement. Matched like the reviewer's.
var (
	claudeProviderForbidden = []string{"--model", "--settings", "--setting-sources", "--bare"}
	// claudeProviderApplierForbidden are refused for the applier only: the
	// reviewer's own permission flags are guarded by CheckReviewerArgs.
	claudeProviderApplierForbidden = []string{"--permission-mode", "--dangerously-skip-permissions",
		"--allow-dangerously-skip-permissions", "--add-dir"}
	codexProviderForbiddenLong  = []string{"--model", "--oss", "--local-provider", "--profile"}
	codexProviderForbiddenShort = []string{"-m", "-p"}
	// piForbiddenLong and piForbiddenShort would change a pi worker's model, endpoint, credentials,
	// configuration, session, resources, trust, system prompt, instruction
	// files or output mode.
	piForbiddenLong = []string{"--model", "--provider", "--api-key", "--models", "--agent-dir", "--session",
		"--session-id", "--session-dir", "--continue", "--resume", "--fork", "--no-session", "--extension",
		"--approve", "--skill", "--prompt-template", "--system-prompt", "--append-system-prompt",
		"--no-context-files", "--mode", "--print"}
	// -nc drops AGENTS.md and CLAUDE.md, and no flag turns them back on.
	piForbiddenShort = []string{"-c", "-r", "-e", "-a", "-p", "-nc"}
)

// CheckProviderArgs refuses extra_args of a worker with a provider that change
// its model, endpoint, settings or confinement. role names the key in the
// error. A worker with no provider is not checked. agk puts its own flags after
// the user's tuning, which is the second line of defence; this is the first.
func CheckProviderArgs(role string, w config.Worker) error {
	if w.Provider == "" {
		return nil
	}
	refuse := func(what string) error {
		return fmt.Errorf("%s.extra_args: %s would reroute or widen a worker on provider %q; remove it", role, what, w.Provider)
	}
	switch w.Harness {
	case config.Claude:
		forbidden := claudeProviderForbidden
		if role == config.Applier {
			forbidden = append(slices.Clone(forbidden), claudeProviderApplierForbidden...)
		}
		for _, a := range w.ExtraArgs {
			if matchLong(a, forbidden) {
				return refuse(fmt.Sprintf("%q", a))
			}
		}
	case config.Codex:
		for i, a := range w.ExtraArgs {
			if matchLong(a, codexProviderForbiddenLong) {
				return refuse(fmt.Sprintf("%q", a))
			}
			for _, s := range codexProviderForbiddenShort {
				if strings.HasPrefix(a, s) && !strings.HasPrefix(a, "--") {
					return refuse(fmt.Sprintf("%q", a))
				}
			}
			if key := codexConfigKey(w.ExtraArgs, i); strings.HasPrefix(key, "model_provider") {
				return refuse(fmt.Sprintf("the %q override", key))
			}
		}
	case config.Pi:
		for _, a := range w.ExtraArgs {
			// "--" ends pi's option parsing: agk's settings after it would be
			// read as messages.
			if a == "--" || matchLong(a, piForbiddenLong) || slices.ContainsFunc(piForbiddenShort, func(s string) bool {
				return strings.HasPrefix(a, s)
			}) {
				return refuse(fmt.Sprintf("%q", a))
			}
		}
	}
	return nil
}

// CheckRulePath refuses a path that cannot be written literally inside a
// claude permission rule such as Edit(//<path>/**): parentheses and commas
// would end or split the rule (injecting more rules into --allowedTools), and
// whitespace or glob metacharacters would be parsed, not matched literally.
func CheckRulePath(p string) error {
	if i := strings.IndexFunc(p, func(r rune) bool {
		return strings.ContainsRune("(),*?[]{}", r) || unicode.IsSpace(r) || unicode.IsControl(r)
	}); i >= 0 {
		return fmt.Errorf("path %q has %q, which cannot be written in a claude permission rule; "+
			"move the repository to a path without parentheses, commas, whitespace or glob characters", p, p[i:i+1])
	}
	return nil
}
