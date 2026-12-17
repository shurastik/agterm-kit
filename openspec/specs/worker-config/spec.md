# worker-config Specification

## Purpose
Decides which agent harness, model and options each agk worker role (applier, reviewer) runs with,
from command-line flags, an optional per-repository file, a per-user file and built-in defaults.

## Requirements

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

### Requirement: Configuration sources and precedence
For each role key, agk SHALL take the value from the first source that sets it: the role flag, then `.agk.toml` in the repository root, then `$XDG_CONFIG_HOME/agk/config.toml` (default `~/.config/agk/config.toml`), then the built-in default. A missing file SHALL be skipped silently.

#### Scenario: Repository file overrides the user file
- **GIVEN** the user file sets `[reviewer] model = "gpt-5.5"` and `effort = "high"`, and `.agk.toml` sets `[reviewer] effort = "medium"`
- **WHEN** a review is started in that repository
- **THEN** the reviewer runs with model `gpt-5.5` and effort `medium`

#### Scenario: XDG config home
- **GIVEN** `XDG_CONFIG_HOME=/x` and `/x/agk/config.toml` sets `[applier] model = "claude-sonnet-5-5"`
- **WHEN** the user runs `agk config`
- **THEN** the applier model is `claude-sonnet-5-5` with source `/x/agk/config.toml`

### Requirement: Role flag
`agk apply start` SHALL accept `--applier` and `agk review start` `--reviewer`, each `HARNESS[@PROVIDER][:MODEL]` (`agk config` both). When the flag names a harness or a provider other than the one the files resolve to, the file values for `model`, `effort`, `extra_args` and `permission_mode` SHALL be dropped for that role. `agk apply start` SHALL also accept `--worktree` and `--no-worktree`, which set the applier's `worktree` to true or false with source `flag`; passing both SHALL be refused.

#### Scenario: Model override for one run
- **GIVEN** the user file sets `[reviewer] harness = "codex"` and `effort = "high"`
- **WHEN** the user runs `agk review start --reviewer codex:gpt-5.5-mini`
- **THEN** the reviewer runs codex with model `gpt-5.5-mini` and effort `high`

#### Scenario: Harness switch drops foreign options
- **GIVEN** the user file sets `[reviewer] harness = "codex"`, `model = "gpt-5.5"` and `extra_args = ["--profile", "review"]`
- **WHEN** the user runs `agk review start --reviewer claude`
- **THEN** the reviewer runs claude with its default model and without `--profile review`

#### Scenario: Provider switch drops foreign options
- **GIVEN** the user file sets `[applier] harness = "claude"`, `model = "sonnet"`, `effort = "high"` and `permission_mode = "auto"`
- **WHEN** the user runs `agk config --applier claude@ollama:inkling-2-mini`
- **THEN** the applier is `claude` on `ollama` with model `inkling-2-mini`, no effort and `permission_mode` `acceptEdits` with source `default`

#### Scenario: Malformed flag
- **WHEN** the user passes `--applier gemini`, `--applier claude:`, `--applier claude@:m` or `--applier claude@lmstudio:m`
- **THEN** the command exits 1 with an error naming the flag and the accepted harnesses and providers, before any companion or run directory is created

#### Scenario: Worktree off for one run
- **GIVEN** the user file sets `[applier] worktree = true`
- **WHEN** the user runs `agk apply start add-auth --no-worktree`
- **THEN** the applier runs in the main checkout, and no worktree, pull or commit happens

#### Scenario: Both worktree flags
- **WHEN** the user runs `agk apply start add-auth --worktree --no-worktree`
- **THEN** the command exits 1 naming both flags, before any pull, commit, worktree, companion or run directory

### Requirement: Configuration validation
agk SHALL reject a config file that is not valid TOML, has a table other than `[applier]` and `[reviewer]`, a key it does not know, an unknown harness, a value of the wrong type, `permission_mode` outside `[applier]` or for a codex applier, `worktree` outside `[applier]`, or an `extra_args` entry containing a backslash or a line break. The error SHALL name the file and the offending table or key, and the command SHALL exit 1 without starting a worker.

#### Scenario: Typo in a key
- **GIVEN** `.agk.toml` contains `[reviewer] modle = "x"`
- **WHEN** the user runs `agk review start`
- **THEN** it exits 1 with an error naming `.agk.toml` and `reviewer.modle`, and no run directory is created

#### Scenario: Unquotable extra argument
- **GIVEN** the user file sets `[applier] extra_args = ["--x\nrm"]`
- **WHEN** the user runs `agk apply start c`
- **THEN** it exits 1 with an error naming `applier.extra_args`

#### Scenario: Worktree on the reviewer
- **GIVEN** `.agk.toml` contains `[reviewer] worktree = true`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml` and `reviewer.worktree`

#### Scenario: Worktree of the wrong type
- **GIVEN** `.agk.toml` contains `[applier] worktree = "yes"`
- **WHEN** the user runs `agk apply start c`
- **THEN** it exits 1 with an error naming `.agk.toml` and `applier.worktree`, and no worktree, commit or run directory is created

### Requirement: Run pinned to its resolved configuration
Each run directory SHALL record the worker configuration resolved when it was started, and every later step of that run (follow-up rounds, resume, inline continuation) SHALL use the recorded configuration, ignoring later changes to the files.

#### Scenario: Config changed mid-run
- **GIVEN** a review started with reviewer `codex`
- **WHEN** the user edits the user file to `harness = "claude"` and then runs `agk review send <dir>`
- **THEN** round 2 still resumes the codex session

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

### Requirement: Same worker on both roles is flagged
When the applier and the reviewer resolve to the same harness, the same provider and the same model (an unset model counts as the same), or to the same provider other than none with the same model whatever their harnesses, `agk config`, `agk apply start` and `agk review start` SHALL print a warning on stderr that the review is not independent, and SHALL still proceed.

#### Scenario: Claude reviews claude
- **GIVEN** both roles resolve to `claude` with no provider and no model
- **WHEN** the user runs `agk review start`
- **THEN** stderr carries the warning and the review starts

#### Scenario: Same local model behind two harnesses
- **GIVEN** the applier resolves to `claude@ollama:inkling-2-mini` and the reviewer to `codex@ollama:inkling-2-mini`
- **WHEN** the user runs `agk config`
- **THEN** stderr carries the warning

#### Scenario: Different providers are independent
- **GIVEN** the applier resolves to `claude@ollama:inkling-2-mini` and the reviewer to `codex` with no provider
- **WHEN** the user runs `agk review start`
- **THEN** stderr carries no such warning

### Requirement: Provider keys
Each role SHALL have the key `provider`, unset (the harness's own service) or `ollama`, and the applier the key `sandbox_domains`, a list of host names, default empty. A claude applier with provider `ollama` SHALL default `permission_mode` to `acceptEdits`.

#### Scenario: Provider set in a file
- **GIVEN** the user file sets `[applier] harness = "claude"`, `provider = "ollama"` and `model = "inkling-2-mini"`
- **WHEN** the user runs `agk config`
- **THEN** the applier is `claude` with provider `ollama`, model `inkling-2-mini` and `permission_mode` `acceptEdits` with source `default`

### Requirement: Provider in the role flag
In a role flag the model SHALL be everything after the first `:`, and the provider the text between `@` and that `:`. A flag without `@PROVIDER` SHALL mean no provider, so it switches a role whose files set a provider back to the harness's own service. A switch of harness or provider SHALL also drop the file values for `sandbox_domains`.

#### Scenario: Provider and tagged model in the flag
- **WHEN** the user runs `agk apply start c --applier claude@ollama:inkling-2-mini:26b-a5b-nvfp4`
- **THEN** the applier is `claude` with provider `ollama` and model `inkling-2-mini:26b-a5b-nvfp4`, all with source `flag`

#### Scenario: Flag without provider leaves the provider
- **GIVEN** the user file sets `[applier] harness = "claude"`, `provider = "ollama"`, `model = "inkling-2-mini"` and `sandbox_domains = ["x.example"]`
- **WHEN** the user runs `agk config --applier claude:sonnet`
- **THEN** the applier is `claude` with no provider, model `sonnet`, `permission_mode` `auto` and empty `sandbox_domains`

### Requirement: Provider key validation
agk SHALL reject a config file with an unknown `provider`, `sandbox_domains` outside `[applier]`, a `sandbox_domains` that is not a list of strings, or a `sandbox_domains` entry containing a backslash or a line break. The error SHALL name the file and the offending key, and the command SHALL exit 1 without starting a worker.

#### Scenario: Unknown provider
- **GIVEN** `.agk.toml` contains `[reviewer] provider = "lmstudio"`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml`, `reviewer.provider` and the accepted provider `ollama`

#### Scenario: Sandbox domains on the reviewer
- **GIVEN** `.agk.toml` contains `[reviewer] sandbox_domains = ["x.example"]`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml` and `reviewer.sandbox_domains`

### Requirement: Provider needs a model and a compatible permission mode
A role that resolves to a provider SHALL have a model, and a claude applier on provider `ollama` SHALL NOT have `permission_mode` `auto`; a role that does not resolve to a claude applier on `ollama` SHALL NOT have `sandbox_domains`. Each violation SHALL exit 1 with an error naming the role, the key and its source, before any run directory, companion, pull, commit or worktree is created.

#### Scenario: Provider without a model
- **GIVEN** the user file sets `[applier] provider = "ollama"` and no model
- **WHEN** the user runs `agk apply start c`
- **THEN** it exits 1 with an error naming `applier.model` and the provider, and no run directory is created

#### Scenario: Auto mode on Ollama
- **GIVEN** `.agk.toml` sets `[applier] provider = "ollama"`, `model = "inkling-2-mini"` and `permission_mode = "auto"`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `applier.permission_mode`, `auto` and `.agk.toml`

#### Scenario: Sandbox domains without the sandbox
- **GIVEN** the user file sets `[applier] harness = "codex"`, `provider = "ollama"`, `model = "m"` and `sandbox_domains = ["x.example"]`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `applier.sandbox_domains` and the user file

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

### Requirement: Generation timeout key
The applier SHALL have the key `generation_timeout`, a whole number of seconds, default 900, set in config files only: how long a pi applier's response may stream without starting a tool call before agk stops it. A harness or provider switch SHALL keep it, and it SHALL have no effect on a claude or codex applier. `agk config` SHALL show it with its source, and a run SHALL record the value it started with.

#### Scenario: Default
- **GIVEN** no `generation_timeout` is configured
- **WHEN** the user runs `agk config`
- **THEN** the applier shows `generation_timeout` 900 from the default

#### Scenario: Set in the project file
- **GIVEN** `.agk.toml` sets `[applier] generation_timeout = 600`
- **WHEN** a pi applier starts
- **THEN** its run records 600 and its extension stops a response that streamed 601 seconds without a tool call

#### Scenario: Kept across a provider switch
- **GIVEN** the user file sets `[applier] generation_timeout = 1200` and `harness = "claude"`
- **WHEN** the user runs `agk config --applier pi@ollama:m`
- **THEN** the applier is `pi` with `generation_timeout` 1200 from the user file

### Requirement: Generation timeout key validation
A `generation_timeout` that is not a positive whole number, or the key in `[reviewer]`, SHALL be refused, naming the file and the key.

#### Scenario: Wrong value
- **GIVEN** `.agk.toml` sets `[applier] generation_timeout = 0`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml` and `applier.generation_timeout`

#### Scenario: On the reviewer
- **GIVEN** `.agk.toml` sets `[reviewer] generation_timeout = 600`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml` and `reviewer.generation_timeout`
