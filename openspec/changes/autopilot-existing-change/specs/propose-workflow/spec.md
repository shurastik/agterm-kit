## MODIFIED Requirements

### Requirement: Nothing unreviewed is closed
The skill SHALL close the reviewer only when the last passing round saw the current artifacts. Any artifact change after that round, from the user's annotations or the agent's fixes, SHALL go through another `agk review send` round first. The artifacts of a round are the files it reviewed: the change's files and the main spec of each capability the change has a delta for.

#### Scenario: User annotations changed the plan
- **GIVEN** the reviewer passed the plan and the user's revdiff annotations led to an edit of `design.md`
- **WHEN** the user quits revdiff without further annotations
- **THEN** `agk review send` runs before `agk review close`

#### Scenario: Nothing changed after the pass
- **GIVEN** the reviewer passed the plan and the user quit revdiff without annotations
- **WHEN** the agent continues
- **THEN** it runs `agk review close <dir>` with no further review round
