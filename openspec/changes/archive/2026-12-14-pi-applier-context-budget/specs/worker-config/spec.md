# Spec Delta

## MODIFIED Requirements

### Requirement: Worker roles and defaults
agk SHALL know two worker roles, `applier` and `reviewer`. Each SHALL resolve to a harness (`claude`, `codex`, or `pi` for the applier) plus optional `provider`, `model`, `effort`, `extra_args` and `max_context`; a claude applier also has `permission_mode` (default `auto`), and any applier has `worktree` (default `false`), which a harness switch keeps. Without any configuration the applier SHALL be `claude` and the reviewer `codex`, both with no provider and the harness's own default model.

#### Scenario: No configuration at all
- **GIVEN** no config files exist and no worker flags are passed
- **WHEN** the user runs `agk config`
- **THEN** it reports applier harness `claude` with `permission_mode` `auto`, `worktree` `false`, `unsandboxed` `false` and empty `sandbox_domains`, and reviewer harness `codex`, each with no provider, no model, no effort, no extra args and no `max_context`, and source `default`

#### Scenario: Harness switch keeps worktree
- **GIVEN** the user file sets `[applier] harness = "claude"` and `worktree = true`
- **WHEN** the user runs `agk config --applier codex`
- **THEN** the applier is `codex` with `worktree` `true` from the user file

### Requirement: Show the resolved configuration
`agk config [--applier H[@P][:M]] [--reviewer H[@P][:M]]` SHALL print one JSON object with an `applier` and a `reviewer` entry, each listing `harness`, `provider`, `model`, `effort`, `extra_args`, `max_context` when set, for a claude applier `permission_mode`, and for the applier `worktree`, `unsandboxed` and `sandbox_domains`, and for every key the source it came from (`flag`, a file path, or `default`). It SHALL exit 1 on any validation error.

#### Scenario: Sources shown per key
- **GIVEN** `.agk.toml` sets `[applier] effort = "high"` and nothing else is configured
- **WHEN** the user runs `agk config`
- **THEN** the applier entry has `effort` `high` with source `<repo>/.agk.toml` and `harness` `claude` with source `default`

#### Scenario: Worktree source shown
- **GIVEN** the user file sets `[applier] worktree = true`
- **WHEN** the user runs `agk config`
- **THEN** the applier entry has `worktree` `true` with the user file as its source

#### Scenario: Provider source shown
- **GIVEN** `.agk.toml` sets `[reviewer] provider = "ollama"` and `model = "qwen3.8:27b-mlx"`
- **WHEN** the user runs `agk config`
- **THEN** the reviewer entry has `provider` `ollama` and `model` `qwen3.8:27b-mlx`, both with source `<repo>/.agk.toml`

#### Scenario: Context budget and consent shown
- **GIVEN** the user file sets `[applier] unsandboxed = true` and `.agk.toml` sets `[applier] max_context = 120000`
- **WHEN** the user runs `agk config`
- **THEN** the applier entry has `max_context` `120000` with source `<repo>/.agk.toml` and `unsandboxed` `true` with the user file as its source

## ADDED Requirements

### Requirement: pi harness only as an applier on Ollama
The harness `pi` SHALL be accepted only for the applier and only with provider `ollama`. A `[reviewer] harness = "pi"`, a `--reviewer pi…` flag, or an applier that resolves to `pi` with no provider SHALL be refused with an error naming the source and the role, and the command SHALL exit 1 before any run directory or companion.

#### Scenario: pi reviewer in a file
- **GIVEN** `.agk.toml` sets `[reviewer] harness = "pi"`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml` and `reviewer.harness`

#### Scenario: pi reviewer flag
- **WHEN** the user runs `agk review start --reviewer pi@ollama:m`
- **THEN** it exits 1 with an error naming `--reviewer`, and no run directory is created

#### Scenario: pi applier without provider
- **WHEN** the user runs `agk config --applier pi:m`
- **THEN** it exits 1 with an error saying that the pi applier needs provider `ollama`

### Requirement: Context budget key
Each role SHALL have the key `max_context`, a whole number of tokens, unset by default: the context size at which the worker's harness starts compacting the conversation, a trigger and not a hard limit on a request's size. It SHALL be set in config files only. A switch of harness or provider SHALL drop it like `model`. A value that is not a positive whole number SHALL be refused, naming the file and the key.

#### Scenario: Provider switch drops max_context
- **GIVEN** the user file sets `[applier] harness = "claude"` and `max_context = 120000`
- **WHEN** the user runs `agk config --applier pi@ollama:m`
- **THEN** the applier has no `max_context`

#### Scenario: Wrong type
- **GIVEN** `.agk.toml` sets `[reviewer] max_context = "60k"`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml` and `reviewer.max_context`

### Requirement: Context budget minimum
A `max_context` below the worker's minimum SHALL be refused, naming the key, its source, the harness and the minimum. The minimum SHALL be 32768 tokens, and for a claude worker the larger of 32768 and the smallest `CLAUDE_CODE_AUTO_COMPACT_WINDOW` the supported Claude Code accepts. The command SHALL exit 1 before any run directory or companion.

#### Scenario: Too small for any harness
- **GIVEN** `.agk.toml` sets `[applier] max_context = 8000`
- **WHEN** the user runs `agk apply start c`
- **THEN** it exits 1 naming `applier.max_context`, `.agk.toml` and the minimum 32768

### Requirement: Context budget reaches claude and codex
For a claude worker with `max_context`, agk SHALL set `CLAUDE_CODE_AUTO_COMPACT_WINDOW` to it in the worker's environment, overriding the caller's value. For a codex worker it SHALL pass `-c model_auto_compact_token_limit=<value>` after the user's `extra_args`. Both SHALL apply to an interactive companion, a headless applier turn, an inline review turn and every later round, for both roles.

#### Scenario: Claude applier on Ollama with a budget
- **GIVEN** `[applier] harness = "claude"`, `provider = "ollama"`, `model = "m"` and `max_context = 120000`
- **WHEN** the applier starts in agterm
- **THEN** the companion's command line sets `CLAUDE_CODE_AUTO_COMPACT_WINDOW=120000`

#### Scenario: Codex reviewer inline
- **GIVEN** `[reviewer] harness = "codex"` and `max_context = 100000`, outside agterm
- **WHEN** `agk review start` runs the inline review
- **THEN** `codex exec` runs with `-c model_auto_compact_token_limit=100000` after the user's extra args

#### Scenario: No budget
- **GIVEN** no `max_context` is configured
- **WHEN** any worker starts
- **THEN** agk sets neither `CLAUDE_CODE_AUTO_COMPACT_WINDOW` nor `model_auto_compact_token_limit`

### Requirement: Consent key for an unsandboxed applier
The applier SHALL have the key `unsandboxed`, a boolean, default `false`, set in config files only: `true` lets agk start an applier harness that has no sandbox (pi). A harness or provider switch SHALL keep it. It SHALL have no effect on a claude or codex applier. Setting it in `[reviewer]` or to a non-boolean SHALL be refused, naming the file and the key.

#### Scenario: Consent kept across a flag switch
- **GIVEN** the user file sets `[applier] harness = "claude"` and `unsandboxed = true`
- **WHEN** the user runs `agk config --applier pi@ollama:m`
- **THEN** the applier is `pi` on `ollama` with `unsandboxed` `true` from the user file

#### Scenario: Consent on the reviewer
- **GIVEN** `.agk.toml` sets `[reviewer] unsandboxed = true`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml` and `reviewer.unsandboxed`
