## ADDED Requirements

### Requirement: Aborted responses kept out of model requests
agk's pi extension SHALL drop every assistant message whose `stopReason` is `aborted` from the messages pi sends to the model on each request, through pi's `context` hook. It SHALL keep every other message, in order. It SHALL NOT change the session file. A request without an aborted assistant message SHALL go out unchanged.

#### Scenario: Looping response stopped by agk
- **GIVEN** a pi applier session whose round 2 response was aborted after the generation hook, leaving an assistant message with `stopReason` `aborted` and 27000 characters of repeated thinking
- **WHEN** round 3's kickoff line makes pi send its next model request
- **THEN** the request holds every earlier message except that aborted one, and the session file still holds the aborted message

#### Scenario: Nothing aborted
- **GIVEN** a pi applier session without an aborted assistant message
- **WHEN** pi sends a model request
- **THEN** the extension leaves the message list as pi built it

### Requirement: Fresh session command
agk's pi extension SHALL register the command `/agk-fresh <prompt>`, with no argument completions. When `<prompt>` (trimmed) is `<run>/rounds/<k>/prompt.md` of this run with a positive round number k without leading zeros, the command SHALL start a new pi session with `ctx.newSession()`, naming the current session file as the parent. It SHALL send the new session the kickoff line `Read <run>/rounds/<k>/prompt.md and follow it.` as a user message. Any other argument SHALL start no session and send nothing. The extension instance that pi loads for the new session SHALL take that kickoff line as its last kickoff line, so the compaction and generation hooks of the new session report to round k.

#### Scenario: Fresh round started
- **GIVEN** a live pi applier of run D whose round 3 ended on a compaction loop, and `rounds/4/prompt.md` written by agk
- **WHEN** the line `/agk-fresh D/rounds/4/prompt.md` is typed into pi
- **THEN** pi starts a new session whose header names the old session file as its parent, the new session's first user message is `Read D/rounds/4/prompt.md and follow it.`, and a compaction in it is recorded in `rounds/4/compactions.jsonl`

#### Scenario: Prompt of another run
- **GIVEN** a live pi applier of run D
- **WHEN** the line `/agk-fresh /tmp/other/rounds/2/prompt.md` is typed into pi
- **THEN** pi starts no new session and sends no message

### Requirement: Fresh session reported
When pi starts the extension for a new session (`session_start` with `reason` `new`), the extension SHALL run `agk apply hook session <run> <session-id>` with the new session's id. The hook SHALL write that id as the run's `session` in `worker.json` (temp file and rename) and SHALL change nothing else there. It SHALL always exit 0 and print nothing. An id that is empty or contains characters other than letters, digits, `-` and `_`, or a run directory it cannot read or write, SHALL make it change nothing. A failed hook SHALL never stop pi.

#### Scenario: New session id recorded
- **GIVEN** run D whose `worker.json` has `session` `S-1`
- **WHEN** `/agk-fresh` starts a new pi session with id `S-2`
- **THEN** `worker.json` of D has `session` `S-2`, and its other fields are unchanged

#### Scenario: Bad id refused
- **WHEN** the hook runs with session id `../x`
- **THEN** `worker.json` is unchanged, the hook prints nothing and exits 0

### Requirement: Loop outcome ladder
The outcome of a round k that holds a `compaction-loop` or `generation-loop` marker and no valid report (a looping round) SHALL be decided from the streak: round k and the rounds right before it that are looping rounds too. A round counts as fresh when it holds the marker `rounds/<j>/fresh`. In the order below, the first rule that matches decides the outcome:

1. Any round of the streak is fresh: `needs-human` with the reason of round k (`compaction-loop` when it holds that marker, else `generation-loop`).
2. Round k holds `compaction-loop`: `blocked` with `reason` `compaction-loop`, `fresh` `true`, no `artifact`, and a `problem` saying the applier was stopped in a compaction loop. The `problem` SHALL name the marker's rule when the marker has one.
3. The streak has 2 or more rounds: `blocked` with `reason` `generation-loop`, `fresh` `true`, no `artifact`, and the `problem` of the generation loop outcome.
4. Otherwise: the generation loop outcome (`blocked`, `reason` `generation-loop`, no `fresh`).

A valid report of round k SHALL still decide first. The outcome's `fresh` field SHALL be absent when it is not `true`. A companion that is gone SHALL decide as before, without the ladder. A run that does not support fresh sessions (its `worker.json` lacks `fresh_sessions` `true`) SHALL never get `fresh` and SHALL keep the outcomes from before fresh sessions, instead of the rules above: a compaction loop in round k is `needs-human` with `reason` `compaction-loop`; a generation loop in round k is `needs-human` with `reason` `generation-loop` when round k-1 holds a `generation-loop` marker and no valid report, and rule 4's outcome otherwise.

#### Scenario: Second generation loop in a row
- **GIVEN** round 2 holds `generation-loop` and no report, and round 3, sent into the same session after it, holds `generation-loop` and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `blocked`, `round` 3, `reason` `generation-loop`, `fresh` `true` and a `problem` quoting the tail of round 3

#### Scenario: Compaction loop calls for a fresh session
- **GIVEN** round 1 of a pi applier holds `compaction-loop` and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `blocked`, `round` 1, `reason` `compaction-loop` and `fresh` `true`

#### Scenario: Loop in a fresh round
- **GIVEN** round 4 holds the marker `fresh`, a `generation-loop` marker and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `needs-human`, `round` 4 and `reason` `generation-loop`

#### Scenario: Loop right after a looping fresh round
- **GIVEN** round 4 holds `fresh` and `compaction-loop` and no report, and round 5, a note into the same session, holds `generation-loop` and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `needs-human`, `round` 5 and `reason` `generation-loop`

#### Scenario: Run started before fresh sessions
- **GIVEN** a pi applier run whose `worker.json` has no `fresh_sessions`, and round 1 holds `compaction-loop` and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `needs-human`, `reason` `compaction-loop` and no `fresh` field

#### Scenario: Older run, generation loop after a compaction loop
- **GIVEN** a pi applier run whose `worker.json` has no `fresh_sessions`, round 1 holds only `compaction-loop` and no report, and round 2 holds only `generation-loop` and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `blocked`, `round` 2, `reason` `generation-loop` and no `fresh` field

#### Scenario: Fresh round that finished breaks the streak
- **GIVEN** round 4 holds `fresh` and a valid `done` report, and round 5 holds `generation-loop` and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `blocked`, `reason` `generation-loop` and no `fresh` field

### Requirement: Fresh sessions pinned to the run
`agk apply start` of a pi applier SHALL record `fresh_sessions` `true` in the run's `worker.json`, because the extension it writes registers `/agk-fresh`. It SHALL NOT record it for any other harness. A run keeps the value it started with.

#### Scenario: pi run supports fresh sessions
- **WHEN** `agk apply start add-auth` starts a pi applier
- **THEN** the run's `worker.json` has `fresh_sessions` `true`

#### Scenario: claude run does not
- **WHEN** `agk apply start add-auth` starts a claude applier
- **THEN** the run's `worker.json` has no `fresh_sessions` field

## MODIFIED Requirements

### Requirement: Compaction loop ends the round
The hook SHALL decide that pi is in a compaction loop in any of three cases. First, the last 3 records of the round each have `turns` at most 3 and their `summary_chars` do not decrease (each at least the one before it). Second, the newest record's `summary_chars` is at least the run's `max_context` (a summary of about N/4 tokens). Third, the no-progress rule fires. Without `max_context` the `max_context` rule SHALL NOT apply. On a loop the hook SHALL write the marker `rounds/<k>/compaction-loop`, naming the rule that fired, and print `stop`; otherwise it SHALL print nothing. When the hook prints `stop`, the extension SHALL abort pi's current operation, so the turn ends. The applier's outcome (`agk apply wait`, and an inline round's outcome) for a round with a `compaction-loop` marker and no report SHALL follow the loop outcome ladder: `blocked` with `reason` `compaction-loop` and `fresh` `true`, or `needs-human` with `reason` `compaction-loop` after a fresh round or in a run without fresh sessions. A valid report of the round still decides first. The companion SHALL stay open. An inline pi round (outside agterm) that ended because of that abort SHALL NOT be an agk error. `agk apply start` or `agk apply send` SHALL end as after any finished round, and the round's outcome SHALL follow the ladder. A failed or aborted pi round without the marker SHALL stay an error as before.

#### Scenario: Compactions every turn
- **GIVEN** round 1 of a pi applier with `max_context` 75000 whose records are `{"turns":9,"summary_chars":30000}`, `{"turns":2,"summary_chars":41000}` and `{"turns":1,"summary_chars":45000}`
- **WHEN** pi completes another compaction 1 turn after the last, with a summary of 47000 characters
- **THEN** the hook writes `rounds/1/compaction-loop` and prints `stop`, pi stops, and `agk apply wait` prints `status` `blocked`, `round` 1, `reason` `compaction-loop` and `fresh` `true`

#### Scenario: Inline round stopped by the loop
- **GIVEN** `AGTERM_ENABLED` is unset and a pi applier round 1 whose hook wrote `rounds/1/compaction-loop`
- **WHEN** the extension aborts pi and pi's last reply ends with `stopReason` `aborted`
- **THEN** `agk apply start` exits 0 as after any round, and `agk apply wait D` prints `status` `blocked`, `reason` `compaction-loop` and `fresh` `true`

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

### Requirement: No-progress compaction loop
The hook SHALL decide that pi is in a compaction loop, rule `no-progress`, when the last 3 records of the round all carry a `tree` and it is the same in all three, whatever their `turns` and `summary_chars` and with or without `max_context`. It SHALL then end the round as for any compaction loop: marker naming `no-progress`, `stop`, and the outcome of the loop outcome ladder (`blocked` / `compaction-loop` with `fresh` `true`, or `needs-human` / `compaction-loop` after a fresh round or in a run without fresh sessions).

#### Scenario: Reading without progress
- **GIVEN** round 1 of a pi applier with `max_context` 80000 whose records are `{"turns":10,"summary_chars":11215,"tree":"F"}` and `{"turns":8,"summary_chars":13810,"tree":"F"}`
- **WHEN** pi completes a compaction 11 turns after the last, with a summary of 21701 characters, and the working tree still has fingerprint F
- **THEN** the hook writes `rounds/1/compaction-loop` naming the rule `no-progress` and prints `stop`, and `agk apply wait` prints `status` `blocked`, `reason` `compaction-loop` and `fresh` `true`

#### Scenario: Progress between compactions
- **GIVEN** round 1 of a pi applier whose records carry `tree` F, F
- **WHEN** pi completes a compaction 9 turns after the last and the working tree now has fingerprint G
- **THEN** the hook writes no marker and prints nothing

#### Scenario: Record without fingerprint breaks the run
- **GIVEN** round 1 of a pi applier whose records are `{"turns":9,...,"tree":"F"}` and `{"turns":8,...}` without `tree`
- **WHEN** pi completes a compaction 7 turns after the last with fingerprint F
- **THEN** the no-progress rule does not fire

### Requirement: Generation loop outcome
For a round with a `generation-loop` marker and no report, the outcome (`agk apply wait`, and an inline round's) SHALL follow the loop outcome ladder. A first generation loop is `blocked` with `reason` `generation-loop`, no `artifact`, and a `problem` naming the rule and quoting the marker's tail. A valid report of the round SHALL decide first, and a `compaction-loop` marker of the same round second. The companion SHALL stay open.

#### Scenario: First generation loop
- **GIVEN** round 2 of a pi applier holds `generation-loop` with rule `timeout` and no report, and round 1 ended with a `done` report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `blocked`, `round` 2, `reason` `generation-loop` and a `problem` that names `timeout` and quotes the tail, and no `fresh` field

#### Scenario: Report wins
- **GIVEN** round 1 holds a valid `done` report and a `generation-loop` marker
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `done` from the report

#### Scenario: Compaction loop wins
- **GIVEN** round 1 holds a `compaction-loop` marker, a `generation-loop` marker and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `blocked`, `reason` `compaction-loop` and `fresh` `true`

## REMOVED Requirements

### Requirement: Repeated generation loop needs a human
**Reason**: A second generation loop in a row no longer stops the run for the user. The loop outcome ladder answers it with `blocked` and `fresh: true`, and needs a human only after a fresh round loops too.
**Migration**: Callers that waited for `needs-human` with `reason` `generation-loop` after two looping rounds read `fresh: true` on the `blocked` outcome instead, and send the next round with `agk apply send --fresh`.
