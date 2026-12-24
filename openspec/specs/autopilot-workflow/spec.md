# autopilot-workflow Specification

## Purpose
The `agk-autopilot` agent skill: an unattended run of the agk workflow from an idea to an
implemented, reviewed and verified OpenSpec change, in which the model decides every point the
other skills would ask the user about, records each decision, and stops before archiving.

## Requirements

### Requirement: Explicit invocation
The `agk-autopilot` skill SHALL run only when invoked by name (`/agk-autopilot <idea>`, `/agk-autopilot <change>`, "agk autopilot"). A plain request to build or propose something SHALL NOT start an autopilot run.

#### Scenario: Plain build request
- **WHEN** the user asks the agent to implement a feature without naming `agk-autopilot`
- **THEN** the agent runs no `agk apply start` and no `agk review start` on its own initiative

### Requirement: Preconditions
Before writing anything the skill SHALL check that the project has the `openspec-propose` and `openspec-verify-change` skills and that `agk` is on `PATH`, and SHALL stop with setup advice when one is missing.

#### Scenario: Project without OpenSpec skills
- **GIVEN** a repository with no `openspec-propose` skill
- **WHEN** the user invokes `/agk-autopilot add a widget`
- **THEN** the agent tells the user to run `openspec init` or `openspec update`, creates no change and runs no `agk` command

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

### Requirement: Disputed findings decided by the model
A plan or code review finding the model disagrees with, and a `needs-attention` verdict without findings, SHALL be decided by the model instead of the user: it either acts on it or sets it aside, records a decision, and names that decision in the note of the next review round.

#### Scenario: Disputed plan finding
- **GIVEN** a plan review finding that contradicts the idea
- **WHEN** the skill handles the round
- **THEN** it asks the user nothing, appends a decision to `decisions.md`, and runs `agk review send` with a note naming that decision

### Requirement: Implementation with the applier
After the plan passes, the skill SHALL implement the change with `agk apply start <change>` and wait for its report. After each `done` report it SHALL review the diff with `agk review start --base <base> --for <change>` (re-reviews with `agk review send`), hand the findings it accepts to the applier with `agk apply send`, and repeat until a code review round approves.

#### Scenario: Findings go to the applier
- **GIVEN** a code review round with a finding the model accepts
- **WHEN** the skill handles it
- **THEN** it sends the finding with `agk apply send`, waits for the applier's next report, and then runs `agk review send` on the same reviewer

### Requirement: Applier blocked
When the applier reports `blocked`, the skill SHALL resolve it itself. It SHALL edit the named artifact (or decide a `finding`), record a decision, have every planning-artifact edit pass a plan review round, and only then send the applier a note to continue. A `blocked` outcome with `reason` `generation-loop` or `compaction-loop` names no artifact. For such an outcome the skill SHALL read the `problem` (the quoted end of the response, or the compaction rule), decide what the applier was stuck on and resolve it the same way, editing an artifact only when its decision changes one. When the outcome has `fresh` `true`, the skill SHALL deliver the note with `agk apply send --fresh` instead of `agk apply send`, without asking the user. The note SHALL say what the applier was stuck on and how to proceed.

#### Scenario: Blocked on tasks
- **GIVEN** the applier reports `blocked` with artifact `tasks`
- **WHEN** the skill handles it
- **THEN** `tasks.md` is edited, a decision is recorded, a plan review round approves the edited plan, and after that `agk apply send` delivers the note

#### Scenario: Stopped in a generation loop
- **GIVEN** `agk apply wait` prints `blocked` with `reason` `generation-loop` and a `problem` quoting reasoning about whether to change a lint configuration outside the change
- **WHEN** the skill handles it
- **THEN** it records a decision on that question, the decision passes a plan review round, and `agk apply send` delivers a note naming it

#### Scenario: Loop outcome asks for a fresh session
- **GIVEN** `agk apply wait` prints `blocked` with `reason` `compaction-loop` and `fresh` `true`
- **WHEN** the skill handles it
- **THEN** it records a decision on how the applier should proceed, the decision passes a plan review round, and `agk apply send --fresh` delivers a note naming it, without turning to the user

### Requirement: Verify gate
After the code review approves, the skill SHALL run `openspec-verify-change`. CRITICAL issues SHALL go to the applier, then through a code review round and verify again. A WARNING SHALL be fixed the same way or set aside with a recorded decision. The run SHALL finish only when the last code review round approved and the verify after it reported 0 CRITICAL, both on the current files.

#### Scenario: Code changed during verify
- **GIVEN** the code review approved and a file changes while verify runs
- **WHEN** verify reports 0 CRITICAL
- **THEN** `agk review fresh <dir>` reports `fresh: false`, and a code review round and verify run again before the final report

#### Scenario: Verify CRITICAL
- **GIVEN** verify reports one CRITICAL issue
- **WHEN** the skill handles it
- **THEN** the issue goes to the applier with `agk apply send`, a code review round runs on the fix, and verify runs again

#### Scenario: Decision written after verify
- **GIVEN** verify reports only a WARNING the model sets aside
- **WHEN** the skill records the decision in `decisions.md`
- **THEN** a code review round and verify run again before the final report

### Requirement: Round limits
The skill SHALL run at most 5 rounds in one plan reviewer and at most 5 rounds in one code reviewer. When a round would exceed its limit, the run SHALL stop with the report of what was done and the open findings, and ask the user how to go on.

#### Scenario: Code review does not converge
- **GIVEN** the code reviewer's round 5 still has findings
- **WHEN** the skill handles the round
- **THEN** it runs no sixth round, stops, and reports the open findings and the decisions so far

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

### Requirement: Final report and stop before archive
At the end of a run, finished or stopped, the skill SHALL report in chat: the change, the `[scope]` decisions first, then the `[impl]` decisions, the plan and code review round counts, the verify result and the worktree path when there is one. A finished run SHALL name `/agk-archive <change>` as the only next step. The skill SHALL NOT archive, run `git commit`, push or run `agk finish`; the plan commit `agk apply start` makes in worktree mode is the only commit of a run.

#### Scenario: Finished run
- **GIVEN** the last code review approved and verify after it reported 0 CRITICAL
- **WHEN** the skill ends
- **THEN** the report lists the decisions grouped `[scope]` before `[impl]`, names `/agk-archive <change>`, and no archive, `git commit`, push or `agk finish` ran

#### Scenario: Plan commit in worktree mode
- **GIVEN** worktree mode is configured
- **WHEN** the skill runs `agk apply start <change>`
- **THEN** the plan commit agk makes there (the change directory with `decisions.md`) is the run's only commit, and the final report names it

### Requirement: Eval suite
The repository SHALL hold eval cases for `agk-autopilot` runnable with `claude plugin eval`, with at least one case per scenario of this capability, run against stand-ins for `agk` that record their arguments, never a real applier, reviewer or agterm.

#### Scenario: Suite covers the skill
- **WHEN** `scripts/eval-skills.sh` runs
- **THEN** it includes the `agk-autopilot` cases, and each scenario of this capability maps to at least one case in `evals/README.md`

### Requirement: Autopilot mark
After its preconditions passed and before it writes anything, the skill SHALL run `agk autopilot on`. It SHALL run `agk autopilot on` again right after every verify run. It SHALL pass `--autopilot` to every `agk apply start` and `agk review start` it runs. On every exit, finished or stopped, it SHALL run `agk autopilot off` before its final report. A `needs-human` it waits on again is not an exit and SHALL NOT turn the mark off. A failed `on` or `off` SHALL NOT stop the run.

#### Scenario: Mark on from the start
- **WHEN** the user invokes `/agk-autopilot add a widget` in a project that passes the preconditions
- **THEN** `agk autopilot on` runs before the change is written, and every `agk apply start` and `agk review start` of the run carries `--autopilot`

#### Scenario: Mark renewed after verify
- **GIVEN** the code review approved
- **WHEN** the skill has run `openspec-verify-change`
- **THEN** `agk autopilot on` runs before the next `agk` command or the end of the run

#### Scenario: Mark off on a finished run
- **GIVEN** the last code review approved and verify after it reported 0 CRITICAL
- **WHEN** the skill ends
- **THEN** `agk autopilot off` runs after the last `agk` command of the run and before the final report

#### Scenario: Mark off on a stop
- **GIVEN** `agk review wait` returns `cancelled`
- **WHEN** the skill stops
- **THEN** `agk autopilot off` runs before the report

#### Scenario: Needs-human keeps the mark
- **GIVEN** `agk apply wait` returns `needs-human` with reason `permission`
- **WHEN** the skill tells the user and runs the wait again
- **THEN** no `agk autopilot off` runs in between

#### Scenario: No mark without the preconditions
- **GIVEN** a repository with no `openspec-propose` skill
- **WHEN** the user invokes `/agk-autopilot add a widget`
- **THEN** no `agk autopilot on` runs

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
