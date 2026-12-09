## ADDED Requirements

### Requirement: Worktree mode named in the idea
When the user's idea names the mode (a worktree, or the current checkout), the skill SHALL pass the matching `--worktree` or `--no-worktree` to `agk apply start`, whatever the applier `worktree` setting and the state of the checkout, and SHALL record no decision about the mode.

#### Scenario: Worktree named on a clean checkout
- **GIVEN** worktree mode is off, the only uncommitted files of the main checkout are the run's own change, and the idea says to implement in a worktree
- **WHEN** the skill starts the applier
- **THEN** it runs `agk apply start <change> --worktree --autopilot`, and `decisions.md` has no entry about the mode

#### Scenario: Current checkout named with worktree mode configured
- **GIVEN** the applier `worktree` setting resolves to true and the idea says to implement in the current checkout
- **WHEN** the skill starts the applier
- **THEN** it runs `agk apply start <change> --no-worktree --autopilot`, and `decisions.md` has no entry about the mode

### Requirement: Worktree mode decided by the model
With no mode in the idea, the applier `worktree` setting false and the run in the main checkout, the skill SHALL choose without asking: a worktree when `git status` shows any change outside `openspec/changes/<change>/`, else the current checkout. It SHALL decide in step 1, log an `[impl]` entry before the first plan round, and pass the matching `--worktree` or `--no-worktree` to `agk apply start`.

#### Scenario: Another change in the checkout
- **GIVEN** worktree mode is off, the idea names no mode, and the only change of the main checkout besides the run's own change is an untracked `openspec/changes/other-change/` from another run
- **WHEN** the skill runs for a new change
- **THEN** `decisions.md` has an `[impl]` entry choosing the worktree that names `openspec/changes/other-change/`, it exists before the first plan review round, and the applier starts with `agk apply start <change> --worktree --autopilot`

#### Scenario: Clean checkout
- **GIVEN** worktree mode is off, the idea names no mode, and the only uncommitted files of the main checkout are the run's own change
- **WHEN** the skill starts the applier
- **THEN** `decisions.md` has an `[impl]` entry choosing the current checkout, and the applier starts with `agk apply start <change> --no-worktree --autopilot`

#### Scenario: Worktree mode configured
- **GIVEN** the applier `worktree` setting resolves to true and the idea names no mode
- **WHEN** the skill starts the applier
- **THEN** `decisions.md` has no entry about the mode, and `agk apply start` runs without `--worktree` or `--no-worktree`
