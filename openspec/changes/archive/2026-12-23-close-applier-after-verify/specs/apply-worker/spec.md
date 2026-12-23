# Spec Delta

## ADDED Requirements

### Requirement: Applier closed after verify
The `agk-apply` skill SHALL have the main session run `agk apply close <run-dir>` without asking once `openspec-verify-change` reported 0 CRITICAL for the change, nothing is left to send to the applier, and the last code review still covers the current code. It SHALL NOT close the applier on a review approve alone. The user's own word to close it earlier or to keep it open SHALL win.

#### Scenario: Verify passed
- **GIVEN** the code review approved, and verify after it reported 0 CRITICAL and no WARNING to fix
- **WHEN** `agk review fresh` answers `"fresh": true` for the approving review run
- **THEN** the main session runs `agk apply close` on the applier's run directory without asking and without waiting for `/agk-archive`

#### Scenario: Review approved, verify not run yet
- **GIVEN** the code review approved and verify has not run
- **WHEN** the main session goes on to verify
- **THEN** the applier stays open

#### Scenario: Verify CRITICAL
- **GIVEN** verify reported a CRITICAL issue
- **WHEN** the main session handles it
- **THEN** the applier stays open and receives the issue with `agk apply send`

#### Scenario: Verify run by the archive skill
- **GIVEN** `/agk-archive` runs verify as its own gate while the applier is still open
- **WHEN** that verify passes
- **THEN** the applier is closed by the archive skill after the archive succeeded, not before it
