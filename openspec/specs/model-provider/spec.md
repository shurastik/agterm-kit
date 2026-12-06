# model-provider Specification

## Purpose
Launches an agk worker against a model provider other than its harness's own service (today Ollama):
the endpoint wiring per harness, the sandbox a claude applier runs in there, and the check that the
provider can serve the model before a run starts.

## Requirements

### Requirement: Ollama endpoint
For a worker with provider `ollama`, agk SHALL take the endpoint from the caller's `OLLAMA_HOST` when it is set and from `http://localhost:11434` otherwise. A value without a scheme SHALL get `http://`, a value without a port `:11434`, and a trailing `/` SHALL be dropped. The run SHALL record the endpoint when it starts and use the recorded one in every later round.

#### Scenario: Default endpoint
- **GIVEN** `OLLAMA_HOST` is unset and the applier resolves to provider `ollama`
- **WHEN** the user runs `agk apply start c`
- **THEN** the applier's endpoint is `http://localhost:11434` and the run records it

#### Scenario: Host without scheme and port
- **GIVEN** `OLLAMA_HOST=gpu-box`
- **WHEN** a worker with provider `ollama` starts
- **THEN** its endpoint is `http://gpu-box:11434`

#### Scenario: Endpoint pinned to the run
- **GIVEN** a review started with provider `ollama` while `OLLAMA_HOST` was unset
- **WHEN** the user sets `OLLAMA_HOST=other:9999` and runs `agk review send <dir>`
- **THEN** the next round still uses `http://localhost:11434`

### Requirement: Claude worker on Ollama
A claude worker with provider `ollama` SHALL run with `ANTHROPIC_BASE_URL` set to the endpoint, `ANTHROPIC_AUTH_TOKEN` set to `ollama`, `ANTHROPIC_API_KEY` empty, and `ANTHROPIC_DEFAULT_HAIKU_MODEL`, `ANTHROPIC_DEFAULT_SONNET_MODEL`, `ANTHROPIC_DEFAULT_OPUS_MODEL`, `ANTHROPIC_SMALL_FAST_MODEL` and `CLAUDE_CODE_SUBAGENT_MODEL` set to its model, overriding the caller's values, and `--model` set to its model.

#### Scenario: Claude applier companion on Ollama
- **GIVEN** the applier resolves to `claude`, provider `ollama`, model `inkling-2-mini`, inside agterm
- **WHEN** the user runs `agk apply start c`
- **THEN** the companion command sets those eight variables with the endpoint and `inkling-2-mini`, and runs `claude` with `--model inkling-2-mini`

#### Scenario: Caller's Anthropic key is not used
- **GIVEN** the caller's environment has `ANTHROPIC_API_KEY=sk-real` and the reviewer resolves to `claude` on `ollama`
- **WHEN** an inline review runs outside agterm
- **THEN** the claude process sees `ANTHROPIC_API_KEY` empty and `ANTHROPIC_BASE_URL` set to the endpoint

### Requirement: Other backends switched off for a claude worker on Ollama
A claude worker with provider `ollama` SHALL run without the variables that select another Claude backend: `CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_VERTEX`, `CLAUDE_CODE_USE_FOUNDRY`, `CLAUDE_CODE_USE_ANTHROPIC_AWS`, `CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD`, `CLAUDE_CODE_USE_MANTLE`, `CLAUDE_CODE_USE_GATEWAY` and `CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST`, nor `ANTHROPIC_UNIX_SOCKET`, which reroutes the transport, whatever the caller's environment or the companion's login shell sets.

#### Scenario: Inherited Bedrock selector
- **GIVEN** the caller's environment has `CLAUDE_CODE_USE_BEDROCK=1` and the applier resolves to `claude` on `ollama`
- **WHEN** the applier starts in a companion, and when a headless round runs outside agterm
- **THEN** the claude process has no `CLAUDE_CODE_USE_BEDROCK` variable

#### Scenario: Every backend selector removed for both roles
- **GIVEN** the caller's environment sets each of the eight backend variables to `1` and `ANTHROPIC_UNIX_SOCKET` to `/tmp/fwd.sock`
- **WHEN** a claude applier and a claude reviewer on `ollama` start, in a companion and inline
- **THEN** none of those nine variables reaches either claude process

#### Scenario: Native worker keeps its backend selector
- **GIVEN** the caller's environment has `CLAUDE_CODE_USE_MANTLE=1` and a claude worker with no provider
- **WHEN** it starts
- **THEN** its environment still has `CLAUDE_CODE_USE_MANTLE=1`

### Requirement: Claude worker on Ollama ignores the user's settings files
A claude worker with provider `ollama` SHALL load no user, project or local Claude settings file, so their `env`, permissions, hooks and sandbox entries cannot change its endpoint, credentials, model or confinement; only managed settings and the settings agk passes apply. agk's settings for a claude applier on `ollama` SHALL set its agent status the way the claude reviewer's hooks do.

#### Scenario: User settings env ignored
- **GIVEN** `~/.claude/settings.json` sets `env.ANTHROPIC_BASE_URL` to `https://gateway.example` and `env.ANTHROPIC_API_KEY`
- **WHEN** a claude applier on `ollama` runs a turn
- **THEN** its requests go to the Ollama endpoint without that key

#### Scenario: User sandbox exclusions and domains ignored
- **GIVEN** `~/.claude/settings.json` sets `sandbox.excludedCommands = ["python *"]`, allows `Bash(python *)` and adds `sandbox.network.allowedDomains = ["example.com"]`
- **WHEN** a claude applier on `ollama` runs `python -c "open('/Users/x/out','w')"` and `curl https://example.com`
- **THEN** the python command runs inside the sandbox and cannot write outside the allowed paths, and the request to `example.com` is denied

#### Scenario: Companion status without the user's hooks
- **GIVEN** a claude applier on `ollama` in an agterm companion
- **WHEN** a turn starts, ends, or opens a permission prompt
- **THEN** the companion's agent status becomes `active`, `completed` or `blocked` respectively

### Requirement: Worker arguments cannot reroute a provider worker
For a worker with a provider, agk SHALL refuse `extra_args` that change its model, endpoint, settings or confinement: for claude `--model`, `--settings`, `--setting-sources`, `--bare`, and for the applier also `--permission-mode`, `--dangerously-skip-permissions`, `--allow-dangerously-skip-permissions` and `--add-dir`; for codex `-m`, `--model`, `--oss`, `--local-provider`, `-p`, `--profile`, and `-c` keys starting with `model_provider`. agk's own flags SHALL come after the user's.

#### Scenario: Settings replaced through extra_args
- **GIVEN** the user file sets `[applier] harness = "claude"`, `provider = "ollama"`, `model = "m"` and `extra_args = ["--settings", "/x/custom.json"]`
- **WHEN** the user runs `agk apply start c` or `agk config`
- **THEN** it exits 1 with an error naming `--settings` and `applier.extra_args`, and no run directory is created

#### Scenario: Auto mode through extra_args
- **GIVEN** a claude applier on `ollama` with `extra_args = ["--permission-mode", "auto"]`
- **WHEN** the user runs `agk apply start c`
- **THEN** it exits 1 with an error naming `--permission-mode`

#### Scenario: Codex provider override
- **GIVEN** a codex reviewer on `ollama` with `extra_args = ["-c", "model_provider=openai"]`
- **WHEN** the user runs `agk review start`
- **THEN** it exits 1 with an error naming `model_provider`

#### Scenario: Native worker arguments unchanged
- **GIVEN** a claude applier with no provider and `extra_args = ["--settings", "/x/custom.json"]`
- **WHEN** the user runs `agk apply start c`
- **THEN** the applier starts as before this change

### Requirement: Codex worker on Ollama
A codex worker with provider `ollama` SHALL run with `--oss --local-provider ollama`, `-m` set to the worker's model, and `CODEX_OSS_BASE_URL` set to the endpoint followed by `/v1`, overriding the caller's value of that variable. The flags SHALL come after the user's `extra_args`.

#### Scenario: Codex reviewer on Ollama
- **GIVEN** the reviewer resolves to `codex`, provider `ollama`, model `qwen3.8:27b-mlx`
- **WHEN** the user runs `agk review start`
- **THEN** the reviewer runs codex with `-m qwen3.8:27b-mlx`, `--oss`, `--local-provider ollama` and `CODEX_OSS_BASE_URL=http://localhost:11434/v1`, and keeps its read-only sandbox flags

### Requirement: Provider wiring on every path
The provider wiring SHALL apply the same way to an interactive companion, a headless applier turn, an inline review turn and every later round of the run, for both roles.

#### Scenario: Inline applier round
- **GIVEN** the applier resolves to `claude` on `ollama` and `AGTERM_ENABLED` is unset
- **WHEN** the user runs `agk apply start c` and later `agk apply send <dir> notes.md`
- **THEN** both headless turns run with the Ollama variables

#### Scenario: Native worker unchanged
- **GIVEN** a worker with no provider
- **WHEN** it starts
- **THEN** agk sets none of the Ollama variables or flags, and the worker runs as before this change

### Requirement: Sandboxed claude applier on Ollama
A claude applier with provider `ollama` SHALL run with Claude Code's Bash sandbox enabled, failing when the sandbox is unavailable, no way to run a command outside the sandbox, agk's deny rules, and the `WebFetch` and `WebSearch` tools denied. Every Bash command that no deny rule matches SHALL run inside the sandbox without a permission prompt, in the foreground and in the background (`run_in_background`), whatever its shape (pipes, redirections, compound commands). A sandboxed command SHALL be able to listen on a loopback port and connect to it, so a test server or an E2E gate runs; this SHALL hold from the start of the run, without a change to its settings. Its permission mode SHALL be `acceptEdits` unless configured.

#### Scenario: Shell confined to the sandbox
- **GIVEN** a claude applier on `ollama`
- **WHEN** it runs `touch ~/outside.txt`
- **THEN** the command fails and no file is created outside the allowed paths

#### Scenario: Deny rules still apply
- **GIVEN** a claude applier on `ollama`
- **WHEN** it runs `git push --force origin main`
- **THEN** the command is denied by its settings

#### Scenario: Background command runs without a prompt
- **GIVEN** a claude applier on `ollama`
- **WHEN** it runs `npx playwright test > $TMPDIR/e2e.log 2>&1; echo "EXIT=$?"` with `run_in_background`
- **THEN** the command runs inside the sandbox and no permission prompt opens

#### Scenario: Denied command in the background
- **GIVEN** a claude applier on `ollama`
- **WHEN** it runs `git commit -m x` with `run_in_background`
- **THEN** the command is denied by its settings and does not run

#### Scenario: Test server on a loopback port
- **GIVEN** a claude applier on `ollama` at the start of round 1
- **WHEN** it runs a command that listens on `127.0.0.1` on a free port and a second command that connects to that port
- **THEN** both succeed, with no `EPERM` and no permission prompt

#### Scenario: Host outside the allowlist stays denied
- **GIVEN** a claude applier on `ollama` whose `sandbox_domains` do not list `example.com`
- **WHEN** it runs `curl https://example.com`
- **THEN** the connection is denied without a permission prompt

#### Scenario: Default permission mode
- **GIVEN** the applier resolves to `claude` on `ollama` with no `permission_mode` configured
- **WHEN** the user runs `agk config`
- **THEN** the applier's `permission_mode` is `acceptEdits` with source `default`

#### Scenario: Native claude applier keeps its settings
- **GIVEN** the applier resolves to `claude` with no provider
- **WHEN** it starts
- **THEN** its settings carry no sandbox block, no `allow` rule of agk's, and its default permission mode is `auto`

### Requirement: Sandbox network allowlist
The network of a sandboxed claude applier SHALL be limited to an allowlist: the default domains shipped with agk (package registries and source hosts) plus the applier's `sandbox_domains`. A host outside the list SHALL be denied without a permission prompt.

#### Scenario: Registry reachable
- **GIVEN** a claude applier on `ollama`
- **WHEN** it runs `curl -sS https://proxy.golang.org/`
- **THEN** the sandbox does not block the connection

#### Scenario: Unlisted host denied without a prompt
- **GIVEN** a claude applier on `ollama` running in a companion
- **WHEN** it runs `curl https://example.com`
- **THEN** the request is denied, no permission prompt opens and the applier keeps working

#### Scenario: Extra domain from the config
- **GIVEN** `.agk.toml` sets `[applier] sandbox_domains = ["goproxy.corp.example"]` for a claude applier on `ollama`
- **WHEN** the applier starts
- **THEN** its allowlist holds the default domains and `goproxy.corp.example`

### Requirement: Provider check before a run
Before creating a run directory or a companion, `agk apply start` and `agk review start` SHALL check every role they start that has provider `ollama`: the endpoint SHALL answer and list the worker's model (a model without a tag counts as `:latest`). Otherwise the command SHALL exit 1 with an error naming the endpoint, or the model and `ollama pull <model>`.

#### Scenario: Server not running
- **GIVEN** nothing listens on the endpoint
- **WHEN** the user runs `agk apply start c` with the applier on `ollama`
- **THEN** it exits 1 naming the endpoint, and no run directory, companion, pull, commit or worktree is created

#### Scenario: Model not pulled
- **GIVEN** the server answers but does not list `inkling-2-mini:latest`
- **WHEN** the user runs `agk review start --reviewer claude@ollama:inkling-2-mini`
- **THEN** it exits 1 with an error naming `inkling-2-mini` and `ollama pull inkling-2-mini`, and no run directory is created

#### Scenario: Tagged model present
- **GIVEN** the server lists `inkling-2-mini:26b-a5b-nvfp4`
- **WHEN** a worker with that model on `ollama` starts
- **THEN** the check passes

### Requirement: Claude applier on Ollama starts without MCP servers and skills
A claude applier with provider `ollama` SHALL start with no MCP server from the user's settings, project files or plugins (only one its `extra_args` name with `--mcp-config` runs), and with skills and custom slash commands disabled, so its first prompt carries none of their instructions or tool definitions. The flags that do this SHALL come after the user's `extra_args`. A claude applier with no provider SHALL start as before.

#### Scenario: Ollama applier argv
- **GIVEN** the applier resolves to `claude` on `ollama`
- **WHEN** `agk apply start` starts it in a companion
- **THEN** its command line carries `--strict-mcp-config` and `--disable-slash-commands`, after the user's `extra_args`

#### Scenario: Headless turn on Ollama
- **GIVEN** the applier resolves to `claude` on `ollama` and runs outside agterm
- **WHEN** a headless turn runs
- **THEN** its command line carries `--strict-mcp-config` and `--disable-slash-commands`

#### Scenario: Native applier unchanged
- **GIVEN** the applier resolves to `claude` with no provider
- **WHEN** `agk apply start` starts it
- **THEN** its command line carries neither `--strict-mcp-config` nor `--disable-slash-commands`
