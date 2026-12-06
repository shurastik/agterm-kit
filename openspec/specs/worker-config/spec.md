# worker-config Specification

## Purpose
Decides which agent harness, model and options each agk worker role (applier, reviewer) runs with,
from command-line flags, an optional per-repository file, a per-user file and built-in defaults.

## Requirements

### Requirement: Worker roles and defaults
agk SHALL know two worker roles, `applier` and `reviewer`. Each SHALL resolve to a harness (`claude` or `codex`) plus optional `provider`, `model`, `effort` and `extra_args`; a claude applier also has `permission_mode` (default `auto`), and the applier of either harness has `worktree` (default `false`), which a harness switch keeps. Without any configuration the applier SHALL be `claude` and the reviewer `codex`, both with no provider and the harness's own default model.

#### Scenario: No configuration at all
- **GIVEN** no config files exist and no worker flags are passed
- **WHEN** the user runs `agk config`
- **THEN** it reports applier harness `claude` with `permission_mode` `auto`, `worktree` `false` and empty `sandbox_domains`, and reviewer harness `codex`, each with no provider, no model, no effort and no extra args, and source `default`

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
`agk config [--applier H[@P][:M]] [--reviewer H[@P][:M]]` SHALL print one JSON object with an `applier` and a `reviewer` entry, each listing `harness`, `provider`, `model`, `effort`, `extra_args`, for a claude applier `permission_mode`, and for the applier `worktree` and `sandbox_domains`, and for every key the source it came from (`flag`, a file path, or `default`). It SHALL exit 1 on any validation error.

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
