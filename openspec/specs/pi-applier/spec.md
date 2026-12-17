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
With `max_context` N set, the run's pi configuration SHALL give the model a context window of N tokens, set pi's compaction reserve to N/4 and its kept recent tail setting (`keepRecentTokens`) to the smaller of N/4 and 8192 tokens (each rounded down), so pi starts compacting at 3N/4 and keeps a recent tail of about that size. pi cuts only between whole messages and keeps a tool result with its call, so one large tool result can make the kept tail larger than the setting; agk does not bound it further. agk configures only this trigger and tail; the size of pi's summaries is up to the model. Without `max_context` the context window and the compaction settings SHALL be left to pi's defaults.

#### Scenario: max_context set
- **GIVEN** `[applier] max_context = 60000` and a pi applier on Ollama
- **WHEN** the applier starts
- **THEN** its pi configuration gives the model a context window of 60000 tokens, a compaction reserve of 15000 and a kept recent tail setting of 8192

#### Scenario: Smallest allowed max_context compacts
- **GIVEN** `[applier] max_context = 32768`
- **WHEN** a pi applier's conversation grows past 24576 tokens
- **THEN** pi starts a compaction that has older messages to summarize and keeps a recent tail of about 8192 tokens

#### Scenario: Large max_context keeps the tail at 8192
- **GIVEN** `[applier] max_context = 75000`
- **WHEN** the applier starts
- **THEN** its pi configuration sets a compaction reserve of 18750 and a kept recent tail setting of 8192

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

### Requirement: pi applier reports its compactions
agk's pi extension SHALL, after every compaction pi completes, run `agk apply hook compaction <run> <turns> <summary-chars> <kickoff>` and wait for it, where `<turns>` is the number of turns pi ended since the previous compaction (since pi started, for the first), `<summary-chars>` the length of the new summary in characters and `<kickoff>` the last input pi received that names a round prompt. The hook SHALL append the record to `rounds/<k>/compactions.jsonl` of the round k whose kickoff line that is, never of the round in `<run>/round`; input that is not a kickoff line of the run SHALL make it record nothing. It SHALL always exit 0 and SHALL NOT fail pi: a run directory it cannot read or write makes it print nothing. The extension SHALL report compactions inside and outside agterm, and a failed hook SHALL never stop pi's work.

#### Scenario: Compaction recorded
- **GIVEN** a pi applier in round 2 that ended 5 turns since its last compaction
- **WHEN** pi completes a compaction whose summary has 12000 characters
- **THEN** `rounds/2/compactions.jsonl` of the run gains the record `{"turns":5,"summary_chars":12000,"tree":"<fingerprint>"}`

#### Scenario: Compaction while a send waits
- **GIVEN** a pi applier still working on round 1 and `agk apply send D note.md` waiting for that turn to end (the run's `round` file already says 2)
- **WHEN** pi completes a compaction before the turn ends
- **THEN** the record and any marker go to `rounds/1/`, and `rounds/2/` holds none

#### Scenario: Hook fails
- **GIVEN** the agk executable the extension names no longer exists
- **WHEN** pi completes a compaction
- **THEN** pi goes on working as without the extension

### Requirement: Compaction loop ends the round
The hook SHALL decide that pi is in a compaction loop when the last 3 records of the round each have `turns` at most 3 and their `summary_chars` do not decrease (each at least the one before it), or when the newest record's `summary_chars` is at least the run's `max_context` (a summary of about N/4 tokens), or by the no-progress rule. Without `max_context` the `max_context` rule SHALL NOT apply. On a loop the hook SHALL write the marker `rounds/<k>/compaction-loop`, naming the rule that fired, and print `stop`; otherwise it SHALL print nothing. When the hook prints `stop`, the extension SHALL abort pi's current operation, so the turn ends. For a round with a `compaction-loop` marker and no report, the applier's outcome (`agk apply wait`, and an inline round's outcome) SHALL be `needs-human` with `reason` `compaction-loop`; a valid report of the round still decides first. The companion SHALL stay open. An inline pi round (outside agterm) that ended because of that abort SHALL NOT be an agk error: `agk apply start` or `agk apply send` SHALL end as after any finished round, and the round's outcome SHALL be `needs-human` / `compaction-loop`; a failed or aborted pi round without the marker SHALL stay an error as before.

#### Scenario: Compactions every turn
- **GIVEN** round 1 of a pi applier with `max_context` 75000 whose records are `{"turns":9,"summary_chars":30000}`, `{"turns":2,"summary_chars":41000}` and `{"turns":1,"summary_chars":45000}`
- **WHEN** pi completes another compaction 1 turn after the last, with a summary of 47000 characters
- **THEN** the hook writes `rounds/1/compaction-loop` and prints `stop`, pi stops, and `agk apply wait` prints `status` `needs-human`, `round` 1 and `reason` `compaction-loop`

#### Scenario: Inline round stopped by the loop
- **GIVEN** `AGTERM_ENABLED` is unset and a pi applier round 1 whose hook wrote `rounds/1/compaction-loop`
- **WHEN** the extension aborts pi and pi's last reply ends with `stopReason` `aborted`
- **THEN** `agk apply start` exits 0 as after any round, and `agk apply wait D` prints `status` `needs-human` and `reason` `compaction-loop`

#### Scenario: Inline abort without the marker
- **GIVEN** `AGTERM_ENABLED` is unset and a pi applier round whose last reply ends with `stopReason` `aborted` and no `compaction-loop` marker
- **WHEN** the round ends
- **THEN** `agk apply start` fails with the pi error, as before this change

#### Scenario: Three turns apart is a loop
- **GIVEN** round 1 of a pi applier whose records are `{"turns":3,"summary_chars":42361}` and `{"turns":3,"summary_chars":44493}`
- **WHEN** pi completes another compaction 3 turns after the last, with a summary of 45948 characters
- **THEN** the hook writes the marker and prints `stop`

#### Scenario: Shrinking summary is not a loop
- **GIVEN** a pi applier with `max_context` 75000 whose round records are `{"turns":3,"summary_chars":52155}` and `{"turns":3,"summary_chars":55304}`
- **WHEN** pi completes a compaction 2 turns after the last, with a summary of 25336 characters
- **THEN** the hook writes no marker and prints nothing, and pi goes on

#### Scenario: Summary fills the window
- **GIVEN** a pi applier with `max_context` 75000
- **WHEN** pi completes a compaction whose summary has 80000 characters, 6 turns after the previous one
- **THEN** the hook writes the marker and prints `stop`

#### Scenario: Healthy compactions
- **GIVEN** a pi applier with `max_context` 60000 whose round records are `{"turns":7,...}` and `{"turns":4,...}` with different `tree` values
- **WHEN** pi completes a compaction 3 turns after the last, with a summary of 15000 characters
- **THEN** the hook writes no marker and prints nothing, and pi goes on

#### Scenario: Report written before the loop was seen
- **GIVEN** round 1 holds both a valid `done` report and a `compaction-loop` marker
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `done` from the report

#### Scenario: Next round starts clean
- **GIVEN** round 1 ended with `reason` `compaction-loop` and the agent runs `agk apply send D note.md`
- **WHEN** pi completes its first compaction in round 2, 1 turn after the last compaction of round 1, with a summary shorter than `max_context` characters
- **THEN** the hook decides only from round 2's records and writes no marker

#### Scenario: Large summary carried into the next round
- **GIVEN** a pi applier with `max_context` 75000 in round 2, with no compaction recorded in round 2 yet
- **WHEN** pi completes a compaction whose summary has 80000 characters
- **THEN** the hook writes `rounds/2/compaction-loop` and prints `stop` at once

### Requirement: pi applier keeps working notes
The rules of a pi applier run SHALL name the notes file `<run>/notes.md` by its absolute path. They SHALL tell pi to record there what it needs to keep across compactions: decisions taken, signatures and locations it relies on, and the task it is on. After a compaction pi SHALL be told to read the notes and find the open tasks with a search of the tasks file, not to read the plan again. agk SHALL neither create the file nor read it.

#### Scenario: Notes path in the rules
- **GIVEN** a pi applier run in directory D
- **WHEN** `agk apply start` writes the run's rules
- **THEN** the rules name `D/notes.md` as the notes file and tell pi to read it after a compaction instead of the plan

#### Scenario: Other harnesses keep their rules
- **GIVEN** a claude or codex applier run
- **WHEN** its rules are written or put into its prompt
- **THEN** they are the applier rules as before this change and name no notes file

### Requirement: pi applier reads per task
The first round prompt of a pi applier SHALL NOT ask it to read every context file before writing code. It SHALL tell pi to read the proposal and design once, then per task only that task's entry in the tasks file, the spec scenarios the task names and the code it touches, and to keep the notes file. Other harnesses' prompts SHALL stay as they are.

#### Scenario: First round of a pi applier
- **GIVEN** a pi applier for change C
- **WHEN** agk writes round 1's prompt
- **THEN** the prompt tells pi to read the proposal and design once and each task's own files, names the notes file, and does not ask it to read every file under `contextFiles` first

#### Scenario: First round of a claude applier
- **GIVEN** a claude applier for change C
- **WHEN** agk writes round 1's prompt
- **THEN** the prompt still asks it to read every file under `contextFiles` before writing code

### Requirement: Notes mode pinned to the run
`agk apply start` of a pi applier SHALL record the notes path in the run's `worker.json` as `notes`. A fix round prompt SHALL tell the applier to read the notes first only when its run records `notes`; every other run, a pi run started by an older agk included, SHALL get the fix prompt as before.

#### Scenario: Fix round of a pi applier
- **GIVEN** a pi applier run D in round 1, started with `worker.json` recording `notes` `D/notes.md`
- **WHEN** `agk apply send D note.md` writes round 2's prompt
- **THEN** the prompt tells pi to read `D/notes.md` before working on the items

#### Scenario: Fix round of a pi run started before notes
- **GIVEN** a pi applier run D whose `worker.json` records no `notes` (started by an older agk), with no `D/notes.md`
- **WHEN** `agk apply send D note.md` writes round 2's prompt
- **THEN** the prompt is the fix prompt as before this change and names no notes file

### Requirement: Compaction records carry a working-tree fingerprint
Each compaction record SHALL carry `tree`, a fingerprint of the working tree of the repository that holds the run: its `HEAD` commit and the content, kind and executable bit of every tracked or untracked, not ignored, path that differs from `HEAD`, with `.agk/` excluded. When the hook cannot compute it, the record SHALL have no `tree` field and the hook SHALL still exit 0.

#### Scenario: Fingerprint follows the working tree
- **GIVEN** a pi applier whose last record has `tree` F
- **WHEN** pi edits a tracked file, creates an untracked file outside `.agk/`, or a commit moves `HEAD`, and then completes a compaction
- **THEN** the new record's `tree` differs from F

#### Scenario: Notes do not change the fingerprint
- **GIVEN** a pi applier whose last record has `tree` F
- **WHEN** pi writes only `<run>/notes.md` under `.agk/` and completes a compaction
- **THEN** the new record's `tree` is F

#### Scenario: Fingerprint unavailable
- **GIVEN** a pi applier whose repository has no commit yet, so `HEAD` names no commit
- **WHEN** pi completes a compaction
- **THEN** the hook appends a record without `tree` and exits 0

### Requirement: No-progress compaction loop
The hook SHALL decide that pi is in a compaction loop, rule `no-progress`, when the last 3 records of the round all carry a `tree` and it is the same in all three, whatever their `turns` and `summary_chars` and with or without `max_context`. It SHALL then end the round as for any compaction loop: marker naming `no-progress`, `stop`, outcome `needs-human` / `compaction-loop`.

#### Scenario: Reading without progress
- **GIVEN** round 1 of a pi applier with `max_context` 80000 whose records are `{"turns":10,"summary_chars":11215,"tree":"F"}` and `{"turns":8,"summary_chars":13810,"tree":"F"}`
- **WHEN** pi completes a compaction 11 turns after the last, with a summary of 21701 characters, and the working tree still has fingerprint F
- **THEN** the hook writes `rounds/1/compaction-loop` naming the rule `no-progress` and prints `stop`, and `agk apply wait` prints `status` `needs-human` and `reason` `compaction-loop`

#### Scenario: Progress between compactions
- **GIVEN** round 1 of a pi applier whose records carry `tree` F, F
- **WHEN** pi completes a compaction 9 turns after the last and the working tree now has fingerprint G
- **THEN** the hook writes no marker and prints nothing

#### Scenario: Record without fingerprint breaks the run
- **GIVEN** round 1 of a pi applier whose records are `{"turns":9,...,"tree":"F"}` and `{"turns":8,...}` without `tree`
- **WHEN** pi completes a compaction 7 turns after the last with fingerprint F
- **THEN** the no-progress rule does not fire

### Requirement: pi output cap per response
The run's pi configuration SHALL give the model an output cap as its `maxTokens`, N/4 tokens with `max_context` N (pi's compaction reserve, rounded down) or 32768 without, and SHALL make pi send it in the `max_tokens` field, the one Ollama honours, on every model request, compaction included. A request pi sends with a smaller limit SHALL keep it.

#### Scenario: Cap from max_context
- **GIVEN** `[applier] max_context = 128000` and a pi applier on Ollama
- **WHEN** pi sends a model request
- **THEN** the run's `models.json` gives the model `maxTokens` 32000 and `compat.maxTokensField` `max_tokens`, and the request carries `max_tokens` 32000 and no `max_completion_tokens`

#### Scenario: Cap without max_context
- **GIVEN** no `max_context` is configured
- **WHEN** pi sends a model request
- **THEN** the request carries `max_tokens` 32768

#### Scenario: Smaller cap kept
- **GIVEN** a run whose cap is 32000
- **WHEN** pi sends a compaction request with a limit of 12800 tokens
- **THEN** the request carries `max_tokens` 12800

### Requirement: Generation watchdog
agk's pi extension SHALL treat an assistant response pi is streaming as a generation loop, rule `timeout`, when it has streamed for longer than the run's `generation_timeout`, counted from its first streamed update, without starting a tool call. It SHALL then run the generation hook once for that response.

#### Scenario: Long response without a tool call
- **GIVEN** a pi applier run with `generation_timeout` 900
- **WHEN** one response has streamed thinking for 901 seconds and no tool call has started in it
- **THEN** the extension runs the generation hook with rule `timeout`

#### Scenario: Tool call stops the clock
- **GIVEN** a run with `generation_timeout` 900
- **WHEN** a response starts streaming a tool call after 300 seconds and its arguments stream until second 1000
- **THEN** the extension runs no generation hook for that response

### Requirement: Repeated paragraph is a generation loop
The extension SHALL treat a response as a generation loop, rule `repeat`, when a paragraph of at least 80 characters (text between blank lines, whitespace collapsed) has appeared in its thinking or text for the third time, and run the generation hook once for it.

#### Scenario: Paragraph repeated three times
- **GIVEN** a response whose thinking holds the paragraph "Actually, let me just update the test so it matches the design and move on with the next task." (94 characters) twice, each followed by a blank line
- **WHEN** the same paragraph streams a third time and a blank line ends it
- **THEN** the extension runs the generation hook with rule `repeat`

#### Scenario: Short repeated lines
- **GIVEN** a response whose thinking repeats "Let me check." five times
- **WHEN** the response goes on streaming
- **THEN** the extension runs no generation hook for it

#### Scenario: Paragraph below the threshold
- **GIVEN** a paragraph of 79 characters after whitespace is collapsed
- **WHEN** it streams a third time, ended by a blank line
- **THEN** the extension runs no generation hook for it

### Requirement: Response cut at the cap is a generation loop
The extension SHALL treat a response that ended at the output cap (`stopReason` `length`) as a generation loop, rule `length`, and run the generation hook for it.

#### Scenario: Response cut at the cap
- **WHEN** a pi response ends with `stopReason` `length`
- **THEN** the extension runs the generation hook with rule `length`

### Requirement: Generation hook stops the round
The extension SHALL run `agk apply hook generation <run> <rule> <kickoff> <tail>`, where `<kickoff>` is the last kickoff line pi received and `<tail>` the last 2000 characters of the response's thinking and text. For the round k that kickoff line names, the hook SHALL write the marker `rounds/<k>/generation-loop` with the rule and the tail and print `stop`; the extension SHALL then abort pi's current operation. A hook that fails or prints nothing SHALL NOT stop pi; it SHALL always exit 0.

#### Scenario: Loop stopped
- **GIVEN** a pi applier in round 2 whose current response has repeated a paragraph three times
- **WHEN** the extension runs the generation hook
- **THEN** `rounds/2/generation-loop` holds rule `repeat` and the end of the response, the hook prints `stop` and pi's turn ends

#### Scenario: Not a kickoff line
- **GIVEN** pi received no kickoff line of the run
- **WHEN** the extension runs the generation hook
- **THEN** the hook writes no marker and prints nothing, and pi goes on

#### Scenario: Hook missing
- **GIVEN** the agk executable the extension names no longer exists
- **WHEN** a response streams past `generation_timeout`
- **THEN** pi goes on working as without the extension

### Requirement: Generation loop outcome
For a round with a `generation-loop` marker and no report, the outcome (`agk apply wait`, and an inline round's) SHALL be `blocked` with `reason` `generation-loop`, no `artifact`, and a `problem` naming the rule and quoting the marker's tail. A valid report of the round SHALL decide first, a `compaction-loop` marker second. The companion SHALL stay open.

#### Scenario: First generation loop
- **GIVEN** round 2 of a pi applier holds `generation-loop` with rule `timeout` and no report, and round 1 ended with a `done` report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `blocked`, `round` 2, `reason` `generation-loop` and a `problem` that names `timeout` and quotes the tail

#### Scenario: Report wins
- **GIVEN** round 1 holds a valid `done` report and a `generation-loop` marker
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `done` from the report

#### Scenario: Compaction loop wins
- **GIVEN** round 1 holds a `compaction-loop` marker, a `generation-loop` marker and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `needs-human` and `reason` `compaction-loop`

### Requirement: Repeated generation loop needs a human
When round k ends on a generation loop (marker, no report) and round k-1 also holds a `generation-loop` marker and no valid report, the outcome of round k SHALL be `needs-human` with `reason` `generation-loop`.

#### Scenario: Two rounds in a row
- **GIVEN** round 2 holds `generation-loop` and no report, and round 3, sent after it, now holds `generation-loop` and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `needs-human`, `round` 3 and `reason` `generation-loop`

### Requirement: Inline round stopped by the watchdog
An inline pi round (outside agterm) that ended because the extension aborted it after the generation hook SHALL NOT be an agk error: `agk apply start` or `agk apply send` SHALL end as after any finished round, with the generation loop outcome.

#### Scenario: Inline round stopped by the watchdog
- **GIVEN** `AGTERM_ENABLED` is unset and a pi applier round 1 whose hook wrote `rounds/1/generation-loop`
- **WHEN** the extension aborts pi and pi's last reply ends with `stopReason` `aborted`
- **THEN** `agk apply start` exits 0 as after any round, and `agk apply wait D` prints `status` `blocked` and `reason` `generation-loop`
