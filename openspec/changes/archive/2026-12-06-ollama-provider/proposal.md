# Proposal

## Why

Users want to run an agk worker on a local model served by Ollama (for example the applier on
`inkling-2-mini`) without wiring `ANTHROPIC_*` variables or codex flags by hand. agk has no way to
give a worker environment variables today, and a claude applier's default `auto` permission mode
does not work behind Ollama: its safety classifier is sent to the same endpoint, times out on a local
model and denies every action it must check (verified on `qwen3.8:27b-mlx` and
`inkling-2-mini:26b-a5b-nvfp4`), and Claude Code announces that the classifier will stop working
behind such gateways altogether.

## What Changes

- New per-role config key `provider` (`ollama`; unset means the harness's own service) and a role
  flag form `HARNESS[@PROVIDER][:MODEL]`, for example `--applier claude@ollama:inkling-2-mini`.
  Both roles and both harnesses can use it.
- With `provider = "ollama"` agk wires the worker itself: a claude worker gets the Anthropic
  endpoint variables pointed at the Ollama server (`$OLLAMA_HOST`, default
  `http://localhost:11434`) with every model alias mapped to the configured model; a codex worker
  gets `--oss --local-provider ollama`. No API keys are configured: Ollama cloud models go through
  the local server after `ollama signin`.
- A model is required with `provider = "ollama"`.
- A claude applier on Ollama runs sandboxed instead of in `auto` mode: permission mode
  `acceptEdits` by default, Claude Code's Bash sandbox with no way out, a strict network allowlist
  (a default list of package registries shipped with agk plus the new applier key
  `sandbox_domains`), agk's deny rules, and no web tools. `permission_mode = "auto"` with
  `provider = "ollama"` is refused.
- A claude worker on Ollama loads none of the user's, project's or local Claude settings files, so
  their `env`, permissions or sandbox entries cannot reroute or widen it; agk's settings set its
  agterm status instead of the user's hooks. Inherited Bedrock/Vertex/Foundry selectors are removed.
- `extra_args` that would change a provider worker's model, endpoint, settings or confinement are
  refused.
- `agk apply start` and `agk review start` check, before creating a run directory or a companion,
  that the Ollama server answers and has the model; otherwise they exit 1 naming
  `ollama pull <model>`.
- `agk config` shows `provider` and `sandbox_domains` with their sources; a run records them and
  keeps using them for every later round.
- README documents the provider, the flag form, the sandbox, the default domains and the Ollama
  context length advice.

## Capabilities

### New Capabilities
- `model-provider`: how a worker whose role resolves to a provider other than the harness's own
  service is launched: the endpoint wiring per harness, the sandboxed claude applier with its network
  allowlist, and the provider check before a run starts.

### Modified Capabilities
- `worker-config`: roles gain `provider` and the applier `sandbox_domains`; the role flag accepts
  `@PROVIDER`; a provider switch drops foreign options like a harness switch; new validation rules
  (`provider` value, model required, `auto` refused, `sandbox_domains` only for a claude applier on
  Ollama); `agk config` and the pinned run record include the new keys.

## Impact

- `internal/config`: `Layer`, `Worker`, resolution, flag parsing, validation.
- `internal/harness`: drivers gain the provider wiring (environment and codex flags) for the
  interactive, headless and inline review paths; the claude applier settings gain the sandbox block.
- `internal/cli`: companion command environment, headless environment, the provider check before a
  run, `agk config` output.
- `assets/`: default sandbox domain list.
- `README.md`.
- No new Go dependency; the provider check uses `net/http` behind an injectable function.
