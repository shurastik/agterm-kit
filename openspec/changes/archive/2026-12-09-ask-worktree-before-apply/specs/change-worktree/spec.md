## ADDED Requirements

### Requirement: Mode named in the request
When the user's request to start the applier names the mode (a worktree, or the current checkout), the `agk-apply` skill SHALL run `agk apply start <change>` with the matching `--worktree` or `--no-worktree`, whatever the applier `worktree` setting, and SHALL ask nothing about the mode.

#### Scenario: Worktree named with the mode off
- **GIVEN** the applier `worktree` setting resolves to false
- **WHEN** the user asks to start the applier for `add-auth` in a worktree
- **THEN** the agent asks nothing about the mode and runs `agk apply start add-auth --worktree`

#### Scenario: Current checkout named with the mode on
- **GIVEN** the applier `worktree` setting resolves to true
- **WHEN** the user asks to start the applier for `add-auth` in the current checkout
- **THEN** the agent asks nothing about the mode and runs `agk apply start add-auth --no-worktree`

### Requirement: Mode asked before an apply start without worktree mode
Before `agk apply start <change>`, the `agk-apply` skill SHALL ask the user whether the applier runs in a worktree or in the current checkout when the request did not name the mode, the resolved applier `worktree` setting (from `agk config`) is false, and the session's working directory is the main checkout. It SHALL then run `agk apply start <change> --worktree` or `--no-worktree` as answered.

#### Scenario: Worktree chosen
- **GIVEN** the applier `worktree` setting resolves to false and the session is in the main checkout
- **WHEN** the agent follows the `agk-apply` skill for `add-auth` and the user picks the worktree
- **THEN** the agent runs `agk apply start add-auth --worktree` and no start without that flag

#### Scenario: Current checkout chosen
- **GIVEN** the applier `worktree` setting resolves to false and the session is in the main checkout
- **WHEN** the user picks the current checkout
- **THEN** the agent runs `agk apply start add-auth --no-worktree`

#### Scenario: Mode configured
- **GIVEN** the applier `worktree` setting resolves to true and the request names no mode
- **WHEN** the agent follows the `agk-apply` skill
- **THEN** it asks nothing about the mode and runs `agk apply start add-auth` without `--worktree` or `--no-worktree`

#### Scenario: Linked worktree
- **GIVEN** the session's working directory is inside a linked worktree
- **WHEN** the agent follows the `agk-apply` skill
- **THEN** it asks nothing about the mode

### Requirement: Form of the mode question
The question SHALL offer exactly two answers, a worktree and the current checkout, and SHALL say that a worktree pulls the base branch and commits the change's artifacts on it. The recommended answer SHALL come first: the worktree when `git status` of the checkout shows changes outside `openspec/changes/<change>/`, naming up to five such paths, otherwise the current checkout. Where the harness has no structured question tool, the skill SHALL ask in chat and end its turn without starting.

#### Scenario: Foreign changes in the checkout
- **GIVEN** the main checkout has an uncommitted `README.md` and an untracked `openspec/changes/other-change/`
- **WHEN** the skill asks the mode question for `add-auth`
- **THEN** the worktree answer comes first, is marked recommended and the question names `README.md` and `openspec/changes/other-change/`

#### Scenario: Only the change itself is uncommitted
- **GIVEN** the only uncommitted files of the main checkout are under `openspec/changes/add-auth/`
- **WHEN** the skill asks the mode question for `add-auth`
- **THEN** the current checkout answer comes first and is marked recommended

#### Scenario: No structured question tool
- **GIVEN** a main session without a structured question tool, such as Codex
- **WHEN** the skill needs the mode
- **THEN** it asks the question in chat and ends its turn without running `agk apply start`
