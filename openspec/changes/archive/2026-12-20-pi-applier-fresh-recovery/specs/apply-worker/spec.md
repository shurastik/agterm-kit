## ADDED Requirements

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
