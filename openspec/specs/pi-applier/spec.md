# pi-applier Specification

## Purpose
Runs the applier on the pi coding agent (`pi` CLI) against a model on Ollama, with a configuration
agk owns, so a local model gets a small system prompt and a context limit set per run.

## Requirements
### Requirement: Consent to run pi unsandboxed
pi has no sandbox and no permission prompts. `agk apply start` SHALL start a pi applier only when its resolved configuration has `unsandboxed` `true`. Otherwise it SHALL exit 1, before any pull, commit, worktree, run directory or companion, with an error saying that pi runs every command with the user's permissions and naming the key `unsandboxed` and the `[applier]` table.

#### Scenario: No consent
- **GIVEN** no config file sets `unsandboxed`
- **WHEN** the user runs `agk apply start add-auth --applier pi@ollama:inkling-2-mini`
- **THEN** the command exits 1 with the error naming `unsandboxed`, and no run directory or companion exists

#### Scenario: Consent in the user file
- **GIVEN** the user file sets `[applier] unsandboxed = true`
- **WHEN** the user runs `agk apply start add-auth --applier pi@ollama:inkling-2-mini` and the Ollama check passes
- **THEN** the applier starts

### Requirement: pi configuration owned by the run
A pi applier SHALL run with a configuration directory inside its run directory, written by `agk apply start` and passed to pi for every round. It SHALL hold the Ollama provider with the run's recorded endpoint followed by `/v1` and the worker's model, and agk's status extension. pi SHALL read no file of the user's pi configuration directory (credentials, settings, models, extensions, skills, prompt templates, sessions).

#### Scenario: User pi configuration ignored
- **GIVEN** `~/.pi/agent/settings.json` names another default provider and `~/.pi/agent/extensions/` holds an extension
- **WHEN** a pi applier starts
- **THEN** pi runs on the Ollama endpoint and model of the run, and the user's extension is not loaded

#### Scenario: Endpoint from OLLAMA_HOST
- **GIVEN** `OLLAMA_HOST=gpu-box`
- **WHEN** `agk apply start add-auth --applier pi@ollama:inkling-2-mini` runs
- **THEN** the run's pi configuration sends requests to `http://gpu-box:11434/v1`

### Requirement: pi loads only what agk passes
A pi applier SHALL start with extension discovery, skills and prompt templates switched off and only agk's status extension loaded, SHALL ignore project-local pi resources (`.pi/` settings, extensions, skills, prompts, system-prompt files) without asking, and SHALL skip startup network operations. These settings SHALL come after the user's `extra_args`.

#### Scenario: Project pi resources in the repository
- **GIVEN** the repository has `.pi/extensions/x.ts` and `.pi/settings.json`
- **WHEN** a pi applier starts
- **THEN** neither is loaded and no project-trust prompt is shown

### Requirement: pi applier gets both instruction files
A pi applier SHALL get the instructions of both `AGENTS.md` and `CLAUDE.md` of the root it works in. pi itself loads only one instruction file per directory (an `AGENTS` file first), so when that root has `CLAUDE.md` next to an `AGENTS.override.md`, `AGENTS.md` or `AGENTS.MD`, agk SHALL add `CLAUDE.md` to pi's system prompt. A root with only one of them SHALL get it once, from pi's own discovery.

#### Scenario: Both files in the root
- **GIVEN** the root has `AGENTS.md` with the line `marker-agents` and `CLAUDE.md` with the line `marker-claude`
- **WHEN** a pi applier starts
- **THEN** pi's context carries both markers, each once

#### Scenario: Only CLAUDE.md
- **GIVEN** the root has `CLAUDE.md` and no `AGENTS` file
- **WHEN** a pi applier starts
- **THEN** agk adds no instruction file of its own, and `CLAUDE.md` reaches pi once

### Requirement: pi context window from max_context
With `max_context` N set, the run's pi configuration SHALL give the model a context window of N tokens and set pi's compaction reserve and kept recent tail to N/4 each (rounded down), so pi starts compacting at 3N/4 and keeps at most about N/4 of recent messages. agk configures only this trigger and tail; the size of pi's summaries is up to the model. Without `max_context` the context window and the compaction settings SHALL be left to pi's defaults.

#### Scenario: max_context set
- **GIVEN** `[applier] max_context = 60000` and a pi applier on Ollama
- **WHEN** the applier starts
- **THEN** its pi configuration gives the model a context window of 60000 tokens, a compaction reserve of 15000 and a kept recent tail of 15000

#### Scenario: Smallest allowed max_context compacts
- **GIVEN** `[applier] max_context = 32768`
- **WHEN** a pi applier's conversation grows past 24576 tokens
- **THEN** pi starts a compaction that has older messages to summarize and keeps a recent tail of about 8192 tokens

#### Scenario: max_context unset
- **GIVEN** no `max_context` is configured
- **WHEN** a pi applier starts
- **THEN** its pi configuration sets no context window and no compaction reserve or kept tail

### Requirement: pi applier command line
A pi applier SHALL run pi with the worker's model on the Ollama provider, the worker's `effort` as pi's thinking level when set, a session id recorded in the run and kept in the run directory, the applier rules appended to pi's system prompt, and the first round's kickoff line as its first message. The user's `extra_args` SHALL come after the model and effort and before agk's mandatory settings.

#### Scenario: Effort as thinking level
- **GIVEN** `[applier] harness = "pi"`, `provider = "ollama"`, `model = "inkling-2-mini"`, `effort = "medium"` and `unsandboxed = true`
- **WHEN** the applier starts
- **THEN** pi runs model `inkling-2-mini` on the Ollama provider with thinking level `medium`, and the rules reach its system prompt, not the round prompt

### Requirement: pi applier companion
Inside agterm, a pi applier SHALL run interactively in a companion named `<change> · pi-apply r<k>` like the other appliers, and its follow-up rounds (`agk apply send`) SHALL be typed into the same pi session once its turn is over.

#### Scenario: pi applier starts in agterm
- **GIVEN** the applier resolves to `pi@ollama:inkling-2-mini` with `unsandboxed` `true`
- **WHEN** the agent in session S runs `agk apply start add-auth`
- **THEN** a companion `add-auth · pi-apply r1` appears under S running pi interactively, and stdout carries the companion id, the run dir and `"started"`

#### Scenario: Second round typed into the session
- **GIVEN** a pi applier whose round 1 report is written and whose turn is over
- **WHEN** `agk apply send <dir> findings.md` runs
- **THEN** one line pointing at `rounds/2/prompt.md` is typed into the same pi session and submitted

### Requirement: pi applier agent status
agk's pi extension SHALL set the companion's agent status to `active` when pi starts working on a message and to `completed` when pi has no automatic work left (retries and compaction included). It SHALL do nothing outside agterm and SHALL never stop pi's work when setting the status fails. A pi applier SHALL never be reported `blocked` or `needs-human` for a permission prompt.

#### Scenario: Turn ends
- **GIVEN** a pi applier writing its round 1 report
- **WHEN** pi finishes the turn and settles
- **THEN** the companion's agent status becomes `completed` and `agk apply wait` returns the round's outcome

### Requirement: Inline pi applier outside agterm
Outside agterm, a pi applier round SHALL run in the foreground with pi's JSON event stream, the round prompt line on stdin and the run's session, so a later round continues the same pi session. Its output SHALL reach the terminal and the round log rendered through `termsafe`.

#### Scenario: Two inline rounds
- **GIVEN** `AGTERM_ENABLED` is unset and a pi applier run whose round 1 ended
- **WHEN** `agk apply send <dir> findings.md` runs
- **THEN** round 2 runs in the foreground in the same pi session as round 1

### Requirement: pi worker arguments cannot reroute it
`agk` SHALL refuse `extra_args` of a pi worker that change its model, provider, credentials, configuration directory, session, extensions, skills, prompt templates, project trust, system prompt, instruction files or output mode, written as `--flag`, `--flag=value` or a short flag, and the bare `--`, which would end pi's option parsing before agk's settings. The error SHALL name the argument and `applier.extra_args`, before any run directory or companion.

#### Scenario: Model in extra_args
- **GIVEN** `[applier] harness = "pi"`, `provider = "ollama"`, `model = "m"`, `unsandboxed = true` and `extra_args = ["--model=other"]`
- **WHEN** the user runs `agk apply start c`
- **THEN** it exits 1 naming `--model=other` and `applier.extra_args`, and no run directory is created

#### Scenario: Every rerouting flag refused
- **WHEN** a pi applier's `extra_args` carry any of `--model`, `--provider`, `--api-key`, `--models`, `--agent-dir`, `--session`, `--session-id`, `--session-dir`, `--continue`, `-c`, `--resume`, `-r`, `--fork`, `--no-session`, `--extension`, `-e`, `--approve`, `-a`, `--skill`, `--prompt-template`, `--system-prompt`, `--append-system-prompt`, `--no-context-files`, `-nc`, `--mode`, `--print` or `-p`
- **THEN** `agk apply start` exits 1 naming that argument

#### Scenario: End of options refused
- **GIVEN** a pi applier with `extra_args = ["--"]`
- **WHEN** the user runs `agk apply start c`
- **THEN** it exits 1 naming `--` and `applier.extra_args`, before any worktree, run directory or companion

#### Scenario: Harmless tuning passes
- **GIVEN** the same applier with `extra_args = ["--tools", "read,bash,edit,write"]`
- **WHEN** the user runs `agk apply start c`
- **THEN** the arguments are passed to pi before agk's mandatory settings
