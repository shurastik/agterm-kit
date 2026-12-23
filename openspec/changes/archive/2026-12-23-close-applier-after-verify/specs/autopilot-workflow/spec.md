# Spec Delta

## ADDED Requirements

### Requirement: Workers closed on a finished run
When the last code review round approved and verify after it reported 0 CRITICAL, both on the current files, the skill SHALL close the applier with `agk apply close` and every reviewer of the run that is still open with `agk review close`, before `agk autopilot off`. It SHALL NOT close the applier earlier in the run. A stopped run SHALL close no companion.

#### Scenario: Applier closed on a finished run
- **GIVEN** verify reported 0 CRITICAL and `agk review fresh` after it answered `"fresh": true`
- **WHEN** the skill ends the run
- **THEN** `agk apply close` runs on the applier's run directory after that check and before `agk autopilot off`

#### Scenario: Applier kept while verify has issues
- **GIVEN** the first verify reports a CRITICAL issue and the second one none
- **WHEN** the skill handles the issue and finishes the run
- **THEN** `agk apply close` runs only after the second verify

#### Scenario: Stopped run keeps the applier
- **GIVEN** the code reviewer's round 5 still has findings
- **WHEN** the skill stops
- **THEN** no `agk apply close` and no `agk review close` runs
