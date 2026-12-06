# Design

## Context

A worker's launch is decided in three places today: `config.Worker` (harness, model, effort,
extra_args, permission_mode, worktree) resolved from flag, `.agk.toml`, the user file and defaults;
the `harness.Driver` of its harness, which turns it into argv for the interactive companion
(`Interactive`, `InteractiveReviewer`), the headless applier turn (`Headless`) and the inline review
(`Review`); and `internal/cli`, which writes the claude applier's settings (`applierSettings`: deny
rules plus agk's turn hooks), quotes the argv into the companion command (`envCommand`, which already
prefixes `env K=V` for `forwardedEnv`) and pins the worker in the run's `worker.json`. Headless turns
run through `Runtime.stream`, whose environment is `ChildEnv(os.Environ())`.

Findings from the exploration spikes (Claude Code 2.1.337, Ollama 0.40.21, models `qwen3.8:27b-mlx`
and `inkling-2-mini:26b-a5b-nvfp4`):

- `claude` against Ollama works with `ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN=ollama`, an empty
  `ANTHROPIC_API_KEY` and the model aliases mapped to the local model; stderr carries a harmless
  `[claude-code:unrecognized_model]` line.
- `--permission-mode auto` sends its safety classifier to the same endpoint: every action it must
  check times out (`auto_mode_unchecked: no_verdict`), and Claude Code announces the classifier will
  stop working behind gateways.
- `acceptEdits` with `sandbox.enabled` + `autoAllowBashIfSandboxed` and agk's deny rules: writes in
  the working directory and `go test` work, a write under `~` fails, `git push` is denied, network
  to hosts not allowed is denied. Claude Code's `sandbox.network.strictAllowlist` (honored from a
  `--settings` file) denies unlisted hosts without prompting; `allowUnsandboxedCommands: false`
  removes the `dangerouslyDisableSandbox` escape.
- codex has `--oss --local-provider ollama` and reads `CODEX_OSS_BASE_URL`.
- `claude --setting-sources ""` is accepted and loads no user, project or local settings: none of
  the user's hooks fire and no MCP server starts; `--settings` and managed settings still apply.
  Claude Code merges list settings across sources and lets a settings `env` block override the
  process environment, so without this the user's `env`, `sandbox.excludedCommands` and
  `sandbox.network.allowedDomains` would reroute or widen the worker. The claude reviewer already
  runs `--restricted`, which ignores the same files.

## Goals / Non-Goals

**Goals:**
- One `provider` value wires a worker for Ollama on every launch path, both harnesses, both roles.
- A claude applier on a local model is confined by a sandbox, not by a model-based classifier.
- Room for another provider later without reshaping the config.

**Non-Goals:**
- Other providers (LM Studio, OpenRouter, LiteLLM) and a generic user-facing `env` key.
- Managing the Ollama server: pulling models, its context length (`OLLAMA_CONTEXT_LENGTH`), signin.
- Sandboxing a native (Anthropic) claude applier; it keeps `auto`.
- Changing wait or send timeouts for slower local models.

## Decisions

### Provider is a worker key, not a third harness
`config.Worker` gains `Provider` (`""` or `ollama`) and `SandboxDomains`; worker identity becomes
(harness, provider). Alternatives: a harness `ollama-claude` (doubles every harness switch, and the
driver logic is the same claude logic) or a user `env` key (the user asked not to wire variables by
hand, and it cannot express the sandbox). The provider is applied by the existing drivers through a
small provider layer, so `Same`, guards and prompts keep working per harness.

### Flag form `HARNESS[@PROVIDER][:MODEL]`
Split on the first `:` (model tags keep their colons), then the harness part on `@`. A flag without
`@` means no provider, so `--applier claude:sonnet` is a provider switch away from a file's
`ollama`, dropping file options like a harness switch. `sandbox_domains` is dropped with them,
because it only means something for one (harness, provider) pair; `worktree` survives as today.

### Wiring lives in the driver, environment flows out of it
The driver interface gains a way to report the environment a worker needs: variables to set (pairs,
in a fixed order) and variables to remove (for claude, every backend selector Claude Code 2.1.337 reads: the eight
names of the "Other backends switched off" requirement, kept as one list in the claude driver). `cli.envCommand` builds `env -u NAME ... K=V ... argv`, with
the driver's pairs after `forwardedEnv` so they win over the caller's values, and the `-u` removals
also cover what the companion's login shell exported; `Runtime.stream` (headless and inline) drops
the removed names from `ChildEnv(environ())` and appends the pairs. The codex driver adds
`--oss --local-provider ollama` after the tuning. All values pass `shellQuote`, so they obey the
existing no-backslash, no-newline rule.

### The user's Claude settings files are not loaded
A claude applier on `ollama` runs with `--setting-sources ""` after the tuning, next to agk's
`--settings`; the claude reviewer keeps `--restricted`. This is what makes the endpoint, the
credentials and the sandbox policy agk's alone: settings `env` cannot reroute the worker, and the
merged sandbox lists cannot gain the user's exclusions or domains. The cost is the user's agterm
agent-status hooks, so the applier's settings add the same status hooks the claude reviewer has
(`agk review hook active|completed|blocked` on `UserPromptSubmit`, `Stop`/`StopFailure` and the
`permission_prompt` notification) next to agk's turn-state hooks. Alternative: refuse to start
when the user's settings hold conflicting keys; rejected because it has to track every Claude key
that can widen a sandbox or reroute a request, and it fails users for unrelated settings.

### Arguments cannot reroute a provider worker
`extra_args` of a worker with a provider are checked at resolution, like the reviewer guard: the
flags of the "Worker arguments cannot reroute a provider worker" requirement are refused with an
error naming the argument and the key. The claude applier's mandatory flags (`--permission-mode`,
`--settings`, `--setting-sources`, `--append-system-prompt-file`) also move after the tuning for a
provider worker, as a second line of defence; a native applier's argv stays byte-identical.

### Endpoint resolved once and pinned
The endpoint is normalized from `OLLAMA_HOST` (scheme `http://` and port `11434` added when missing,
trailing `/` dropped) when the run starts and stored with the worker in `worker.json`, so follow-up
rounds and inline resumes use the same server. Old run directories have no provider and keep running
natively.

### Sandboxed claude applier
For a claude applier on `ollama`, `applierSettings` adds:

```json
"sandbox": {
  "enabled": true,
  "failIfUnavailable": true,
  "autoAllowBashIfSandboxed": true,
  "allowUnsandboxedCommands": false,
  "network": { "allowedDomains": [ ...defaults, ...sandbox_domains ], "strictAllowlist": true }
}
```

and `WebFetch` and `WebSearch` to the deny list (they are not covered by the sandbox and would open a
permission prompt in a companion). The default permission mode becomes `acceptEdits`; `auto` is
refused at resolution; other modes stay a user choice. Alternative `bypassPermissions` + deny: no
file-system confinement of a local model, rejected as the default.

The default domains live in an embedded asset (one host per line, comments allowed) so the list is
reviewable: Go (`proxy.golang.org`, `sum.golang.org`, `storage.googleapis.com`), GitHub
(`github.com`, `codeload.github.com`, `objects.githubusercontent.com`, `raw.githubusercontent.com`),
npm/yarn (`registry.npmjs.org`, `registry.yarnpkg.com`), Python (`pypi.org`,
`files.pythonhosted.org`), Rust (`crates.io`, `index.crates.io`, `static.crates.io`).

### Provider check before anything is created
`agk apply start` and `agk review start` call an injectable `Env.ProviderModels(ctx, endpoint)`
(production: `GET <endpoint>/api/tags` with a short timeout) after resolving the config and before
the run directory, worktree, pull or companion. A model without a tag is compared as `:latest`.
This turns "a companion that hangs on a dead server" into an exit 1 with the fix in the message. A
re-review round does not re-check: the run already proved the server, and a failure then shows in
the worker as today.

### Same-worker warning on the model
Two roles on the same non-native provider with the same model are the same model whatever the
harness, so the warning fires; otherwise identity is (harness, provider, model).

## Risks / Trade-offs

- [The sandbox's file-system write allowlist may not cover tool caches outside the repo (Go module
  cache, npm cache), so `go mod download` can still fail after the network allows it] → a task
  checks it end to end; if it fails, add the standard cache directories to the sandbox's write
  allowlist in the same settings block, documented in README.
- [Claude Code renames or drops a sandbox key] → the settings are one embedded block covered by a
  test that pins its shape; `failIfUnavailable` makes a broken sandbox fail loudly instead of running
  unconfined.
- [Small local models may not follow the round-report protocol] → unchanged agk behavior: a round
  without a valid report ends as `needs-human` `no-report`.
- [Local models are slow (2-3 minutes for a trivial turn in the spike)] → README advice; no timeout
  change in this change.
- [`--effort` meaning for a non-Anthropic model is unknown] → passed through unchanged; README notes
  it may be ignored.
- [Ollama's default context is too small for an agent] → README tells the user to set
  `OLLAMA_CONTEXT_LENGTH` to 64k or more.

## Migration Plan

Additive. Existing configs and run directories have no provider and behave as before. Rollback is
removing `provider` from the config.
