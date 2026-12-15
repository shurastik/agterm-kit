# worker-power Specification

## Purpose

Keeps the host awake for as long as an agk worker runs, so a long or overnight applier or reviewer
run is not stalled by macOS idle sleep, and lets the host sleep again once the worker is gone.

## Requirements
### Requirement: Interactive workers hold an idle-sleep assertion
On a host with `/usr/bin/caffeinate`, every worker companion agk starts (the interactive applier of `agk apply start` and the interactive reviewer of `agk review start`) SHALL run its harness under `/usr/bin/caffeinate -i`, so the host does not idle-sleep while the harness process lives.

#### Scenario: Applier companion
- **GIVEN** `/usr/bin/caffeinate` exists and the agent runs in agterm
- **WHEN** it runs `agk apply start add-auth`
- **THEN** the companion's command starts with `'/usr/bin/caffeinate' '-i'`, followed by the same command agk started before this change (the `env` prefix, then the harness argv)

#### Scenario: Reviewer companion
- **GIVEN** `/usr/bin/caffeinate` exists and the agent runs in agterm
- **WHEN** it runs `agk review start --base main` or `agk review start --change add-auth`
- **THEN** the companion's command starts with `'/usr/bin/caffeinate' '-i'`, followed by the same command agk started before this change

#### Scenario: Worker environment unchanged
- **GIVEN** a claude applier on provider `ollama`, whose command removes and sets variables through `env`
- **WHEN** its companion starts under `caffeinate -i`
- **THEN** the harness gets exactly the variables it got before this change: `env` still runs between `caffeinate` and the harness

### Requirement: Inline worker turns hold an idle-sleep assertion
On a host with `/usr/bin/caffeinate`, every harness process agk runs in the foreground (a headless applier turn of `agk apply start` or `agk apply send` outside agterm, an inline review turn of `agk review start` or `agk review send` outside agterm) SHALL run under `/usr/bin/caffeinate -i`, with the same arguments, working directory, environment, input and output as without it.

#### Scenario: Headless applier turn
- **GIVEN** `/usr/bin/caffeinate` exists and `AGTERM_ENABLED` is unset
- **WHEN** the agent runs `agk apply start add-auth`
- **THEN** agk runs `/usr/bin/caffeinate -i <harness> <args...>` for the round's turn, and the round's report, output and exit code are what they would be for `<harness> <args...>`

#### Scenario: Inline review turn
- **GIVEN** `/usr/bin/caffeinate` exists and `AGTERM_ENABLED` is unset
- **WHEN** the agent runs `agk review start --base main`
- **THEN** the review turn runs as `/usr/bin/caffeinate -i <harness> <args...>` and the round's result is what it would be without the prefix

#### Scenario: Failing turn keeps its exit status
- **GIVEN** an inline harness turn that exits with status 2
- **WHEN** it runs under `caffeinate -i`
- **THEN** agk sees the turn fail exactly as it does without the prefix

### Requirement: The assertion lasts only as long as the worker
The idle-sleep assertion SHALL belong to the worker's own process tree: it SHALL end when the harness exits, when the companion is closed (`agk apply close`, `agk review close`, `agk finish`, `agk-archive`, or by the user) and when an inline turn ends or is cancelled. agk SHALL NOT start any power assertion that outlives its worker, and SHALL NOT prevent display sleep.

#### Scenario: Companion closed
- **GIVEN** a reviewer companion running under `caffeinate -i`
- **WHEN** the agent runs `agk review close <dir>`
- **THEN** no assertion of that reviewer remains and the host can idle-sleep again, unless another worker still runs

#### Scenario: Cancelled inline turn
- **GIVEN** an inline review turn running under `caffeinate -i`
- **WHEN** the user interrupts agk
- **THEN** the turn's process group, `caffeinate` included, is stopped as before and no assertion remains

#### Scenario: Display may sleep
- **GIVEN** a worker running under `caffeinate -i`
- **WHEN** the display's idle timer expires
- **THEN** the display sleeps; only idle system sleep is prevented

#### Scenario: On battery
- **GIVEN** a laptop on battery with a worker running under `caffeinate -i`
- **WHEN** the system's idle timer expires
- **THEN** the laptop does not idle-sleep while the worker lives; closing the lid or a critically low battery still sleeps it

### Requirement: Hosts without caffeinate run workers unchanged
When `/usr/bin/caffeinate` does not exist or is not executable, agk SHALL start every worker exactly as before this change, with no prefix, no warning and no error.

#### Scenario: Linux inline review
- **GIVEN** a host without `/usr/bin/caffeinate` and `AGTERM_ENABLED` unset
- **WHEN** the agent runs `agk review start --base main`
- **THEN** the review turn runs as `<harness> <args...>` and the command exits as it did before this change
