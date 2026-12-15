# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: pi applier reports its compactions
agk's pi extension SHALL, after every compaction pi completes, run `agk apply hook compaction <run> <turns> <summary-chars> <kickoff>` and wait for it, where `<turns>` is the number of turns pi ended since the previous compaction (since pi started, for the first), `<summary-chars>` the length of the new summary in characters and `<kickoff>` the last input pi received that names a round prompt. The hook SHALL append the record to `rounds/<k>/compactions.jsonl` of the round k whose kickoff line that is, never of the round in `<run>/round`; input that is not a kickoff line of the run SHALL make it record nothing. It SHALL always exit 0 and SHALL NOT fail pi: a run directory it cannot read or write makes it print nothing. The extension SHALL report compactions inside and outside agterm, and a failed hook SHALL never stop pi's work.

#### Scenario: Compaction recorded
- **GIVEN** a pi applier in round 2 that ended 5 turns since its last compaction
- **WHEN** pi completes a compaction whose summary has 12000 characters
- **THEN** `rounds/2/compactions.jsonl` of the run gains the record `{"turns":5,"summary_chars":12000}`

#### Scenario: Compaction while a send waits
- **GIVEN** a pi applier still working on round 1 and `agk apply send D note.md` waiting for that turn to end (the run's `round` file already says 2)
- **WHEN** pi completes a compaction before the turn ends
- **THEN** the record and any marker go to `rounds/1/`, and `rounds/2/` holds none

#### Scenario: Hook fails
- **GIVEN** the agk executable the extension names no longer exists
- **WHEN** pi completes a compaction
- **THEN** pi goes on working as without the extension

### Requirement: Compaction loop ends the round
The hook SHALL decide that pi is in a compaction loop when the last 3 records of the round each have `turns` at most 3 and their `summary_chars` do not decrease (each at least the one before it), or when the newest record's `summary_chars` is at least the run's `max_context` (a summary of about N/4 tokens). Without `max_context` only the first rule SHALL apply. On a loop the hook SHALL write the marker `rounds/<k>/compaction-loop` and print `stop`; otherwise it SHALL print nothing. When the hook prints `stop`, the extension SHALL abort pi's current operation, so the turn ends. For a round with a `compaction-loop` marker and no report, the applier's outcome (`agk apply wait`, and an inline round's outcome) SHALL be `needs-human` with `reason` `compaction-loop`; a valid report of the round still decides first. The companion SHALL stay open. An inline pi round (outside agterm) that ended because of that abort SHALL NOT be an agk error: `agk apply start` or `agk apply send` SHALL end as after any finished round, and the round's outcome SHALL be `needs-human` / `compaction-loop`; a failed or aborted pi round without the marker SHALL stay an error as before.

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
- **GIVEN** a pi applier with `max_context` 60000 whose round records are `{"turns":7,...}` and `{"turns":4,...}`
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
