# Spec Delta

## MODIFIED Requirements

### Requirement: Applier blocked
When the applier reports `blocked`, the skill SHALL resolve it itself: edit the named artifact (or decide a `finding`), record a decision, have every planning-artifact edit pass a plan review round, and only then send the applier a note to continue. A `blocked` outcome with `reason` `generation-loop` names no artifact: the skill SHALL read the quoted end of the response, decide what the applier was stuck on and resolve it the same way, editing an artifact only when its decision changes one.

#### Scenario: Blocked on tasks
- **GIVEN** the applier reports `blocked` with artifact `tasks`
- **WHEN** the skill handles it
- **THEN** `tasks.md` is edited, a decision is recorded, a plan review round approves the edited plan, and after that `agk apply send` delivers the note

#### Scenario: Stopped in a generation loop
- **GIVEN** `agk apply wait` prints `blocked` with `reason` `generation-loop` and a `problem` quoting reasoning about whether to change a lint configuration outside the change
- **WHEN** the skill handles it
- **THEN** it records a decision on that question, the decision passes a plan review round, and `agk apply send` delivers a note naming it
