## MODIFIED Requirements

### Requirement: Wait for the applier
`agk apply wait <run-dir> [--timeout SECONDS]` (default 3600) SHALL print one JSON object with `status` and `round` and exit 0. The status SHALL be `done` or `blocked` from a valid report of the current round (with the report's fields), `needs-human` when the turn ended without a valid report or the agent asks for permission, `cancelled` when the companion is gone, or `running` on timeout. It SHALL NOT close the companion.

For a run whose applier records its turn state, only a turn state of the current round counts; one of an earlier round counts as missing. A recorded turn state of the current round SHALL count as the round having started. A turn that ended with background tasks in flight or a scheduled wakeup SHALL count as a pause, not as the end of the round: `agk apply wait` SHALL keep waiting until the report appears, the applier resumes and ends a turn, a permission prompt opens, the companion is gone or the timeout passes. A timeout during a pause SHALL print `running` with `reason` `background` and `background` set to the number of tasks and wakeups in flight. While the recorded turn state is `running`, a `completed` or `idle` status SHALL NOT end the wait. A turn state that is still missing after the round started and the status shows the turn over SHALL be waited for up to 30 seconds and then treated as a turn that ended with nothing in flight. Before printing `no-report`, the wait SHALL check the companion once more: gone gives `cancelled`, a permission prompt gives `permission`. Runs without recorded turn state SHALL keep deciding from the agent status alone, except that a codex applier's `idle` counts as the end of its turn only once its screen confirms it (see Codex applier idle confirmed by its screen). A turn of the current round recorded as failed SHALL NOT print `no-report`: the wait SHALL retry it (see Retry of a turn that ended on an API error).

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

## ADDED Requirements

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
