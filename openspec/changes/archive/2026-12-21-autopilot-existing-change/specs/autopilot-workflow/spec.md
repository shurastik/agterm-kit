## ADDED Requirements

### Requirement: Active change as the argument
When the first word of the argument is the name of an active OpenSpec change, the skill SHALL run on that change: it SHALL NOT run `openspec-propose` or create another change, and it SHALL read the rest of the argument as the user's notes for the run. An argument whose first word names no active change SHALL be handled as an idea.

#### Scenario: Active change named
- **GIVEN** an active change `add-widget`
- **WHEN** the user invokes `/agk-autopilot add-widget`
- **THEN** no new change is created, the existing artifacts of `add-widget` are not rewritten, and the applier starts with `agk apply start add-widget`

### Requirement: Plan review skipped when already approved
For an active change named in the argument, the skill SHALL look up its latest plan review run in the repository's `.agk/reviews/`. It SHALL skip the plan review loop only when that run's last round approved with no findings, and the files that round reviewed (the change's files and the main spec of each capability it has a delta for) are exactly the current ones. In every other case it SHALL run the plan review loop from its first round on the existing change.

#### Scenario: Reviewed plan resumed
- **GIVEN** an active change `add-widget` whose latest plan review run's last round approved its current files
- **WHEN** the user invokes `/agk-autopilot add-widget`
- **THEN** no `agk review start --change` runs before the applier starts

#### Scenario: Plan edited after the approve
- **GIVEN** an active change `add-widget` whose latest plan review run recorded an approve, and a file of the change edited after it
- **WHEN** the user invokes `/agk-autopilot add-widget`
- **THEN** `agk review start --change add-widget --autopilot` runs before the applier starts

#### Scenario: Main spec changed after the approve
- **GIVEN** an active change `add-widget` with a delta for `widget`, whose latest plan review run recorded an approve, and `openspec/specs/widget/spec.md` edited after it with no file of the change edited
- **WHEN** the user invokes `/agk-autopilot add-widget`
- **THEN** `agk review start --change add-widget --autopilot` runs before the applier starts

#### Scenario: Approve recorded without the main specs
- **GIVEN** an active change `add-widget` with a delta for `widget`, whose latest plan review run recorded an approve for the change's files alone, and `openspec/specs/widget/spec.md` removed after it
- **WHEN** the user invokes `/agk-autopilot add-widget`
- **THEN** `agk review start --change add-widget --autopilot` runs before the applier starts

#### Scenario: Later round of the same run not approved
- **GIVEN** an active change `add-widget` whose latest plan review run approved its current files in round 1, and whose round 2 on the same files ended with findings
- **WHEN** the user invokes `/agk-autopilot add-widget`
- **THEN** `agk review start --change add-widget --autopilot` runs before the applier starts

#### Scenario: Change never reviewed
- **GIVEN** an active change `add-widget` with no plan review run
- **WHEN** the user invokes `/agk-autopilot add-widget`
- **THEN** `agk review start --change add-widget --autopilot` runs before the applier starts, and no other change is created

### Requirement: Plan checked in the copy the applier reads
For an active change named in the argument, the skill SHALL settle the worktree mode before the plan-review check. When the mode is worktree, the session is not in a linked worktree and the change's worktree `.worktrees/<change>` exists, the skill SHALL run the check, any plan review loop and every later step of the run from that worktree.

#### Scenario: Existing worktree with another plan
- **GIVEN** an active change `add-widget` whose plan review in the main checkout approved its files there, worktree mode on, and an existing `.worktrees/add-widget` whose `tasks.md` differs and has no plan review run
- **WHEN** the user invokes `/agk-autopilot add-widget` from the main checkout
- **THEN** `agk review start --change add-widget --autopilot` runs from `.worktrees/add-widget` before the applier starts

### Requirement: Base pulled before the plan check
When a run on an active change will create the change's worktree, the skill SHALL pull the base with `git pull --ff-only` before the plan-review check (when the base has an upstream) and SHALL start the applier with `--worktree --no-pull`, so neither the checked plan nor the chosen mode can change before the applier reads them. When that pull fails the skill SHALL stop with the error and start no worker.

#### Scenario: Upstream changed the approved plan
- **GIVEN** an active change `add-widget` committed on the base and approved by its latest plan review run, worktree mode on, no worktree of the change, and an upstream commit that edits its `tasks.md`
- **WHEN** the user invokes `/agk-autopilot add-widget`
- **THEN** the base is pulled first, `agk review start --change add-widget --autopilot` runs before the applier starts, and the applier starts with `--worktree --no-pull`

### Requirement: Skipped plan review reported
When the plan review was skipped, the final report SHALL say so in place of the plan review round count and SHALL name the plan review run whose approve the skill relied on.

#### Scenario: Report of a resumed plan
- **GIVEN** the plan review of an existing change was skipped
- **WHEN** the skill ends
- **THEN** the final report says that the plan review was skipped and names the run directory that approved the plan

### Requirement: Plan commit reported only when made
The skill SHALL count a plan commit of `agk apply start` only when the change's directory, in the checkout the start runs in, had uncommitted files right before the start and none right after it. Otherwise the final report SHALL say that `agk apply start` made no plan commit, and SHALL NOT name any commit of the base branch as the plan commit or suggest reverting one.

#### Scenario: Plan already committed
- **GIVEN** an approved existing change committed on the base branch, a later unrelated commit on that branch, and the applier started in a new worktree
- **WHEN** the skill ends
- **THEN** the final report says that no plan commit was made and does not name the later commit as the plan commit

#### Scenario: Existing worktree reused
- **GIVEN** the session runs in the change's linked worktree, the change's directory there holds an approved, uncommitted edit, and the base branch has a later unrelated commit
- **WHEN** the skill ends
- **THEN** the final report says that no plan commit was made and does not name the later commit as the plan commit

### Requirement: Plan reviewer opened for a blocked applier
When a planning-artifact edit must pass a plan review round and no plan reviewer of the run is open (the plan review was skipped, or the main checkout's reviewer was closed in worktree mode), the skill SHALL start one with `agk review start --change <change> --autopilot` from the checkout the applier works in, and SHALL send later planning edits of the run to that reviewer with `agk review send`.

#### Scenario: Blocked after a skipped plan review
- **GIVEN** the plan review of an existing change was skipped and the applier reports `blocked` with artifact `tasks`
- **WHEN** the skill handles it
- **THEN** `tasks.md` is edited, a decision is recorded, `agk review start --change <change> --autopilot` runs and its round approves, and after that `agk apply send` delivers the note

## MODIFIED Requirements

### Requirement: Change written without asking
When the argument is an idea, the skill SHALL write the change's artifacts with the project's `openspec-propose` workflow without asking the user anything. Where that workflow would ask (an ambiguity, the change name, a name that already exists), the model SHALL choose and record the choice as a decision. An argument naming an active change SHALL NOT go through this step.

#### Scenario: Ambiguous idea
- **GIVEN** an idea that leaves the output format open
- **WHEN** the user invokes `/agk-autopilot` with it
- **THEN** the change's artifacts are written without a question to the user, and `decisions.md` holds a `[scope]` entry naming the chosen format and why

#### Scenario: Name already taken
- **GIVEN** an active change whose name the idea would produce
- **WHEN** the skill creates the change
- **THEN** it creates the change under another, unused name, leaves the existing change untouched, and records the name as a decision

### Requirement: Explicit invocation
The `agk-autopilot` skill SHALL run only when invoked by name (`/agk-autopilot <idea>`, `/agk-autopilot <change>`, "agk autopilot"). A plain request to build or propose something SHALL NOT start an autopilot run.

#### Scenario: Plain build request
- **WHEN** the user asks the agent to implement a feature without naming `agk-autopilot`
- **THEN** the agent runs no `agk apply start` and no `agk review start` on its own initiative

### Requirement: Decision log
Every decision the model takes in place of the user SHALL be appended to `decisions.md` in the change's directory as an entry `D<n>` tagged `[scope]` or `[impl]`, with what was open, what was chosen and why. The file SHALL exist from the first plan review round on, also when it holds no entry. When the plan review is skipped, the skill SHALL create it and write the decisions taken so far only after `agk apply start`, in the checkout the applier works in.

#### Scenario: Entry format
- **WHEN** the model sets aside a review finding
- **THEN** `decisions.md` gains a numbered entry with the tag, the finding it concerns, the decision and the reason

#### Scenario: Log reviewed with the plan
- **WHEN** the first plan review round starts
- **THEN** `openspec/changes/<change>/decisions.md` exists and is part of the reviewed files

#### Scenario: Log follows the worktree
- **GIVEN** the applier runs in a change worktree
- **WHEN** a decision is taken after `agk apply start`
- **THEN** it is appended to `decisions.md` of the change inside that worktree

#### Scenario: Log after a skipped plan review
- **GIVEN** the plan review of an existing change was skipped and the skill chose the worktree mode with a decision
- **WHEN** the code review starts
- **THEN** that decision is in `decisions.md` of the change inside the worktree, the plan commit does not hold `decisions.md`, and the code review's diff includes it

### Requirement: Plan review without revdiff
The skill SHALL run the plan review loop of `agk-propose` (`agk review start --change`, fix, `agk review send`) until a round approves the current artifacts, unless the plan review is skipped for an existing change whose plan was already approved, and SHALL NOT launch revdiff at any point of the run.

#### Scenario: Plan approved
- **GIVEN** the plan review round approves the current artifacts
- **WHEN** the skill continues
- **THEN** it starts the applier with `agk apply start <change>` and never runs revdiff

### Requirement: Worktree mode decided by the model
With no mode named and the `worktree` setting false, in the main checkout, the skill SHALL choose without asking: a worktree when `git status` shows any change outside `openspec/changes/<change>/`, else the current checkout. It SHALL log an `[impl]` entry before the first plan round and pass the matching `--worktree` or `--no-worktree`. With the setting true it SHALL pass neither, except on a run that pulls the base first ("Base pulled before the plan check").

#### Scenario: Another change in the checkout
- **GIVEN** worktree mode is off, the idea names no mode, and the only change of the main checkout besides the run's own change is an untracked `openspec/changes/other-change/` from another run
- **WHEN** the skill runs for a new change
- **THEN** `decisions.md` has an `[impl]` entry choosing the worktree that names `openspec/changes/other-change/`, it exists before the first plan review round, and the applier starts with `agk apply start <change> --worktree --autopilot`

#### Scenario: Clean checkout
- **GIVEN** worktree mode is off, the idea names no mode, and the only uncommitted files of the main checkout are the run's own change
- **WHEN** the skill starts the applier
- **THEN** `decisions.md` has an `[impl]` entry choosing the current checkout, and the applier starts with `agk apply start <change> --no-worktree --autopilot`

#### Scenario: Worktree mode configured
- **GIVEN** the applier `worktree` setting resolves to true and the argument is an idea that names no mode
- **WHEN** the skill starts the applier
- **THEN** `decisions.md` has no entry about the mode, and `agk apply start` runs without `--worktree` or `--no-worktree`
