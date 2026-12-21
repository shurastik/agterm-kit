## MODIFIED Requirements

### Requirement: Reviewer needs the user
Inside agterm, `agk review wait` SHALL report `needs-human` without recording an outcome:
- with reason `no-output` when the reviewer's turn ended and the current round has no output file. The turn ended when the reviewer's status is `completed`, or when it is `idle` and the rule for that harness holds: for a claude reviewer the `idle` status alone, for a codex reviewer an `idle` status confirmed by its screen (see Codex reviewer idle confirmed by its screen);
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

## ADDED Requirements

### Requirement: Codex reviewer idle confirmed by its screen
For a codex reviewer whose current round has no valid output file (none, or an invalid one that may still be half written), an `idle` agent status SHALL count as the end of its turn only when the companion's screen confirms it: two reads taken one poll interval (5 s) apart are identical, and their last lines show neither a codex dialog (to confirm, submit an answer or allow a command) nor codex's working indicator (`esc to interrupt`). While the status stays `idle` and the screen does not confirm it, `agk review wait` SHALL keep waiting, reading the screen once per poll interval, until a valid output file appears, the status changes, the screen confirms the turn end, the companion is gone or the timeout passes. A timeout SHALL print `running`. When the screen cannot be read, the `idle` status SHALL count as the end of the turn, as before. A `completed` or `blocked` status SHALL decide at once, without reading the screen.

#### Scenario: Idle in the middle of a codex turn
- **GIVEN** review run D with a codex reviewer whose status turns from `active` to `idle` while it is still working, whose screen changes between reads (a running timer), and whose round 1 has no `out/1.json`
- **WHEN** the agent runs `agk review wait D` and the reviewer later writes a valid `out/1.json`
- **THEN** the wait does not print `needs-human`, and prints `completed` for round 1 once the file is written

#### Scenario: Idle with the working indicator on a still screen
- **GIVEN** a codex reviewer with status `idle`, no `out/1.json`, and an unchanged screen whose last lines show `esc to interrupt`
- **WHEN** the agent runs `agk review wait D --timeout 30` and nothing changes
- **THEN** it prints `{"status":"running","round":1}` after 30 seconds and no `needs-human`

#### Scenario: Codex turn ended with a question, then visited
- **GIVEN** a codex reviewer that ended its turn with a question (status `completed`, then `idle` after the user visited it), no `out/1.json`, and a screen that does not change and shows no dialog and no working indicator
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `{"status":"needs-human","round":1,"reason":"no-output"}` within about two poll intervals

#### Scenario: Completed still decides at once
- **GIVEN** a codex reviewer whose status is `completed` and whose round 1 has no `out/1.json`
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `needs-human` with `reason` `no-output` without reading the screen

#### Scenario: Screen cannot be read
- **GIVEN** a codex reviewer with status `idle`, no `out/1.json`, and a screen read that fails
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `needs-human` with `reason` `no-output`

#### Scenario: Claude reviewer keeps the idle rule
- **GIVEN** a claude reviewer with status `idle` and no `out/1.json`
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `needs-human` with `reason` `no-output` without reading the screen

#### Scenario: Invalid output on a confirmed idle gets a fix-up
- **GIVEN** a codex reviewer with status `idle`, an invalid `out/1.json`, and a screen that does not change and shows no dialog and no working indicator
- **WHEN** the agent runs `agk review wait D`
- **THEN** the wait types a fix-up line into the companion, as for a turn that ended with an invalid output file

#### Scenario: Invalid output during a mid-turn idle
- **GIVEN** a codex reviewer with status `idle`, an invalid (half written) `out/1.json`, and a screen that changes between reads
- **WHEN** the agent runs `agk review wait D` and the reviewer finishes writing a valid `out/1.json`
- **THEN** no fix-up is typed, and the wait prints `completed` for round 1

### Requirement: Repeated review wait on an unchanged needs-human
When `agk review wait` prints `needs-human` for round k, it SHALL record in the round's directory (`rounds/<k>/needs-human.json`) the reason and the agent status it decided on. A later `agk review wait` of round k that finds that record, no output file, and for `permission` the prompt still open SHALL NOT print the outcome at once: it SHALL wait until the output file appears, the status turns `active` (a status that was already `active` when the record was written does not count), a permission prompt opens or closes, the companion is gone or the timeout passes, and then decide as usual. A permission prompt that opens while it waits SHALL give `needs-human` with `reason` `permission` at once, whatever the recorded reason. When the timeout passes it SHALL decide again from the current state. A wait that finds no record, or a record of another round, SHALL decide at once as before. `agk review send` SHALL NOT be affected: it starts a new round, and a record of an earlier round does not count.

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
