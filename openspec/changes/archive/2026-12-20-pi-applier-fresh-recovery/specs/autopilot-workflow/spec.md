## MODIFIED Requirements

### Requirement: Applier blocked
When the applier reports `blocked`, the skill SHALL resolve it itself. It SHALL edit the named artifact (or decide a `finding`), record a decision, have every planning-artifact edit pass a plan review round, and only then send the applier a note to continue. A `blocked` outcome with `reason` `generation-loop` or `compaction-loop` names no artifact. For such an outcome the skill SHALL read the `problem` (the quoted end of the response, or the compaction rule), decide what the applier was stuck on and resolve it the same way, editing an artifact only when its decision changes one. When the outcome has `fresh` `true`, the skill SHALL deliver the note with `agk apply send --fresh` instead of `agk apply send`, without asking the user. The note SHALL say what the applier was stuck on and how to proceed.

#### Scenario: Blocked on tasks
- **GIVEN** the applier reports `blocked` with artifact `tasks`
- **WHEN** the skill handles it
- **THEN** `tasks.md` is edited, a decision is recorded, a plan review round approves the edited plan, and after that `agk apply send` delivers the note

#### Scenario: Stopped in a generation loop
- **GIVEN** `agk apply wait` prints `blocked` with `reason` `generation-loop` and a `problem` quoting reasoning about whether to change a lint configuration outside the change
- **WHEN** the skill handles it
- **THEN** it records a decision on that question, the decision passes a plan review round, and `agk apply send` delivers a note naming it

#### Scenario: Loop outcome asks for a fresh session
- **GIVEN** `agk apply wait` prints `blocked` with `reason` `compaction-loop` and `fresh` `true`
- **WHEN** the skill handles it
- **THEN** it records a decision on how the applier should proceed, the decision passes a plan review round, and `agk apply send --fresh` delivers a note naming it, without turning to the user
