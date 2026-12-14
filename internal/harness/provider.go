package harness

import (
	"slices"
	"strconv"
	"strings"

	"github.com/shurastik/agterm-kit/internal/config"
)

// Env is the environment change a worker needs on top of the caller's: the
// variables to set, in a fixed order, as NAME=value, and the names to remove.
// It is empty for a worker with no provider and no context budget.
type Env struct {
	Set   []string
	Unset []string
}

// claudeBackendSelectors are the variables that select a Claude backend other
// than the Anthropic API (Claude Code 2.1.337), plus ANTHROPIC_UNIX_SOCKET,
// which sends the Anthropic requests over a unix socket instead of the TCP
// endpoint. They win over ANTHROPIC_BASE_URL, so a claude worker on a provider
// runs without them.
var claudeBackendSelectors = []string{
	"CLAUDE_CODE_USE_BEDROCK",
	"CLAUDE_CODE_USE_VERTEX",
	"CLAUDE_CODE_USE_FOUNDRY",
	"CLAUDE_CODE_USE_ANTHROPIC_AWS",
	"CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD",
	"CLAUDE_CODE_USE_MANTLE",
	"CLAUDE_CODE_USE_GATEWAY",
	"CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST",
	"ANTHROPIC_UNIX_SOCKET",
}

// claudeCompactWindow is the variable that sets the context size at which
// Claude Code compacts; it wins over the autoCompactWindow setting.
const claudeCompactWindow = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"

// WorkerEnv is the environment of w: its provider's variables and, for a claude
// worker with a max_context, the compaction window. The values override the
// caller's. A codex worker takes its budget as a flag (codexContextFlags).
func WorkerEnv(w config.Worker) Env {
	e := providerEnv(w)
	if w.Harness == config.Claude && w.MaxContext != 0 {
		e.Set = append(e.Set, claudeCompactWindow+"="+strconv.FormatInt(w.MaxContext, 10))
	}
	return e
}

// providerEnv is the environment of w's provider: the Anthropic endpoint
// variables for a claude worker on ollama, CODEX_OSS_BASE_URL for a codex one,
// nothing for a worker with no provider.
func providerEnv(w config.Worker) Env {
	if w.Provider != config.Ollama {
		return Env{}
	}
	endpoint := w.Endpoint
	if endpoint == "" {
		endpoint = config.DefaultOllamaEndpoint
	}
	switch w.Harness {
	case config.Claude:
		return Env{
			Set: []string{
				"ANTHROPIC_BASE_URL=" + endpoint,
				"ANTHROPIC_AUTH_TOKEN=ollama",
				"ANTHROPIC_API_KEY=",
				"ANTHROPIC_DEFAULT_HAIKU_MODEL=" + w.Model,
				"ANTHROPIC_DEFAULT_SONNET_MODEL=" + w.Model,
				"ANTHROPIC_DEFAULT_OPUS_MODEL=" + w.Model,
				"ANTHROPIC_SMALL_FAST_MODEL=" + w.Model,
				"CLAUDE_CODE_SUBAGENT_MODEL=" + w.Model,
			},
			Unset: slices.Clone(claudeBackendSelectors),
		}
	case config.Codex:
		return Env{Set: []string{"CODEX_OSS_BASE_URL=" + endpoint + "/v1"}}
	}
	return Env{}
}

// Apply returns environ without the removed names and without the names it
// sets, followed by the set variables, so they override the caller's values.
func (e Env) Apply(environ []string) []string {
	if len(e.Set) == 0 && len(e.Unset) == 0 {
		return environ
	}
	drop := slices.Clone(e.Unset)
	for _, kv := range e.Set {
		name, _, _ := strings.Cut(kv, "=")
		drop = append(drop, name)
	}
	out := make([]string, 0, len(environ)+len(e.Set))
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(drop, name) {
			out = append(out, kv)
		}
	}
	return append(out, e.Set...)
}

// codexContextFlags sets the size at which codex compacts; they come after the
// user's extra_args.
func codexContextFlags(w config.Worker) []string {
	if w.MaxContext == 0 {
		return nil
	}
	return []string{"-c", "model_auto_compact_token_limit=" + strconv.FormatInt(w.MaxContext, 10)}
}

// codexProviderFlags selects the local provider; they come after the user's
// extra_args.
func codexProviderFlags(w config.Worker) []string {
	if w.Provider == config.Ollama {
		return []string{"--oss", "--local-provider", config.Ollama}
	}
	return nil
}
