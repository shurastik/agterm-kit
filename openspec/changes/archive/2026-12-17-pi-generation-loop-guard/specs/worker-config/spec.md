# Spec Delta

## ADDED Requirements

### Requirement: Generation timeout key
The applier SHALL have the key `generation_timeout`, a whole number of seconds, default 900, set in config files only: how long a pi applier's response may stream without starting a tool call before agk stops it. A harness or provider switch SHALL keep it, and it SHALL have no effect on a claude or codex applier. `agk config` SHALL show it with its source, and a run SHALL record the value it started with.

#### Scenario: Default
- **GIVEN** no `generation_timeout` is configured
- **WHEN** the user runs `agk config`
- **THEN** the applier shows `generation_timeout` 900 from the default

#### Scenario: Set in the project file
- **GIVEN** `.agk.toml` sets `[applier] generation_timeout = 600`
- **WHEN** a pi applier starts
- **THEN** its run records 600 and its extension stops a response that streamed 601 seconds without a tool call

#### Scenario: Kept across a provider switch
- **GIVEN** the user file sets `[applier] generation_timeout = 1200` and `harness = "claude"`
- **WHEN** the user runs `agk config --applier pi@ollama:m`
- **THEN** the applier is `pi` with `generation_timeout` 1200 from the user file

### Requirement: Generation timeout key validation
A `generation_timeout` that is not a positive whole number, or the key in `[reviewer]`, SHALL be refused, naming the file and the key.

#### Scenario: Wrong value
- **GIVEN** `.agk.toml` sets `[applier] generation_timeout = 0`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml` and `applier.generation_timeout`

#### Scenario: On the reviewer
- **GIVEN** `.agk.toml` sets `[reviewer] generation_timeout = 600`
- **WHEN** the user runs `agk config`
- **THEN** it exits 1 with an error naming `.agk.toml` and `reviewer.generation_timeout`
