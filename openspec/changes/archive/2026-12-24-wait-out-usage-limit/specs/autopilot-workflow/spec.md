# Spec Delta

## MODIFIED Requirements

### Requirement: Human-only stops
The skill SHALL turn to the user only when a worker needs a human (`needs-human`, a `started: false` start or send), when a companion was closed (`cancelled`), or on a round limit. On `needs-human` it SHALL tell the user and wait again; on `cancelled` it SHALL stop with the report. Waiting again SHALL mean starting the same wait command in the background before the skill ends its turn, every time, however often the same `needs-human` came back: the skill SHALL NOT end a turn on `needs-human` without a wait in flight, and SHALL NOT decide that waiting is pointless. A wait that returns `running` (a timeout, `reason` `background`, `retry` or `limit`) SHALL also be started again without asking. After `limit` the skill SHALL give the next wait a timeout that ends after `resets_at`.

#### Scenario: Permission prompt in a companion
- **GIVEN** `agk apply wait` returns `needs-human` with reason `permission`
- **WHEN** the skill handles it
- **THEN** it tells the user to answer in the applier companion and runs the wait again in the background before ending its turn, without answering the prompt itself

#### Scenario: Same needs-human again
- **GIVEN** `agk apply wait` returned `needs-human` with reason `permission`, the skill waited again, and the wait returned `needs-human` with reason `permission` again
- **WHEN** the skill handles the second outcome
- **THEN** it tells the user again and starts the wait once more in the background before ending its turn

#### Scenario: Round ends while the user is away
- **GIVEN** the skill waits again after a `needs-human` and the user answers the prompt in the companion without writing to the main session
- **WHEN** the applier then writes its report
- **THEN** the wait in flight returns the report's outcome and the skill goes on with the run without a message from the user

#### Scenario: Retry pause past the timeout
- **GIVEN** `agk apply wait` returns `running` with reason `retry`
- **WHEN** the skill handles it
- **THEN** it starts the wait again without turning to the user

#### Scenario: Worker stopped by a usage limit
- **GIVEN** `agk review wait` returns `running` with reason `limit` and `resets_at` three hours ahead
- **WHEN** the skill handles it
- **THEN** it starts the wait again in the background with a timeout of more than three hours, without turning to the user

#### Scenario: Companion closed
- **GIVEN** `agk review wait` returns `cancelled`
- **WHEN** the skill handles it
- **THEN** it stops, starts no new reviewer, and reports the run so far
