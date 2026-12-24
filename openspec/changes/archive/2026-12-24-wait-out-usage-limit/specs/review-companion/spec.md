# Spec Delta

## MODIFIED Requirements

### Requirement: Reviewer needs the user
Inside agterm, `agk review wait` SHALL report `needs-human` without recording an outcome:
- with reason `no-output` when the reviewer's turn ended and the current round has no output file. The turn ended when the reviewer's status is `completed`, or when it is `idle` and the rule for that harness holds: for a claude reviewer the `idle` status alone, for a codex reviewer an `idle` status confirmed by its screen (see Codex reviewer idle confirmed by its screen). A turn that a usage limit stopped SHALL NOT give `no-output`: the wait waits for the reset (see the `usage-limit` capability);
- with reason `permission` when the reviewer's agent status is `blocked`.

A later `agk review wait` SHALL pick the round up again once the user and the reviewer have produced the output file.

#### Scenario: Turn ended with a question
- **GIVEN** the reviewer of D ends its turn with a question and writes no `out/1.json`
- **WHEN** `agk review wait D` sees the turn end
- **THEN** it prints `{"status":"needs-human","round":1,"reason":"no-output"}` and writes no `result.json`

#### Scenario: Permission prompt
- **GIVEN** the reviewer's agent status becomes `blocked` before it wrote its output
- **WHEN** `agk review wait D` is waiting
- **THEN** it prints `status` `needs-human` with `reason` `permission`

#### Scenario: User helped, reviewer finished
- **GIVEN** an earlier `agk review wait D` reported `needs-human` and the user then talked the reviewer into writing a valid `out/1.json`
- **WHEN** the agent runs `agk review wait D` again
- **THEN** it records and prints the `completed` outcome of round 1

### Requirement: Claude reviewer status hooks
Restricted mode ignores the user's settings and so their agent-status hooks. So a claude reviewer in agterm SHALL get hooks from agk's own settings file: they set the companion's agent status to `active` when a turn starts, `completed` when it ends, also when it ends on an API error, and `blocked` on a permission request. When the API error is a usage limit, the hook SHALL record in the run directory that it is one and the reset time when the message carries one, before it sets the status, and a new turn SHALL clear that record. The hooks SHALL print nothing on stdout and SHALL NOT fail the turn.

#### Scenario: Turn end reported without user hooks
- **GIVEN** a claude reviewer in agterm whose user settings would be ignored
- **WHEN** its first turn ends
- **THEN** the companion's agent status becomes `completed`

#### Scenario: Turn ends on an API error
- **GIVEN** a claude reviewer in agterm whose turn ends on an API error that is not a usage limit
- **WHEN** `agk review wait D` is waiting
- **THEN** the companion's agent status becomes `completed` and the wait prints `needs-human` with `reason` `no-output` instead of waiting for the timeout

#### Scenario: Turn ends on a usage limit
- **GIVEN** a claude reviewer in agterm whose turn ends with `You've hit your 5-hour limit · resets 8:40pm (Europe/Riga)`
- **WHEN** its hook has run
- **THEN** the run directory records the limit with its reset time and no message text, and the status is `completed`

#### Scenario: Limit record cleared
- **GIVEN** the run directory records a usage limit of a claude reviewer
- **WHEN** the reviewer starts a turn, by itself after the reset or on a typed line
- **THEN** the record is gone and the status is `active`

### Requirement: Repeated review wait on an unchanged needs-human
When `agk review wait` prints `needs-human` for round k, it SHALL record in the round's directory (`rounds/<k>/needs-human.json`) the reason and the agent status it decided on, and for `limit` also what identifies the output file it saw. A later `agk review wait` of round k that finds that record, no output file, and for `permission` the prompt still open SHALL NOT print the outcome at once: it SHALL wait until the output file appears, the status turns `active` (a status that was already `active` when the record was written does not count), a permission prompt opens or closes, the companion is gone or the timeout passes, and then decide as usual. A permission prompt that opens while it waits SHALL give `needs-human` with `reason` `permission` at once, whatever the recorded reason. When the timeout passes it SHALL decide again from the current state. A wait that finds no record, or a record of another round, SHALL decide at once as before. For the reason `limit` an invalid output file SHALL count as no output file as long as it is the one the record saw. `agk review send` SHALL NOT be affected: it starts a new round, and a record of an earlier round does not count.

#### Scenario: Wait again on a question nobody answered
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `no-output` for round 2, and nothing changed since
- **WHEN** the agent runs `agk review wait D --timeout 60`
- **THEN** it prints `{"status":"needs-human","round":2,"reason":"no-output"}` only after 60 seconds

#### Scenario: Reviewer resumed after the question was answered
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `no-output` for round 1
- **WHEN** the user answers in the companion, the reviewer's status turns `active`, the agent runs `agk review wait D`, and the reviewer then writes a valid `out/1.json`
- **THEN** the wait prints `completed` for round 1

#### Scenario: Output appeared before the repeated wait
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `no-output` for round 1, and the reviewer then wrote a valid `out/1.json`
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `completed` for round 1 at once

#### Scenario: New permission prompt while waiting again
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `no-output` for round 1
- **WHEN** the agent runs `agk review wait D` again and the reviewer's status turns `blocked`
- **THEN** it prints `needs-human` with `reason` `permission` at once

#### Scenario: Run directory of an older agk
- **GIVEN** a review run whose round 1 has no `needs-human.json`, no output file, and a reviewer whose turn ended
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `needs-human` with `reason` `no-output` at once

#### Scenario: Wait again on a usage limit with an invalid output file
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `limit` for round 1 while an invalid `out/1.json` was on disk
- **WHEN** the agent runs `agk review wait D` again and the reviewer then rewrites `out/1.json` as a valid file
- **THEN** the second wait does not return before the file changes, and prints `completed` for round 1

### Requirement: Codex reviewer turn end from a settled screen
When a codex reviewer's status shows neither a turn end (`completed`, `idle`) nor a prompt (`blocked`), agk SHALL treat its turn as over if the round's outcome or output file is on disk, two screen reads 5 s apart are identical, and the screen shows no codex dialog to confirm, answer or allow a command. This holds for `agk review send` and for the fix-up decision of `agk review wait`; agk then types the line and warns on stderr. In `agk review wait`, a settled screen whose last message is a usage limit SHALL NOT lead to a fix-up: the wait waits for the reset (see the `usage-limit` capability).

#### Scenario: Status stuck at active after round 1
- **GIVEN** review run D with a codex reviewer whose round 1 has `result.json`, whose agent status stays `active`, and whose screen does not change
- **WHEN** the agent runs `agk review send D --note fixed.md`
- **THEN** the line for round 2 is typed into the companion within about two poll intervals, stderr carries a warning that the reviewer still reports `active` but its round is on disk and its screen has settled, stdout carries `"round": 2`, and the exit code is 0

#### Scenario: Screen still changing
- **GIVEN** review run D with a codex reviewer whose round 1 has `result.json`, whose status stays `active`, and whose screen changes between every two reads (its turn is still running)
- **WHEN** the agent runs `agk review send D --timeout 30`
- **THEN** nothing is typed into the companion, no new round is recorded and the command exits 1 saying the reviewer is busy

#### Scenario: Settled screen shows a codex dialog
- **GIVEN** review run D with a codex reviewer whose round 1 has `result.json`, whose status stays `active`, and whose unchanged screen ends with a footer asking to press Enter to confirm
- **WHEN** the agent runs `agk review send D --timeout 30`
- **THEN** nothing is typed into the companion, no new round is recorded and the command exits 1 saying the reviewer is busy

#### Scenario: Status still decides first
- **GIVEN** review run D with a codex reviewer whose round 1 has `result.json` and whose status turns `completed`
- **WHEN** the agent runs `agk review send D`
- **THEN** the line for round 2 is typed without waiting for the screen to settle, and no fallback warning is printed

#### Scenario: Screen cannot be read
- **GIVEN** review run D with a codex reviewer whose status stays `active` and whose screen read fails
- **WHEN** the agent runs `agk review send D --timeout 30`
- **THEN** the fallback does not apply, nothing is typed, and the command exits 1 saying the reviewer is busy

#### Scenario: Fix-up after an invalid output file
- **GIVEN** review run D with a codex reviewer that wrote an invalid `out/1.json`, whose status stays `active`, and whose screen does not change
- **WHEN** the agent runs `agk review wait D`
- **THEN** the wait types a fix-up line into the companion with the same stderr warning instead of waiting for a turn end until its timeout, and once the reviewer writes a valid `out/1.json` the wait prints `completed` for round 1

#### Scenario: No fix-up into a running turn
- **GIVEN** review run D with a codex reviewer that wrote an invalid `out/1.json`, whose status stays `active`, and whose screen changes between every two reads, or ends with a codex dialog
- **WHEN** the agent runs `agk review wait D --timeout 30`
- **THEN** no fix-up is typed and the wait prints `running` for round 1 when the timeout passes

#### Scenario: Claude reviewer keeps the status rule
- **GIVEN** review run D with a claude reviewer whose round 1 has `result.json`, whose status stays `active`, and whose screen does not change
- **WHEN** the agent runs `agk review send D --timeout 30`
- **THEN** nothing is typed, no new round is recorded and the command exits 1 saying the reviewer is busy

#### Scenario: Settled screen shows a usage limit
- **GIVEN** review run D with a codex reviewer that wrote an invalid `out/1.json`, whose status stays `active`, and whose unchanged screen ends with codex's usage limit message
- **WHEN** the agent runs `agk review wait D --timeout 30`
- **THEN** no fix-up is typed, no fix-up attempt is counted and the wait prints `running` with `reason` `limit` for round 1
