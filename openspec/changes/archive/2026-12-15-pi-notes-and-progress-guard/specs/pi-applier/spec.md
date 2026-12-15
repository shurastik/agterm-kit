# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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

