# Spec Delta

## ADDED Requirements

### Requirement: Contradiction is an immediate blocked
The applier rules of every harness SHALL tell the applier to stop at once with a `blocked` report, naming both sides, when existing code, a test or a gate contradicts the design, the tasks or the rules, or when a gate fails for a reason outside the change; and to stop the same way when it notices it is going back and forth on one question. It SHALL NOT be told to deliberate further, work around the contradiction or widen scope to resolve it.

#### Scenario: Existing test contradicts the design
- **GIVEN** a task requires every existing test to stay green and the design changes a behavior one existing test asserts
- **WHEN** the applier finds the contradiction
- **THEN** its rules tell it to write a `blocked` report naming the test and the design decision, with `artifact` `design` or `tasks`

#### Scenario: Gate red for an outside reason
- **GIVEN** the lint gate fails only on files outside the change
- **WHEN** the applier runs the gates of its last task
- **THEN** its rules tell it to stop with `blocked`, quoting the failure, instead of changing the lint configuration

#### Scenario: Rules of every harness
- **WHEN** `agk apply start` writes the rules of a claude, codex or pi applier
- **THEN** they hold the contradiction rule
