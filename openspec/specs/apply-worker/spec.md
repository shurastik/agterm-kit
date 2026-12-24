# apply-worker Specification

## Purpose
Runs the applier, the worker that implements an OpenSpec change and later fixes review findings or user notes,
as an autonomous agent session in a visible agterm companion (or inline outside agterm) that the main session
can start, wait for, send follow-up rounds to and close.

## Requirements

### Requirement: Apply run directory
Each `agk apply start` SHALL create a new run directory `.agk/applies/<timestamp>/` under the root the applier works in. That root SHALL be the change's worktree in worktree mode or when started inside a linked worktree, and the repository root otherwise. The run directory SHALL hold the resolved worker configuration, the change name, the current round number, the companion id when one exists, and for every round k a `rounds/<k>/` directory with that round's `prompt.md` and, once the applier reports, `report.json`.

#### Scenario: Directory after start
- **GIVEN** a repository with two earlier apply runs
- **WHEN** the agent runs `agk apply start add-auth` inside agterm
- **THEN** a new, third run directory exists with the change name, round `1`, the companion id and `rounds/1/prompt.md`

#### Scenario: Directory in worktree mode
- **GIVEN** worktree mode and a new worktree `.worktrees/add-auth`
- **WHEN** the agent runs `agk apply start add-auth` from the main checkout
- **THEN** the run directory is created under `.worktrees/add-auth/.agk/applies/` and none under the main checkout's `.agk/applies/`

### Requirement: Change must be ready to apply
`agk apply start <change>` SHALL refuse a change name that is not kebab-case, and SHALL ask `openspec instructions apply --change <change> --json` for the change's state, refusing with the CLI's message when the change is missing or blocked and with `nothing to apply` when all tasks are done. A refusal SHALL exit 1 without creating a run directory or companion.

#### Scenario: All tasks done
- **GIVEN** change `add-auth` whose tasks are all checked
- **WHEN** the agent runs `agk apply start add-auth`
- **THEN** stderr says `nothing to apply`, the exit code is 1 and no run directory exists

#### Scenario: Unknown change
- **WHEN** the agent runs `agk apply start no-such-change`
- **THEN** the command exits 1 with openspec's error on stderr

### Requirement: Applier companion inside agterm
Inside agterm, `agk apply start` SHALL create a background companion of the current session named `<change> · <harness>-apply r1`, prefixed with `🤖 ` for a run started with `--autopilot` (see the `autopilot-marker` capability), running the configured harness interactively in the root the applier works in, with the first round started by a single-line instruction to read `rounds/1/prompt.md`. It SHALL print `{"companion": "<id>", "dir": "<run dir>", "started": <bool>, "worktree": <path or null>, "pulled": <bool>}` and exit 0.

#### Scenario: Claude applier starts
- **GIVEN** the applier resolves to `claude` and worktree mode is off
- **WHEN** the agent in session S runs `agk apply start add-auth`
- **THEN** a companion `add-auth · claude-apply r1` appears under S, S stays selected, the companion runs an interactive claude session in the repository root whose first prompt points at `rounds/1/prompt.md`, and stdout carries the companion id, the run dir, `"started": true`, `"worktree": null` and `"pulled": false`

#### Scenario: Applier in the change worktree
- **GIVEN** worktree mode and the applier resolving to `claude`
- **WHEN** the agent in session S runs `agk apply start add-auth` from the main checkout
- **THEN** the companion is named `add-auth · claude-apply r1`, its working directory is `.worktrees/add-auth`, and stdout carries `"worktree"` with the absolute path of `.worktrees/add-auth`

#### Scenario: Autopilot applier starts
- **GIVEN** the applier resolves to `claude`
- **WHEN** the agent in session S runs `agk apply start add-auth --autopilot`
- **THEN** the companion under S is named `🤖 add-auth · claude-apply r1` and stdout has the same fields as without the flag

#### Scenario: Agent session keeps its name
- **GIVEN** the agent runs in agterm session S
- **WHEN** it runs `agk apply start add-auth`
- **THEN** agk renames no session: S keeps its name, and only the new companion carries the change name

### Requirement: Start handshake
After creating the companion, `agk apply start` SHALL wait up to 60 seconds for the companion's agent status to become `active`, `completed` or `blocked`. If none arrives, it SHALL report `"started": false`, print to stderr a warning with the last lines of the companion's screen, and leave the companion open for the user.

#### Scenario: Folder trust prompt
- **GIVEN** claude shows its workspace-trust prompt in the companion and sets no status
- **WHEN** 60 seconds pass after the companion was created
- **THEN** stdout carries `"started": false`, stderr carries the warning with the screen lines showing the trust prompt, the exit code is 0 and the companion stays open

### Requirement: Applier instructions
The applier's prompts SHALL come from templates built into agk. The first round SHALL tell it to implement the pending tasks of the named change with `openspec instructions apply`, test first, run the project's gates as `AGENTS.md` describes, check off each finished task, never ask the user, and stop with a `blocked` report instead of guessing.

#### Scenario: First-round prompt content
- **WHEN** `agk apply start add-auth` writes `rounds/1/prompt.md`
- **THEN** it names change `add-auth`, the `openspec instructions apply --change add-auth --json` command, and the absolute path of `rounds/1/report.json` the applier must write

### Requirement: Applier guardrails
The applier SHALL be denied committing, pushing, tagging and rewriting git history: a claude applier through deny rules for those git commands added to its settings and its configured permission mode, a codex applier through a `workspace-write` sandbox with approvals set to `never`. The prompt SHALL also forbid commits, pushes, deploys and archiving.

#### Scenario: Claude applier tries to commit
- **GIVEN** a claude applier
- **WHEN** it attempts `git commit`
- **THEN** the command is denied by its settings and nothing is committed

#### Scenario: Codex applier flags
- **GIVEN** the applier resolves to `codex` with model `gpt-5.5`
- **WHEN** the companion is started
- **THEN** codex runs interactively with `--sandbox workspace-write`, `--ask-for-approval never`, model `gpt-5.5` and the repository root as working directory

### Requirement: Round report
At the end of every round the applier SHALL be instructed to write `rounds/<k>/report.json`: a JSON object with `status` `done` or `blocked` and `summary`; a blocked report SHALL also carry `problem` and `artifact` (`proposal`, `specs`, `design`, `tasks` or `finding`). agk SHALL treat any other content as an invalid report. The applier's standing rules, which every harness keeps for the whole session (through compactions too), SHALL state where the report goes without the round prompt: the file `report.json` in the directory of the round prompt that the latest kickoff line named (`<run>/rounds/<k>/prompt.md` gives `<run>/rounds/<k>/report.json`), never another file name, extension or round number.

#### Scenario: Blocked on an ambiguous task
- **GIVEN** the applier stops because task 3.2 has two readings
- **WHEN** it ends the round
- **THEN** `rounds/1/report.json` has `status` `blocked`, `artifact` `tasks` and a `problem` naming both readings

#### Scenario: Report path in the rules
- **GIVEN** an applier run of any harness
- **WHEN** `agk apply start` writes the run's rules, or puts them into the prompt of a harness without a system-prompt flag
- **THEN** the rules say that the report is `report.json` in the directory of the round prompt the latest kickoff line named, and that no other name, extension or round number counts

### Requirement: Claude applier turn state
A claude applier SHALL have hooks in its settings that record its turn state in the run's `turn.json` with the round the turn belongs to: on a turn start, `running` with round k when the prompt is round k's kickoff line, else with the round already recorded (none: nothing); on a turn end, `stopped` with that round and the number of background tasks in flight and of scheduled wakeups; on a turn that ended on an API error (Claude Code's `StopFailure` hook), `stopped` with that round, nothing in flight, and the time of the failure, which tells one failure from the next. When that API error is a usage limit, the turn state SHALL also record that it is one and the reset time when the message carries one (see the `usage-limit` capability), never the message itself. The hooks SHALL NOT set the agent status, print anything or fail the turn.

#### Scenario: Turn ends with a background shell in flight
- **GIVEN** a claude applier in round 1 runs a test suite as a background shell and ends its turn
- **WHEN** its `Stop` hook runs
- **THEN** `turn.json` records round 1, `stopped`, 1 background task and 0 wakeups

#### Scenario: Applier resumes by itself
- **GIVEN** `turn.json` records round 1, `stopped`, 1 background task
- **WHEN** the background shell finishes and claude starts a new turn with its task notification
- **THEN** `turn.json` records round 1, `running`

#### Scenario: Turn ends with nothing in flight
- **WHEN** the applier ends a turn of round k with no background task and no scheduled wakeup
- **THEN** `turn.json` records round k, `stopped`, 0 background tasks and 0 wakeups

#### Scenario: Turn of the previous round ends after the next round was published
- **GIVEN** the applier's round-1 turn is still running, `turn.json` records round 1, `running`, and `agk apply send` has already made round 2 the run's current round
- **WHEN** that turn's `Stop` hook runs
- **THEN** `turn.json` records round 1, `stopped`, and nothing is recorded for round 2

#### Scenario: Round 1 resumes while round 2 is being sent
- **GIVEN** `turn.json` records round 1, `stopped` with 1 background task, and the applier starts a turn with its task notification
- **WHEN** `agk apply send` makes round 2 the run's current round before that turn's start hook runs, the send then gives up because the turn is busy and puts the current round back to 1, and the turn ends with another background task in flight
- **THEN** `turn.json` records round 1 at every step, and `agk apply wait D` for round 1 keeps treating the applier as paused

#### Scenario: Round's kickoff line starts the turn
- **GIVEN** `turn.json` records round 1, `stopped` with nothing in flight
- **WHEN** the applier starts a turn whose prompt is the line `Read <run dir>/rounds/2/prompt.md and follow it.`
- **THEN** `turn.json` records round 2, `running`

#### Scenario: Line the user typed into the applier
- **GIVEN** `turn.json` records round 2, `stopped` with nothing in flight
- **WHEN** the user types a question into the companion and a turn starts
- **THEN** `turn.json` records round 2, `running`

#### Scenario: Turn ends on an API error
- **GIVEN** `turn.json` records round 3, `running`
- **WHEN** the model endpoint fails and the turn ends through the `StopFailure` hook
- **THEN** `turn.json` records round 3, `stopped`, 0 background tasks, 0 wakeups, and the failure's time

#### Scenario: Turn ends on a usage limit
- **GIVEN** `turn.json` records round 3, `running`
- **WHEN** the turn ends through the `StopFailure` hook with the message `You've hit your 5-hour limit · resets 8:40pm (Europe/Riga)`
- **THEN** `turn.json` records round 3, `stopped`, the failure's time, that it is a usage limit and the reset time, and no message text

#### Scenario: Second failure has its own time
- **GIVEN** `turn.json` records round 3, `stopped`, failed at T1
- **WHEN** a turn of round 3 starts and fails again
- **THEN** `turn.json` records round 3, `stopped`, failed at a time T2 different from T1

#### Scenario: Next turn clears the failure
- **GIVEN** `turn.json` records round 3, `stopped` and failed
- **WHEN** a turn of round 3 starts
- **THEN** `turn.json` records round 3, `running`, not failed

#### Scenario: Turn end without a recorded start
- **GIVEN** the run has no `turn.json`
- **WHEN** a `Stop` hook runs
- **THEN** it records nothing

#### Scenario: Hook cannot record
- **GIVEN** the run directory is gone, or the input of a turn-start or `Stop` hook is not valid JSON
- **WHEN** the turn-state hook runs
- **THEN** it writes nothing, prints nothing and exits 0, and the applier's turn goes on

#### Scenario: Failure input cannot be read
- **GIVEN** `turn.json` records round 3, `running`, and the input of the `StopFailure` hook is not valid JSON
- **WHEN** the hook runs
- **THEN** `turn.json` records round 3, `stopped`, the failure's time and no usage limit

#### Scenario: Codex applier
- **GIVEN** the applier resolves to `codex`
- **WHEN** `agk apply start` starts it
- **THEN** no turn-state hooks are installed and no turn state is recorded

#### Scenario: Run directory path that cannot go into a hook command
- **GIVEN** the applier resolves to `claude` and the run directory path contains a backslash or a line break
- **WHEN** `agk apply start` prepares the run
- **THEN** it exits 1 with an error naming the path and starts no companion

### Requirement: Wait for the applier
`agk apply wait <run-dir> [--timeout SECONDS]` (default 3600) SHALL print one JSON object with `status` and `round` and exit 0. The status SHALL be `done` or `blocked` from a valid report of the current round (with the report's fields), `needs-human` when the turn ended without a valid report or the agent asks for permission, `cancelled` when the companion is gone, or `running` on timeout. It SHALL NOT close the companion.

For a run whose applier records its turn state, only a turn state of the current round counts; one of an earlier round counts as missing. A recorded turn state of the current round SHALL count as the round having started. A turn that ended with background tasks in flight or a scheduled wakeup SHALL count as a pause, not as the end of the round: `agk apply wait` SHALL keep waiting until the report appears, the applier resumes and ends a turn, a permission prompt opens, the companion is gone or the timeout passes. A timeout during a pause SHALL print `running` with `reason` `background` and `background` set to the number of tasks and wakeups in flight. While the recorded turn state is `running`, a `completed` or `idle` status SHALL NOT end the wait. A turn state that is still missing after the round started and the status shows the turn over SHALL be waited for up to 30 seconds and then treated as a turn that ended with nothing in flight. Before printing `no-report`, the wait SHALL check the companion once more: gone gives `cancelled`, a permission prompt gives `permission`. Runs without recorded turn state SHALL keep deciding from the agent status alone, except that a codex applier's `idle` counts as the end of its turn only once its screen confirms it (see Codex applier idle confirmed by its screen). A turn of the current round recorded as failed SHALL NOT print `no-report`: the wait SHALL retry it (see Retry of a turn that ended on an API error), or, when it was stopped by a usage limit, wait for the reset (see the `usage-limit` capability). A turn that a usage limit stopped SHALL NOT print `no-report`.

#### Scenario: Round finished
- **GIVEN** the applier of run dir D wrote a valid `done` report for round 1
- **WHEN** the agent runs `agk apply wait D`
- **THEN** stdout is a JSON object with `status` `done`, `round` 1 and the report's `summary`, and the companion stays open

#### Scenario: Permission prompt
- **GIVEN** the applier's agent status becomes `blocked` before it wrote a report
- **WHEN** `agk apply wait D` is waiting
- **THEN** it prints `status` `needs-human` with `reason` `permission`

#### Scenario: Turn ended with a question
- **GIVEN** the applier's turn ends (status `completed` or `idle`), the current round has no report and its turn state records `stopped` with nothing in flight
- **WHEN** `agk apply wait D` sees it
- **THEN** it prints `status` `needs-human` with `reason` `no-report`

#### Scenario: Paused on a background task, then done
- **GIVEN** the applier's status is `completed`, round 1 has no report and its turn state records `stopped` with 1 background task
- **WHEN** `agk apply wait D` runs and the applier later resumes and writes a valid `done` report
- **THEN** the wait does not return before the report exists, and then prints `status` `done`

#### Scenario: Paused past the timeout
- **GIVEN** round 1 has no report and its turn state records `stopped` with 2 background tasks and 0 wakeups
- **WHEN** `agk apply wait D --timeout 60` runs and nothing changes for 60 seconds
- **THEN** it prints `{"status":"running","round":1,"reason":"background","background":2}`

#### Scenario: Resumed turn ends with a question
- **GIVEN** the applier was paused on a background task in round 1
- **WHEN** it resumes, ends that turn with nothing in flight and writes no report
- **THEN** `agk apply wait D` prints `status` `needs-human` with `reason` `no-report`

#### Scenario: Status shows the turn over before the hook ran
- **GIVEN** the applier's status turns `completed` while its turn state still records `running`
- **WHEN** the `Stop` hook then records `stopped` with nothing in flight and there is no report
- **THEN** `agk apply wait D` prints `needs-human` with `reason` `no-report` only after the turn state records `stopped`

#### Scenario: Turn state never recorded
- **GIVEN** a claude run with turn-state hooks whose round 2 has been seen active, has no report and no turn state of round 2
- **WHEN** the status shows the turn over and no turn state of round 2 appears within 30 seconds
- **THEN** `agk apply wait D` prints `needs-human` with `reason` `no-report`

#### Scenario: Previous round's turn state is not the current round's
- **GIVEN** the run is in round 2, `turn.json` records round 1, `stopped` with nothing in flight, and the status still shows round 1's turn over
- **WHEN** `agk apply wait D` runs
- **THEN** it does not print `no-report` on that turn state, and keeps waiting for round 2 to start

#### Scenario: Round started unseen, applier paused
- **GIVEN** `agk apply send` returned `"started": false` for round 2, the applier ran a short turn that was never seen `active`, and `turn.json` records round 2, `stopped` with 1 background task
- **WHEN** `agk apply wait D --timeout 60` runs and nothing changes
- **THEN** it prints `{"status":"running","round":2,"reason":"background","background":1}`

#### Scenario: Round started unseen, turn ended with a question
- **GIVEN** `agk apply send` returned `"started": false` for round 2, and `turn.json` records round 2, `stopped` with nothing in flight and no report exists
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `needs-human` with `reason` `no-report` without waiting for the timeout

#### Scenario: Companion closed after a turn ended without a report
- **GIVEN** `turn.json` records the current round, `stopped` with nothing in flight, there is no report, and the user closed the companion
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `cancelled`

#### Scenario: Run without turn-state hooks
- **GIVEN** a claude run started by an agk without turn-state hooks, whose status shows its turn over (`completed` or `idle`), or a codex applier whose status is `completed`
- **WHEN** its turn ended without a report
- **THEN** `agk apply wait D` prints `needs-human` with `reason` `no-report` at once

#### Scenario: Turn failed on an API error
- **GIVEN** round 2 has no report and `turn.json` records round 2, `stopped` and failed
- **WHEN** `agk apply wait D` sees it
- **THEN** it does not print `no-report`, and retries the turn

#### Scenario: Garbage report
- **GIVEN** `rounds/1/report.json` is not a JSON object with a valid `status`
- **WHEN** `agk apply wait D` reads it
- **THEN** it prints `status` `needs-human` with `reason` `invalid-report`

#### Scenario: User closed the applier
- **GIVEN** the companion of D is closed before a report exists
- **WHEN** `agk apply wait D` is waiting
- **THEN** it prints `status` `cancelled`

### Requirement: Follow-up round
`agk apply send <run-dir> (<file> | --stdin) [--timeout SECONDS]` SHALL start round k+1 in the live applier session: wait (default 600 s) until its current turn is over, write `rounds/<k+1>/prompt.md` from the built-in fix template and the given message, record round k+1, type a single-line instruction to read that prompt into the session, and wait up to 30 seconds for the session to become `active`, warning on stderr when it does not. It SHALL print `{"round": k+1, "started": <bool>}`, where `started` tells whether the applier reported the round as started.

#### Scenario: Review findings sent to the applier
- **GIVEN** apply run D finished round 1 with `done`
- **WHEN** the agent runs `agk apply send D findings.md`
- **THEN** `rounds/2/prompt.md` contains the content of `findings.md` and the absolute path of `rounds/2/report.json`, the companion receives one line pointing at `rounds/2/prompt.md` followed by Enter, and stdout is `{"round":2,"started":true}`

#### Scenario: Round start not confirmed
- **GIVEN** apply run D finished round 1 and its applier does not report `active` after the line is typed, even after the Enter retry
- **WHEN** the agent runs `agk apply send D notes.md`
- **THEN** round 2 stays recorded, stderr carries a warning that the applier did not report round 2 as started and tells the user to look at the companion (press Enter if the line is still in its input box, answer a permission prompt deliberately), stdout is `{"round":2,"started":false}` and the exit code is 0, so `agk apply wait D` can still finish the round through its report file

#### Scenario: Applier still busy
- **GIVEN** the applier of D is mid-turn
- **WHEN** the agent runs `agk apply send D notes.md --timeout 30` and the turn does not end within 30 seconds
- **THEN** nothing is typed into the companion, no new round is recorded and the command exits 1 saying the applier is busy

#### Scenario: Applier waits for a permission answer
- **GIVEN** the applier of D shows a permission prompt (agent status `blocked`)
- **WHEN** the agent runs `agk apply send D notes.md`
- **THEN** nothing is typed into the companion, no round is recorded and the command exits 1 saying the applier waits for the user

#### Scenario: Applier gone
- **GIVEN** the companion of D was closed
- **WHEN** the agent runs `agk apply send D notes.md`
- **THEN** the command exits 1 saying the applier is gone and no round is recorded

#### Scenario: Follow-up round outside agterm
- **GIVEN** an apply run D with no companion
- **WHEN** the agent runs `agk apply send D notes.md`
- **THEN** round 2 runs headless in the foreground and stdout is `{"round":2}`, with no `started` field

### Requirement: Close the applier
`agk apply close <run-dir>` SHALL close the run's companion so it can be restored with agterm's undo, and SHALL exit 0 when the companion is already gone.

#### Scenario: Close after the loop
- **GIVEN** apply run D with an open companion
- **WHEN** the agent runs `agk apply close D`
- **THEN** the companion is closed with undo available and the exit code is 0

### Requirement: Inline applier outside agterm
When `AGTERM_ENABLED` is unset, `agk apply start` SHALL run the first round headless in the foreground in the root the applier works in (claude in print mode with a fixed session id, or `codex exec` in a `workspace-write` sandbox), streaming sanitised output to stderr, then print `{"companion": null, "dir": "<run dir>", "started": true, "worktree": <path or null>, "pulled": <bool>}`; `agk apply send` SHALL resume the same harness session headless for the next round; `agk apply wait` SHALL read the report without calling agterm.

#### Scenario: Apply outside agterm
- **GIVEN** `AGTERM_ENABLED` is unset
- **WHEN** the agent runs `agk apply start add-auth` and then `agk apply wait <dir>`
- **THEN** no agtermctl command is executed, round 1 runs to completion before `start` returns, and `wait` prints the round 1 report outcome

#### Scenario: Follow-up resumes the session
- **GIVEN** an inline claude apply run D after round 1
- **WHEN** the agent runs `agk apply send D notes.md`
- **THEN** claude is resumed with the session id recorded for D and round 2 runs in the foreground

#### Scenario: Inline run in the change worktree
- **GIVEN** `AGTERM_ENABLED` is unset and worktree mode is on
- **WHEN** the agent runs `agk apply start add-auth` from the main checkout
- **THEN** round 1 runs with `.worktrees/add-auth` as its working directory, and stdout carries `"companion": null` and that worktree's path as `"worktree"`

### Requirement: Codex applier submits typed lines
The interactive codex applier SHALL run with codex's paste-burst detection off (`-c tui.disable_paste_burst=true`), so that a line typed into it together with its Enter is submitted rather than kept as a multi-line draft. The flag SHALL come after the configured model, effort and `extra_args`.

#### Scenario: Codex applier argv
- **GIVEN** the agent runs inside agterm and the applier resolves to `codex` with `extra_args = ["-c", "tui.disable_paste_burst=false"]`
- **WHEN** the agent runs `agk apply start add-auth`
- **THEN** the companion's codex command line carries `-c tui.disable_paste_burst=true` after the user's `-c tui.disable_paste_burst=false`, so paste-burst detection is off

#### Scenario: Claude applier unchanged
- **GIVEN** the agent runs inside agterm and the applier resolves to `claude`
- **WHEN** the agent runs `agk apply start add-auth`
- **THEN** the claude command line carries no paste-burst setting

### Requirement: Typed applier line is submitted
After typing a round line into the applier, agk SHALL wait up to 10 seconds for `active`. If it does not come, the applier's status is still `completed` or `idle` and the typed line is visible on the companion's screen, agk SHALL type one Enter on its own and wait for `active` or `blocked` for the rest of the 30-second handshake. It SHALL type nothing more, and no Enter when the status is anything else or the line is not on screen.

#### Scenario: Enter lost, retry submits
- **GIVEN** apply run D finished round 1, and the applier keeps the typed line for round 2 in its input box with status `completed`
- **WHEN** the agent runs `agk apply send D notes.md`
- **THEN** after 10 seconds without `active` agk reads the companion's screen, finds the line, types one Enter alone, the applier reports `active`, and stdout is `{"round":2,"started":true}`

#### Scenario: No retry without the line on screen
- **GIVEN** the applier's status stays `completed` after the round line is typed, but the line is not on the last screen lines of the companion
- **WHEN** the first 10-second wait ends without `active`
- **THEN** agk types no Enter, after the 30-second handshake stdout carries `"started": false`, and the stderr warning tells the user to look at the companion, without advising to press Enter

### Requirement: Applier companion renamed for each round
Once `agk apply send` has typed round k+1 into the applier companion, it SHALL rename the companion to the name `agk apply start` gives it with `r<k+1>` in place of `r1`: `<change> · <harness>-apply r<k+1>`, prefixed with `🤖 ` for an autopilot run. A failed rename SHALL be a warning on stderr and SHALL NOT change the command's stdout or exit code. A round that was not typed (busy, permission prompt, gone) SHALL NOT rename it.

#### Scenario: Findings round renames the applier
- **GIVEN** apply run D of `add-auth` with companion `add-auth · claude-apply r1` that finished round 1 with `done`
- **WHEN** the agent runs `agk apply send D findings.md`
- **THEN** after the line for round 2 is typed, the companion is named `add-auth · claude-apply r2`

#### Scenario: Autopilot applier renamed
- **GIVEN** autopilot apply run D of `add-auth` with companion `🤖 add-auth · claude-apply r1` that finished round 1 with `done`
- **WHEN** the agent runs `agk apply send D findings.md`
- **THEN** after the line for round 2 is typed, the companion is named `🤖 add-auth · claude-apply r2`

#### Scenario: Unconfirmed round still renames
- **GIVEN** the applier of D does not report round 2 as started after the line is typed
- **WHEN** `agk apply send D notes.md` prints `{"round":2,"started":false}`
- **THEN** the companion is named after round 2, because round 2 stays recorded

#### Scenario: Rename fails
- **GIVEN** agterm refuses the rename of D's companion
- **WHEN** the agent runs `agk apply send D notes.md` and round 2 is typed and starts
- **THEN** stderr carries a warning naming the rename failure, stdout is `{"round":2,"started":true}` and the exit code is 0

#### Scenario: Applier busy keeps the name
- **GIVEN** the applier of D is mid-turn
- **WHEN** `agk apply send D notes.md --timeout 30` gives up after 30 seconds
- **THEN** no rename is attempted and the companion keeps its name

#### Scenario: Inline applier has nothing to rename
- **GIVEN** an apply run D with no companion
- **WHEN** the agent runs `agk apply send D notes.md`
- **THEN** agk calls no agterm rename

### Requirement: Codex applier runs without the shared daemon
The interactive codex applier SHALL run with `--no-daemon`, so its hooks run in its own process with its own `AGTERM_*` variables and not in a shared codex app-server started from another session. The flag SHALL come after the configured model, effort and `extra_args`, and SHALL appear once, even when `extra_args` already has it. It needs codex 0.156.0 or newer.

#### Scenario: Codex applier argv
- **GIVEN** the agent runs inside agterm and the applier resolves to `codex` with no `extra_args`
- **WHEN** the agent runs `agk apply start add-auth`
- **THEN** the companion's codex command line carries `--no-daemon` once, after the model and effort

#### Scenario: Flag already in extra_args
- **GIVEN** the applier resolves to `codex` with `extra_args = ["--no-daemon"]`
- **WHEN** the agent runs `agk apply start add-auth`
- **THEN** the companion's codex command line carries `--no-daemon` exactly once

#### Scenario: Claude applier unchanged
- **GIVEN** the agent runs inside agterm and the applier resolves to `claude`
- **WHEN** the agent runs `agk apply start add-auth`
- **THEN** the claude command line carries no `--no-daemon`

### Requirement: Codex applier turn end from a settled screen
Before typing a follow-up round into a codex applier whose status does not show the turn over (`completed`, `idle`) or a prompt (`blocked`), `agk apply send` SHALL treat the turn as over when the current round's report file is on disk, two reads of the companion's screen taken 5 s apart are identical, and the screen shows no codex dialog asking to confirm, submit an answer or allow a command. It SHALL then type the line and warn on stderr.

#### Scenario: Status stuck at active after round 1
- **GIVEN** apply run D with a codex applier whose round 1 has `report.json`, whose agent status stays `active`, and whose screen does not change
- **WHEN** the agent runs `agk apply send D findings.md`
- **THEN** the line for round 2 is typed into the companion within about two poll intervals, stderr carries a warning that the applier still reports `active` but its round is on disk and its screen has settled, stdout carries `"round":2`, and the exit code is 0

#### Scenario: No report yet
- **GIVEN** apply run D with a codex applier whose round 1 has no `report.json`, whose status stays `active`, and whose screen does not change
- **WHEN** the agent runs `agk apply send D notes.md --timeout 30`
- **THEN** nothing is typed into the companion, no new round is recorded and the command exits 1 saying the applier is busy

#### Scenario: Screen still changing
- **GIVEN** apply run D with a codex applier whose round 1 has `report.json`, whose status stays `active`, and whose screen changes between every two reads
- **WHEN** the agent runs `agk apply send D notes.md --timeout 30`
- **THEN** nothing is typed into the companion, no new round is recorded and the command exits 1 saying the applier is busy

#### Scenario: Claude applier keeps the status rule
- **GIVEN** apply run D with a claude applier whose round 1 has `report.json`, whose status stays `active`, and whose screen does not change
- **WHEN** the agent runs `agk apply send D notes.md --timeout 30`
- **THEN** nothing is typed, no new round is recorded and the command exits 1 saying the applier is busy

### Requirement: Retry of a turn that ended on an API error
When the current round k of a claude run with turn-state hooks has no report and its turn state records round k, `stopped`, failed, `agk apply wait` SHALL retry the turn: it SHALL wait a pause, then, once the applier's turn is over and no permission prompt is open, type round k's kickoff line (`Read <run dir>/rounds/<k>/prompt.md and follow it.`) into the companion followed by Enter, and keep waiting on round k. The pause SHALL be 1 minute before the first retry of the round and double before each next one, up to 30 minutes. Each pause SHALL be measured from the time of the failure it answers. A failure SHALL be retried at most once: a failed turn state of a failure already retried SHALL NOT be retried again, however late the wait that sees it starts. A round SHALL get at most 8 retries; the count and the failure last retried SHALL be kept in the round's directory, so a later `agk apply wait` continues the schedule instead of restarting it. A report of round k, or a turn state other than that failure, SHALL cancel a pending retry, after the pause and again right before the line is typed; the wait then decides as usual. When the start of a retry turn is not confirmed by the agent status, the files SHALL decide first: a report of round k gives its outcome, and a turn state other than the retried failure (running, stopped, or a new failure) proves the start and the wait goes on; only without such evidence, and with no permission prompt open and the companion present, SHALL the wait print `needs-human` with `reason` `api-error`. When the round's turn fails again after its last retry, the wait SHALL print `needs-human` with `reason` `api-error`. A timeout during a pause SHALL print `running` with `reason` `retry` and `retries` set to the retries done so far. A companion that is gone SHALL give `cancelled`; a permission prompt SHALL give `needs-human` with `reason` `permission`. Every retry SHALL be noted on stderr with its number and the pause, never with model text. A failure recorded as a usage limit SHALL NOT be retried on this schedule and SHALL NOT count as one of the 8 retries; the `usage-limit` capability decides it.

#### Scenario: Endpoint back after one retry
- **GIVEN** round 3 of run D has no report and `turn.json` records round 3, `stopped`, failed, and no retry was made in round 3
- **WHEN** `agk apply wait D` runs, the endpoint answers again, and the applier later writes a valid `done` report
- **THEN** about 1 minute after the failure the companion receives the line `Read D/rounds/3/prompt.md and follow it.` followed by Enter, stderr notes retry 1, and the wait prints `status` `done`

#### Scenario: Pauses double
- **GIVEN** round 3's turn fails again after each retry
- **WHEN** `agk apply wait D` keeps retrying
- **THEN** the pauses before retries 1 to 8 are 1, 2, 4, 8, 16, 30, 30 and 30 minutes

#### Scenario: Retries used up
- **GIVEN** round 3 had 8 retries and the turn after the 8th also ended failed
- **WHEN** `agk apply wait D` sees it
- **THEN** it prints `{"status":"needs-human","round":3,"reason":"api-error"}` and types nothing

#### Scenario: Timeout during a pause
- **GIVEN** round 3 had 2 retries and its turn failed again
- **WHEN** `agk apply wait D --timeout 60` runs
- **THEN** it prints `{"status":"running","round":3,"reason":"retry","retries":2}` and types nothing

#### Scenario: Next wait continues the schedule
- **GIVEN** a wait of round 3 timed out during the pause before retry 3
- **WHEN** `agk apply wait D` runs again
- **THEN** retry 3 is typed 4 minutes after the last failure, not 1 minute after the new wait started

#### Scenario: Second failure seen only by a later wait
- **GIVEN** round 3's first failure at T1 was retried, the retry turn failed at T2 while no wait was running
- **WHEN** `agk apply wait D` starts after T2
- **THEN** it treats T2 as a new failure and types retry 2 two minutes after T2

#### Scenario: Failure already retried
- **GIVEN** retry 1 answered the failure at T1 and `turn.json` still records round 3, `stopped`, failed at T1
- **WHEN** `agk apply wait D` runs again
- **THEN** it types nothing for that failure

#### Scenario: User resumed the applier during the pause, round done
- **GIVEN** round 3's turn failed and the wait is in the pause before retry 1
- **WHEN** the user types into the companion, the applier works and writes a valid `done` report before the pause ends
- **THEN** no kickoff line is typed and the wait prints `status` `done`

#### Scenario: User resumed the applier during the pause, turn still running
- **GIVEN** round 3's turn failed and the wait is in the pause before retry 1
- **WHEN** the user's answer starts a turn of round 3 that is still running when the pause ends
- **THEN** no kickoff line is typed and the wait follows the running turn

#### Scenario: Retry line not confirmed
- **GIVEN** the wait typed retry 1 for round 3, the applier does not report `active`, even after the Enter retry, and `turn.json` still records the failure retry 1 answered, with no report
- **WHEN** the start confirmation gives up
- **THEN** the wait prints `{"status":"needs-human","round":3,"reason":"api-error"}`

#### Scenario: Retry failed again before active was seen
- **GIVEN** the wait typed retry 1 for round 3, the retry turn started and failed again at T2 before any `active` status was observed
- **WHEN** the start confirmation gives up
- **THEN** the wait does not print `api-error`; it treats T2 as a new failure and types retry 2 two minutes after T2

#### Scenario: Report written before active was seen
- **GIVEN** the wait typed retry 1 for round 3 and the applier wrote a valid `done` report before any `active` status was observed
- **WHEN** the start confirmation gives up
- **THEN** the wait prints `status` `done`

#### Scenario: Retry blocked by a permission prompt
- **GIVEN** round 3's turn failed and a permission prompt opens in the companion during the pause
- **WHEN** the pause ends
- **THEN** nothing is typed and the wait prints `needs-human` with `reason` `permission`

#### Scenario: Codex applier
- **GIVEN** a codex applier, which records no turn state
- **WHEN** its turn ends without a report
- **THEN** `agk apply wait D` prints `needs-human` with `reason` `no-report` as before and retries nothing

#### Scenario: Usage limit is not retried
- **GIVEN** round 3 had 2 retries and `turn.json` records round 3, `stopped`, failed on a usage limit that resets in four hours
- **WHEN** `agk apply wait D` runs until the reset
- **THEN** no kickoff line is typed, the retry count stays 2 and the wait never prints `api-error`

### Requirement: Recorded turn end counts as the turn being over
For a run whose applier records its turn state, the wait for the applier's turn to be over before a line is typed into it (by `agk apply send` and by a retry of `agk apply wait`) SHALL also end when `turn.json` records the turn of the applier's latest round `stopped` with nothing in flight, failed or not, even while the agent status still shows `active`. A permission prompt (status `blocked`) SHALL still refuse the line, and a gone companion SHALL still give its error. A status that was already `active` when the line was typed SHALL NOT confirm its start: the start of a line typed into such a run SHALL then be confirmed only by a turn state of the new turn (for `agk apply send`, round k+1 recorded `running`; for a retry, a turn state other than the retried failure) or by the round's report, and without that evidence `agk apply send` SHALL print `"started": false` and a retry SHALL print `needs-human` with `reason` `api-error`.

#### Scenario: Native applier after an API error
- **GIVEN** a claude applier with no provider whose round 1 turn ended on an API error: `turn.json` records round 1, `stopped`, failed, and the agent status stays `active` because the user's status hooks do not run on `StopFailure`
- **WHEN** the agent runs `agk apply send D notes.md`
- **THEN** the line for round 2 is typed without waiting for the 600 s timeout, and the command does not exit with "busy"

#### Scenario: Status lags behind a normal stop
- **GIVEN** `turn.json` records round 2, `stopped` with nothing in flight and the status still shows `active`
- **WHEN** a retry or `agk apply send` waits for the turn to be over
- **THEN** the wait ends on the recorded stop

#### Scenario: Line typed but not submitted while the status lags
- **GIVEN** `turn.json` records round 1, `stopped`, the status stays `active` throughout, and the line typed by `agk apply send D notes.md` sits unsent in the input box
- **WHEN** the start confirmation runs and `turn.json` does not change
- **THEN** stdout is `{"round":2,"started":false}` with the stderr warning, not `"started": true`

#### Scenario: Line submitted while the status lags
- **GIVEN** `turn.json` records round 1, `stopped`, and the status stays `active` throughout
- **WHEN** `agk apply send D notes.md` types the line and the kickoff hook records round 2, `running`
- **THEN** stdout is `{"round":2,"started":true}`

#### Scenario: Turn really running
- **GIVEN** `turn.json` records round 2, `running` and the status shows `active`
- **WHEN** the agent runs `agk apply send D notes.md --timeout 30`
- **THEN** nothing is typed and the command exits 1 saying the applier is busy, as before

### Requirement: Repeated wait on an unchanged outcome
When `agk apply wait` prints `needs-human` for round k (any reason), it SHALL record in the round's directory the reason and what it decided on: the turn state it read, the agent status and, for `invalid-report`, the report. A later `agk apply wait` of round k that finds that same outcome still standing (no report or the same invalid report, the same turn state, and for `permission` the prompt still open) SHALL NOT print it at once: it SHALL wait until something changes (the report is written or rewritten, the turn state changes, the permission prompt closes, the companion is gone, or, for a run without turn state, the status turns `active` from the status the record saw) and then decide as usual. A status that was already `active` when the record was written SHALL NOT end the wait, and for a run with turn state the status alone SHALL NOT count as the applier working again. A permission prompt that opens while it waits SHALL give `needs-human` with `reason` `permission` at once, whatever the recorded reason. When the timeout passes, it SHALL decide again from the current state, which prints the same outcome when nothing changed. This SHALL hold for runs with and without recorded turn state. A wait that finds no such record, or a record of another round, SHALL decide at once as before.

#### Scenario: Wait again on an open permission prompt
- **GIVEN** `agk apply wait D` printed `needs-human` with `reason` `permission` for round 1, and the prompt is still open
- **WHEN** the agent runs `agk apply wait D` again and the user answers the prompt two minutes later, after which the applier writes a valid `done` report
- **THEN** the second wait does not return before the prompt is answered, and prints `status` `done`

#### Scenario: Wait again on a question nobody answered
- **GIVEN** `agk apply wait D` printed `needs-human` with `reason` `no-report` for round 2, and nothing changed since
- **WHEN** the agent runs `agk apply wait D --timeout 60`
- **THEN** it prints `{"status":"needs-human","round":2,"reason":"no-report"}` only after 60 seconds

#### Scenario: User answered the question in the companion
- **GIVEN** `agk apply wait D` printed `needs-human` with `reason` `no-report` for round 2
- **WHEN** the user types an answer into the companion, a turn of round 2 starts, and the agent runs `agk apply wait D`
- **THEN** the wait follows the new turn as usual

#### Scenario: Run without turn state answered, then a new prompt
- **GIVEN** a codex applier (no turn state); `agk apply wait D` printed `needs-human` with `reason` `no-report` for round 1
- **WHEN** the agent runs `agk apply wait D` again, the user answers in the companion (status `active`), and the new turn opens a permission prompt (status `blocked`) without writing a report
- **THEN** the second wait prints `needs-human` with `reason` `permission` as soon as the prompt opens

#### Scenario: Lagging active after retries were used up
- **GIVEN** a native claude run printed `needs-human` with `reason` `api-error` for round 3; `turn.json` still records that failure and the status stays `active`
- **WHEN** the agent runs `agk apply wait D --timeout 60` and nothing changes
- **THEN** it prints `{"status":"needs-human","round":3,"reason":"api-error"}` only after 60 seconds

#### Scenario: Lagging active after a normal stop
- **GIVEN** a hooked run printed `needs-human` with `reason` `no-report` for round 2; `turn.json` still records round 2, `stopped` with nothing in flight, and the status stays `active`
- **WHEN** the agent runs `agk apply wait D --timeout 60` and nothing changes
- **THEN** it prints `needs-human` with `reason` `no-report` only after 60 seconds

#### Scenario: First wait decides at once
- **GIVEN** round 2 has no record of a printed `needs-human`, no report, and its turn state records `stopped` with nothing in flight
- **WHEN** the agent runs `agk apply wait D`
- **THEN** it prints `needs-human` with `reason` `no-report` without waiting

### Requirement: Contradiction is an immediate blocked
The applier rules of every harness SHALL tell the applier to stop at once with a `blocked` report, naming both sides, when existing code, a test or a gate contradicts the design, the tasks or the rules, or when a gate fails for a reason outside the change; and to stop the same way when it notices it is going back and forth on one question. It SHALL NOT be told to deliberate further, work around the contradiction or widen scope to resolve it.

#### Scenario: Existing test contradicts the design
- **GIVEN** a task requires every existing test to stay green and the design changes a behavior one existing test asserts
- **WHEN** the applier finds the contradiction
- **THEN** its rules tell it to write a `blocked` report naming the test and the design decision, with `artifact` `design` or `tasks`

#### Scenario: Gate red for an outside reason
- **GIVEN** the lint gate fails only on files outside the change
- **WHEN** the applier runs the gates of its last task
- **THEN** its rules tell it to stop with `blocked`, quoting the failure, instead of changing the lint configuration

#### Scenario: Rules of every harness
- **WHEN** `agk apply start` writes the rules of a claude, codex or pi applier
- **THEN** they hold the contradiction rule

### Requirement: Fresh follow-up round
`agk apply send --fresh <run-dir> (<file> | --stdin) [--timeout SECONDS]` SHALL start round k+1 of the same run in a new session of its pi applier. It SHALL refuse with exit 1, before it records or types anything, a run whose harness is not pi and a run whose `worker.json` lacks `fresh_sessions` `true` (started by an earlier agk, whose extension has no `/agk-fresh`). Otherwise it SHALL behave as the follow-up round (the wait for the turn to end, the same refusals, the same stdout and the same `started` check), with these differences:

- It SHALL write `rounds/<k+1>/prompt.md` from the built-in fresh template. The prompt SHALL name the change, the given message and the absolute path of `rounds/<k+1>/report.json`. It SHALL tell the applier that it starts in a new session, that the earlier session was set aside after a loop, and that the work so far is recorded in the tasks file's checkboxes, in the notes file and as uncommitted changes in the working tree. It SHALL tell the applier to read its notes file first and to get the change's instructions with `openspec instructions apply`.
- It SHALL create the marker `rounds/<k+1>/fresh` with the prompt, before it types anything.
- Inside agterm it SHALL type the single line `/agk-fresh <run-dir>/rounds/<k+1>/prompt.md` followed by Enter, instead of the line to read the prompt.
- Outside agterm it SHALL run the round headless under a new session id, which it records as the run's `session` in `worker.json`, instead of continuing the run's session.

#### Scenario: Fresh round in the companion
- **GIVEN** apply run D of a pi applier whose round 3 ended `blocked` with `fresh` `true`
- **WHEN** the agent runs `agk apply send --fresh D note.md`
- **THEN** `rounds/4/prompt.md` holds the change name, the content of `note.md` and the absolute path of `rounds/4/report.json`, `rounds/4/fresh` exists, the companion receives the line `/agk-fresh D/rounds/4/prompt.md` followed by Enter, and stdout is `{"round":4,"started":true}`

#### Scenario: Fresh round outside agterm
- **GIVEN** an apply run D of a pi applier with no companion and `session` `S-1` in `worker.json`
- **WHEN** the agent runs `agk apply send --fresh D note.md`
- **THEN** round 2 runs headless under a session id other than `S-1`, pi is not asked to resume `S-1`, `worker.json` records the new id, and stdout is `{"round":2}`

#### Scenario: Fresh round of a claude applier
- **GIVEN** apply run D of a claude applier
- **WHEN** the agent runs `agk apply send --fresh D note.md`
- **THEN** the command exits 1 saying `--fresh` needs a pi applier, no round is recorded and nothing is typed

#### Scenario: Run started before fresh sessions
- **GIVEN** apply run D of a pi applier whose `worker.json` has no `fresh_sessions`
- **WHEN** the agent runs `agk apply send --fresh D note.md`
- **THEN** the command exits 1 saying the run does not support fresh sessions and must be started again, no round is recorded and nothing is typed

#### Scenario: Applier still busy
- **GIVEN** the pi applier of D is mid-turn
- **WHEN** the agent runs `agk apply send --fresh D note.md --timeout 30` and the turn does not end within 30 seconds
- **THEN** nothing is typed into the companion, no new round is recorded, no `fresh` marker is written and the command exits 1 saying the applier is busy

### Requirement: Codex applier idle confirmed by its screen
For a codex applier whose current round has no report file, an `idle` agent status SHALL count as the end of its turn only when the companion's screen confirms it: two reads taken one poll interval (5 s) apart are identical, and their last lines show neither a codex dialog (to confirm, submit an answer or allow a command) nor codex's working indicator (`esc to interrupt`). While the status stays `idle` and the screen does not confirm it, `agk apply wait` SHALL keep waiting, reading the screen once per poll interval, until the report appears, the status changes, the screen confirms the turn end, the companion is gone or the timeout passes. A timeout SHALL print `running`. When the screen cannot be read, the `idle` status SHALL count as the end of the turn, as before. A `completed` or `blocked` status SHALL decide at once, without reading the screen. Claude and pi appliers SHALL keep their rules.

#### Scenario: Idle in the middle of a codex turn
- **GIVEN** apply run D with a codex applier whose status turns from `active` to `idle` while it is still working, whose screen changes between reads, and whose round 1 has no `report.json`
- **WHEN** the agent runs `agk apply wait D` and the applier later writes a valid `done` report
- **THEN** the wait does not print `needs-human`, and prints `done` for round 1 once the report is written

#### Scenario: Codex turn ended with a question, then visited
- **GIVEN** a codex applier whose turn ended with a question (status `completed`, then `idle`), no `report.json`, and a screen that does not change and shows no dialog and no working indicator
- **WHEN** the agent runs `agk apply wait D`
- **THEN** it prints `needs-human` with `reason` `no-report` within about two poll intervals

#### Scenario: Screen cannot be read
- **GIVEN** a codex applier with status `idle`, no `report.json`, and a screen read that fails
- **WHEN** the agent runs `agk apply wait D`
- **THEN** it prints `needs-human` with `reason` `no-report`

### Requirement: Applier closed after verify
The `agk-apply` skill SHALL have the main session run `agk apply close <run-dir>` without asking once `openspec-verify-change` reported 0 CRITICAL for the change, nothing is left to send to the applier, and the last code review still covers the current code. It SHALL NOT close the applier on a review approve alone. The user's own word to close it earlier or to keep it open SHALL win.

#### Scenario: Verify passed
- **GIVEN** the code review approved, and verify after it reported 0 CRITICAL and no WARNING to fix
- **WHEN** `agk review fresh` answers `"fresh": true` for the approving review run
- **THEN** the main session runs `agk apply close` on the applier's run directory without asking and without waiting for `/agk-archive`

#### Scenario: Review approved, verify not run yet
- **GIVEN** the code review approved and verify has not run
- **WHEN** the main session goes on to verify
- **THEN** the applier stays open

#### Scenario: Verify CRITICAL
- **GIVEN** verify reported a CRITICAL issue
- **WHEN** the main session handles it
- **THEN** the applier stays open and receives the issue with `agk apply send`

#### Scenario: Verify run by the archive skill
- **GIVEN** `/agk-archive` runs verify as its own gate while the applier is still open
- **WHEN** that verify passes
- **THEN** the applier is closed by the archive skill after the archive succeeded, not before it
