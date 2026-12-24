# review-companion Specification

## Purpose
Runs a codex code review of a git diff as a visible agterm companion session under the agent's session, producing a validated structured findings file and signalling progress and completion through agterm status so the agent can wait for it.

## Requirements

### Requirement: Review scope from git
`agk review start` without `--change` (a diff review) SHALL review the changes between the merge base of `--base` (default `main`) and the working tree: committed changes, staged and unstaged tracked changes, and untracked files that are not ignored.

#### Scenario: Branch commits plus uncommitted edits
- **GIVEN** a branch with commits on top of `main`, one modified tracked file and one new untracked file
- **WHEN** the user runs `agk review start --base main`
- **THEN** the review prompt contains the committed diff, the uncommitted modification and the untracked file's content

#### Scenario: Ignored files are excluded
- **GIVEN** an untracked file matched by `.gitignore`
- **WHEN** a review is started
- **THEN** that file does not appear in the review prompt

### Requirement: Nothing to review
`agk review start` SHALL exit non-zero with the message `nothing to review` and SHALL NOT create a companion or run codex when the review scope is empty.

#### Scenario: Clean tree on base
- **GIVEN** a repository with no changes relative to the merge base and no untracked files
- **WHEN** the user runs `agk review start`
- **THEN** the command exits with a non-zero status, prints `nothing to review` to stderr, and no companion session appears

### Requirement: Run directory
Each review SHALL get a run directory `.agk/reviews/<timestamp>/` under the repository root. It holds:
- the resolved reviewer configuration;
- the review target (the base of a diff review, or the change of a plan review);
- whether the reviewer runs interactively;
- the current round;
- the reviewer session id once known;
- in agterm, the companion id (`companion`), the review output schema (`schema.json`) and the reviewer's output directory `out/`.

Each round k SHALL get `rounds/<k>/` with `prompt.md`, `result.json` (`completed` or `blocked`) and, on success, `review.json`. An inline round SHALL also get `reviewer.log`.

#### Scenario: Run directory contents after a successful review
- **WHEN** round 1 of a review finishes successfully
- **THEN** its run directory has `rounds/1/` containing `prompt.md`, `review.json` and `result.json` with status `completed`, plus `reviewer.log` when the review ran inline

#### Scenario: Outcome survives a lost status update
- **GIVEN** the final info line update to agterm fails
- **WHEN** the round's outcome is recorded
- **THEN** the update is retried, and the round's `result.json` records the outcome regardless

#### Scenario: Two reviews do not collide
- **WHEN** two reviews are started one after another in the same repository
- **THEN** each has its own run directory and neither overwrites the other's files

#### Scenario: Companion id is recorded
- **GIVEN** the agent runs inside agterm
- **WHEN** `agk review start` creates companion C for a review
- **THEN** the run directory contains a `companion` file holding C before `agk review start` prints its JSON object

#### Scenario: No companion id outside agterm
- **GIVEN** `AGTERM_ENABLED` is unset
- **WHEN** a review runs inline
- **THEN** the run directory has no `companion` file and records that the reviewer does not run interactively

#### Scenario: Target of each kind is recorded
- **WHEN** a diff review with `--base main` and a plan review with `--change add-x` are started
- **THEN** the first run records base `main` and no change, the second records change `add-x` and no base

#### Scenario: Run directory from before plan reviews
- **GIVEN** a run directory whose recorded state has a base and no change field
- **WHEN** the agent runs `agk review send` or `agk review wait` on it
- **THEN** it is treated as a diff review against that base

### Requirement: Companion session inside agterm
When `AGTERM_ENABLED` and `AGTERM_SESSION_ID` are set, `agk review start` SHALL create a terminal companion of the current session, named after round 1. The companion SHALL be named:
- `<change> · <harness>-plan r1` for a plan review of `<change>`;
- `<change> · <harness>-review r1` for a diff review started with `--for <change>`;
- `<harness>-review r1` for a diff review without `--for`.

A run started with `--autopilot` SHALL prefix that name with `🤖 ` (see the `autopilot-marker` capability). The companion is created in the background without changing the selected session. It SHALL run the reviewer harness interactively, and round 1 SHALL be started by a single line telling the reviewer to read `rounds/1/prompt.md`. The command SHALL print one JSON object `{"companion": "<id>", "dir": "<run dir>", "started": <bool>}` on stdout and exit 0 without waiting for the review.

#### Scenario: Companion appears under the agent session
- **GIVEN** the agent runs inside agterm session S and the reviewer resolves to `codex`
- **WHEN** it runs `agk review start --base main`
- **THEN** a session named `codex-review r1` appears as a companion under S, S stays selected, the companion runs an interactive codex session whose first prompt points at `rounds/1/prompt.md`, and stdout is a JSON object with the companion id, the absolute run directory and `started`

#### Scenario: Diff review of a change
- **GIVEN** the agent runs inside agterm session S and the reviewer resolves to `codex`
- **WHEN** it runs `agk review start --base main --for add-auth`
- **THEN** the companion under S is named `add-auth · codex-review r1`

#### Scenario: Plan review of a change
- **GIVEN** the agent runs inside agterm session S and the reviewer resolves to `claude`
- **WHEN** it runs `agk review start --change add-auth`
- **THEN** the companion under S is named `add-auth · claude-plan r1`

#### Scenario: Autopilot diff review
- **GIVEN** the agent runs inside agterm session S and the reviewer resolves to `codex`
- **WHEN** it runs `agk review start --base main --for add-auth --autopilot`
- **THEN** the companion under S is named `🤖 add-auth · codex-review r1`

#### Scenario: No run number in the name
- **GIVEN** a repository with seven earlier run directories under `.agk/reviews/`
- **WHEN** a codex review is started with `agk review start --base main`
- **THEN** the companion is named `codex-review r1`, with no `#8` or other run number

#### Scenario: Agent session keeps its name
- **GIVEN** the agent runs in agterm session S
- **WHEN** it runs `agk review start --change add-auth`
- **THEN** agk renames no session: S keeps its name

#### Scenario: Companion stays visible after the review
- **WHEN** a round in the companion finishes, successfully or not
- **THEN** the companion session stays open showing the reviewer's session until `agk review close`, the user dismisses it, or its parent closes

#### Scenario: Companion id cannot be recorded
- **GIVEN** the `companion` file cannot be written to the run directory
- **WHEN** `agk review start` has created the companion
- **THEN** the command closes that companion, prints an error to stderr and exits non-zero

### Requirement: Progress and outcome status
Inside agterm, the companion's agent status SHALL come only from the reviewer harness's turns: `active` while a turn runs, `completed` or `idle` when it ends, `blocked` while the reviewer waits for a permission answer. agk SHALL NOT set it. agk SHALL set the info line instead:
- `<harness> r<k>: reviewing` when it starts or sends round k;
- a line counting findings by severity when `agk review wait` records a completed round;
- a line stating the failure reason when it records a failed round.

#### Scenario: Findings reported
- **WHEN** `agk review wait` records round 1 of a codex review with 3 findings, one of them `high`
- **THEN** the companion's info line reads `codex r1: 3 findings (1 high)` and its agent status is whatever the reviewer's turn reports

#### Scenario: Clean review
- **WHEN** `agk review wait` records round 2 of a codex review with verdict `approve` and no findings
- **THEN** the companion's info line reads `codex r2: approve, no findings`

#### Scenario: Codex fails
- **WHEN** `agk review wait` records round 1 of a codex review as failed with reason `invalid review output`
- **THEN** the companion's info line names the failure, its agent status is not set to `blocked` by agk, no `review.json` is written for the round, and the reviewer session stays open for the next round

#### Scenario: Agent waits for the outcome
- **GIVEN** a review started with `agk review start` in agterm
- **WHEN** the agent runs `agk review wait <dir>`
- **THEN** the wait returns once round 1 has an outcome or the reviewer needs the user, with the matching status

#### Scenario: Round in progress
- **WHEN** `agk review send` starts round 2 of a claude review
- **THEN** the companion's info line reads `claude r2: reviewing`

### Requirement: Timestamped review log
The inline review SHALL print a header line with the round, start date and time and run directory. It SHALL show the reviewer's progress as readable lines. Every output line, in the terminal and in the round's `reviewer.log`, SHALL carry the local date and time prefix `[YYYY-MM-DD HH:MM:SS]`. Inside agterm the companion SHALL show the harness's own interface instead.

#### Scenario: Log lines carry date and time
- **GIVEN** `AGTERM_ENABLED` is unset
- **WHEN** the reviewer reports `thinking` and then `done` during round 1 of a review started at 2026-11-05 17:53:55
- **THEN** the first line reads `[2026-11-05 17:53:55] agk: review round 1 started, run dir <dir>` and the progress is shown as `[<date> <time>] thinking` and `[<date> <time>] done`, both on screen and in `rounds/1/reviewer.log`

#### Scenario: Harness interface inside agterm
- **GIVEN** the agent runs inside agterm
- **WHEN** round 1 runs in the companion
- **THEN** the companion shows the reviewer harness's interactive interface, not an agk log, and `rounds/1/` has no `reviewer.log`

### Requirement: Untrusted output cannot drive the terminal
Reviewer output that agk prints, to the inline review's terminal or to `reviewer.log`, SHALL carry terminal control characters and bidi overrides only as visible `\uXXXX` escapes (or `\xNN` for invalid bytes), including sequences split across output chunks. Inside agterm, what agk puts into status lines and its own stdout SHALL be limited to fixed strings, counts and paths.

#### Scenario: Escape sequence from a reviewed file
- **GIVEN** a review running outside agterm and an untracked file containing an OSC 52 clipboard sequence and a screen-clear sequence
- **WHEN** the reviewer echoes it while reviewing
- **THEN** the terminal and `reviewer.log` show the sequence as visible escapes and contain no raw ESC or BEL byte

#### Scenario: Finding text stays out of status lines
- **GIVEN** a finding whose title contains an escape sequence
- **WHEN** `agk review wait` records the round
- **THEN** the companion's info line and the wait's stdout carry only counts, the verdict and fixed strings, never the finding's text

### Requirement: Findings validation
The review SHALL accept reviewer output only if it is a JSON object matching the review output schema, and SHALL NOT write `review.json` otherwise. An inline round with invalid output fails at once. Inside agterm, `agk review wait` SHALL handle invalid output only once the reviewer's turn is over. It then types a fix-up instruction into the session, at most twice per round, and on the third invalid output SHALL fail the round.

#### Scenario: Malformed codex output
- **GIVEN** a review running outside agterm
- **WHEN** reviewer output is not valid JSON, or a finding has a severity outside `critical|high|medium|low` or a missing required field
- **THEN** the round is reported as failed with reason `invalid review output` and the raw output is kept in the round directory for inspection

#### Scenario: Invalid output file gets a fix-up
- **GIVEN** the reviewer of run D wrote `out/1.json` with an unknown severity and its turn is over
- **WHEN** `agk review wait D` sees it
- **THEN** it writes the validation error to a fix-up prompt in `rounds/1/` and types one line pointing at that prompt into the session, records no outcome, and keeps waiting

#### Scenario: Output still invalid after two fix-ups
- **GIVEN** the reviewer's output for round 1 was invalid at the end of three turns
- **WHEN** `agk review wait` sees the third invalid output
- **THEN** round 1 is recorded as `blocked` with reason `invalid review output`, the raw output is copied into `rounds/1/` and no further fix-up is typed

#### Scenario: Half-written output mid-turn
- **GIVEN** `out/1.json` is not yet valid JSON while the reviewer's turn still runs
- **WHEN** `agk review wait` checks it
- **THEN** it types nothing and keeps waiting for the turn to end

#### Scenario: Fix-up start not confirmed
- **GIVEN** `agk review wait D` typed fix-up 1 for round 1, the reviewer never reported `active` afterwards, and `out/1.json` and the `completed` status are unchanged from before the fix-up
- **WHEN** the agent runs `agk review wait D` again
- **THEN** it types no second fix-up and records no outcome; it waits for the agent status `active` and reports `running` when the timeout passes first

#### Scenario: Half-rewritten output after an unconfirmed fix-up
- **GIVEN** fix-up 1 of round 1 was typed without `active` being seen, and `out/1.json` changed but is not valid JSON while the status still reads the old `completed`
- **WHEN** `agk review wait D` checks it
- **THEN** it types no second fix-up and does not fail the round; once `out/1.json` becomes valid it records round 1 as `completed`

#### Scenario: Permission prompt during an unconfirmed fix-up
- **GIVEN** fix-up 1 of round 1 was typed without `active` being seen, `out/1.json` is unchanged and the status is `blocked`
- **WHEN** `agk review wait D` checks it
- **THEN** it prints `status` `needs-human` with `reason` `permission` at once, types nothing and writes no `result.json`

#### Scenario: Invalid output outlasts the timeout
- **GIVEN** `out/1.json` stays invalid JSON and the reviewer's turn keeps running
- **WHEN** the agent runs `agk review wait D --timeout 60`
- **THEN** after about 60 seconds it prints `{"status":"running","round":1}` and exits 0

### Requirement: Inline fallback outside agterm
When `AGTERM_ENABLED` is not set, `agk review start` SHALL run the review in the current process without creating a companion or calling agterm, and SHALL print `{"companion": null, "dir": "<run dir>"}` after it finishes, exiting 0 on success and non-zero on failure.

#### Scenario: Review outside agterm
- **GIVEN** `AGTERM_ENABLED` is unset
- **WHEN** the user runs `agk review start`
- **THEN** no agtermctl command is executed, the review runs to completion in the foreground, and stdout ends with the JSON object whose `companion` is `null`

### Requirement: Wait for the review outcome
`agk review wait <run-dir> [--timeout SECONDS]` SHALL block until the current round has an outcome, the reviewer needs the user, or the timeout passes (default 1800 seconds). It SHALL then print one JSON object on stdout with `round` and a `status` of `completed`, `blocked`, `needs-human`, `cancelled` or `running`, and exit 0. When the round's `result.json` exists, the object SHALL carry its fields and that file SHALL decide the outcome. Inside agterm, a valid reviewer output file SHALL complete the round even while the reviewer's turn still runs.

#### Scenario: Completed review with findings
- **GIVEN** the reviewer of run dir D wrote a valid `out/1.json` with 3 findings and verdict `needs-attention`
- **WHEN** the agent runs `agk review wait D`
- **THEN** `rounds/1/review.json` and `rounds/1/result.json` are written, stdout is `{"status":"completed","round":1,"findings":3,"verdict":"needs-attention"}`, the exit code is 0 and the companion stays open

#### Scenario: Failed review
- **GIVEN** round 1 of run dir D was recorded as failed with reason `invalid review output`
- **WHEN** the agent runs `agk review wait D`
- **THEN** stdout is a JSON object with `status` `blocked`, `round` 1 and `reason` `invalid review output`, and the exit code is 0

#### Scenario: Failure before the outcome could be recorded
- **GIVEN** the companion of D reports `blocked` and the current round has no `result.json` and no output file
- **WHEN** the agent runs `agk review wait D`
- **THEN** stdout is `{"status":"needs-human","round":1,"reason":"permission"}`, the exit code is 0 and no `result.json` is written

#### Scenario: Invalid arguments
- **WHEN** the agent runs `agk review wait` with a path that is not a `.agk/reviews/<run>` directory, or with a `--timeout` that is not a positive integer
- **THEN** the command prints an error to stderr, stdout is empty, the exit code is 1 and no agterm command is executed

### Requirement: Failed review keeps its companion
When the outcome is `blocked`, `agk review wait` SHALL leave the companion open so the failure output stays visible.

#### Scenario: Blocked companion stays
- **GIVEN** companion C of run dir D reaches `blocked`
- **WHEN** the agent runs `agk review wait D`
- **THEN** C is still open after the command exits

### Requirement: Companion gone or wait timed out
When the companion leaves agterm or the timeout passes before the current round has an outcome, `agk review wait` SHALL report `cancelled` or `running` respectively; when the round's `result.json` exists at that point, its outcome SHALL be reported instead. `agk review wait` SHALL NOT close the companion.

#### Scenario: User closed the companion mid-review
- **GIVEN** the user closes companion C while round 1 of D is running and has no `result.json`
- **WHEN** `agk review wait D` is waiting
- **THEN** it prints `{"status":"cancelled","round":1}` and exits 0

#### Scenario: Timeout while the review still runs
- **GIVEN** round 1 of D runs longer than the timeout and has no `result.json`
- **WHEN** the agent runs `agk review wait D --timeout 60`
- **THEN** after about 60 seconds it prints `{"status":"running","round":1}`, exits 0 and C is still open

#### Scenario: Outcome recorded but status lost
- **GIVEN** round 1 of D has `result.json` with status `completed` but the companion's final agterm status was never set
- **WHEN** the wait times out
- **THEN** the command prints the `completed` outcome

#### Scenario: User closed a finished companion
- **GIVEN** round 1 of D has `result.json` with status `completed` and the user already closed companion C
- **WHEN** the agent runs `agk review wait D`
- **THEN** the command prints the `completed` outcome, exits 0 and stderr carries no warning

### Requirement: Outcome of an inline review
When the run directory records no companion, `agk review wait` SHALL read the outcome from the current round's `result.json` without calling agterm, and SHALL exit 1 with an error when that file is missing.

#### Scenario: Review that ran outside agterm
- **GIVEN** run dir D of an inline review whose round 1 `result.json` has status `completed`
- **WHEN** the agent runs `agk review wait D`
- **THEN** stdout carries the `completed` outcome, the exit code is 0 and no agtermctl command is executed

#### Scenario: Inline review without an outcome
- **GIVEN** run dir D with no `companion` file and no `result.json` for its current round
- **WHEN** the agent runs `agk review wait D`
- **THEN** the command prints an error to stderr and exits 1

### Requirement: Read-only reviewer with structured output
The reviewer SHALL be unable to modify the repository, enforced by its harness, not only by its prompt:
- **inline, outside agterm:** `codex exec` with a read-only sandbox, or claude in print mode, both constrained to the bundled review output schema;
- **interactive, in agterm:** codex in a sandbox whose only writable root is the run's `out/` directory, or claude in restricted mode allowed only reading, search, read-only git and writing under `out/`.

#### Scenario: Codex reviewer cannot modify the repository
- **GIVEN** the agent runs inside agterm and the reviewer resolves to `codex`
- **WHEN** the reviewer tries to write a file in the repository or under `.git`
- **THEN** the sandbox denies it; codex runs with `--sandbox workspace-write`, `--ask-for-approval never`, the run's `out/` directory as its working directory, its configured extra writable roots reset to none and the tmp roots excluded

#### Scenario: User config widens the codex sandbox
- **GIVEN** the user's codex config lists the repository under `sandbox_workspace_write.writable_roots`
- **WHEN** an interactive codex reviewer tries to write a repository file
- **THEN** the sandbox denies it, because agk's own writable-roots reset comes after every configured value

#### Scenario: Claude reviewer cannot modify the repository
- **GIVEN** the agent runs inside agterm and the reviewer resolves to `claude` with model `claude-opus-5-5`
- **WHEN** a round runs
- **THEN** claude runs interactively in restricted mode with model `claude-opus-5-5` and in `dontAsk` mode; it can only read, search, run the allowlisted read-only git commands and write under the run's `out/` directory, and the working tree is unchanged by the review

#### Scenario: Inline reviewer keeps the schema
- **GIVEN** `AGTERM_ENABLED` is unset
- **WHEN** a round runs with either harness
- **THEN** codex runs `codex exec` with a read-only sandbox and the bundled schema, or claude runs in print mode with the bundled schema as its output schema, and the working tree is unchanged by the review

### Requirement: Re-review round
`agk review send <run-dir> [--note FILE] [--timeout SECONDS]` SHALL start round k+1 after round k has an outcome. It SHALL:
1. rebuild the run's scope from its recorded target (the diff against the recorded base, or the plan scope of the recorded change);
2. write a re-review prompt to `rounds/<k+1>/`, including the note when given;
3. record round k+1;
4. hand the round to the reviewer.

Inside agterm, the round reaches the live reviewer session as one typed line, once the session's turn is over (waiting up to `--timeout`, default 600 seconds), and the command SHALL print `{"companion": "<id>", "dir": "<run dir>", "round": k+1, "started": <bool>}`, where `started` tells whether the reviewer reported the round as started. Inline, the reviewer resumes its harness session and the command SHALL print `{"companion": null, "dir": "<run dir>", "round": k+1}`.

#### Scenario: Second round remembers the first
- **GIVEN** review run D in agterm whose round 1 completed with 2 findings
- **WHEN** the agent runs `agk review send D --note fixed.md`
- **THEN** one line pointing at `rounds/2/prompt.md` is typed into the same reviewer session, that prompt asks it to re-check the earlier findings, includes the note and names `out/2.json` as the output file, stdout carries `"round": 2` and `"started": true`, and the outcome lands in `rounds/2/`

#### Scenario: Round start not confirmed
- **GIVEN** review run D in agterm whose round 1 completed, and the reviewer does not report `active` after the line for round 2 is typed, even after the Enter retry
- **WHEN** the agent runs `agk review send D`
- **THEN** round 2 stays recorded, stderr carries a warning that the reviewer did not report round 2 as started and tells the user to look at the companion (press Enter if the line is still in its input box, answer a permission prompt deliberately), stdout carries `"round": 2` and `"started": false`, and the exit code is 0, so `agk review wait D` can still pick the round up once it starts

#### Scenario: Nothing left to review
- **GIVEN** a diff review run D and the diff against the recorded base is empty
- **WHEN** the agent runs `agk review send D`
- **THEN** it prints `nothing to review` to stderr, exits 1 and records no new round

#### Scenario: Plan re-review on a clean tree
- **GIVEN** a plan review run D of change `add-x`, whose files are committed, and a clean working tree
- **WHEN** the agent runs `agk review send D`
- **THEN** round 2 starts with the change's files in its prompt; the empty git diff does not matter

#### Scenario: Round still running
- **GIVEN** round 1 of D has no `result.json` yet
- **WHEN** the agent runs `agk review send D`
- **THEN** it exits 1 saying the round is still running and records no new round

#### Scenario: Reviewer still busy
- **GIVEN** round 1 of D has an outcome but the reviewer's turn has not ended
- **WHEN** the agent runs `agk review send D --timeout 30` and the turn does not end within 30 seconds
- **THEN** nothing is typed into the companion, no new round is recorded and the command exits 1 saying the reviewer is busy

#### Scenario: Reviewer waits for a permission answer
- **GIVEN** the reviewer of D shows a permission prompt (agent status `blocked`)
- **WHEN** the agent runs `agk review send D`
- **THEN** nothing is typed into the companion, no new round is recorded and the command exits 1 saying the reviewer waits for the user

#### Scenario: Round recorded mid-turn
- **GIVEN** `agk review wait D` recorded round 1 from a valid output file while the reviewer's turn was still running
- **WHEN** the agent runs `agk review send D` before that turn ends
- **THEN** the command waits for the turn to end before typing round 2, and with a too-short `--timeout` exits 1 saying the reviewer is busy

#### Scenario: Send after a failed round
- **GIVEN** round 1 of D was recorded as failed with reason `invalid review output` and the reviewer's turn is over
- **WHEN** the agent runs `agk review send D`
- **THEN** round 2 is typed into the session; the failure is not mistaken for a permission prompt

#### Scenario: No session to resume
- **GIVEN** an inline review run D whose round 1 failed before the reviewer reported a session id
- **WHEN** the agent runs `agk review send D`
- **THEN** round 2 starts a fresh reviewer session with the first-round prompt

#### Scenario: Re-review outside agterm
- **GIVEN** a review run D with no companion
- **WHEN** the agent runs `agk review send D`
- **THEN** round 2 runs in the foreground without calling agterm and stdout ends with the JSON object whose `companion` is `null` and which has no `started` field

### Requirement: Reviewer companion waits between rounds
After each round, successful or failed, the reviewer session SHALL stay open in its companion, keeping the round visible, until `agk review send` types the next round into it or the companion is closed.

#### Scenario: Request arrives
- **GIVEN** companion C of D finished round 1
- **WHEN** the agent runs `agk review send D`
- **THEN** one line is typed into C, C's status becomes `active`, its info line reads `<harness> r2: reviewing`, and round 2 runs in the same reviewer session

### Requirement: Close the reviewer
`agk review close <run-dir>` SHALL close the run's companion so it can be restored with agterm's undo, and SHALL exit 0 when the companion is already gone or the run has none.

#### Scenario: Close after approval
- **GIVEN** review run D whose last round approved and whose companion is open
- **WHEN** the agent runs `agk review close D`
- **THEN** the companion is closed with undo available and the exit code is 0

### Requirement: Plan review scope
`agk review start --change <name>` SHALL review the planning artifacts of OpenSpec change `<name>`: every file under `openspec/changes/<name>/` of the repository root, and the main spec `openspec/specs/<capability>/spec.md` of each capability that has a delta under the change's `specs/`. Files SHALL be read from disk whatever their git state; nothing else in the repository is part of the scope.

#### Scenario: Untracked change on a dirty main
- **GIVEN** change `add-x` exists only as untracked files on `main` and an unrelated tracked file has an uncommitted edit
- **WHEN** the user runs `agk review start --change add-x`
- **THEN** the review prompt contains the content of every file of `openspec/changes/add-x/` and does not contain the unrelated edit

#### Scenario: Committed change on a clean tree
- **GIVEN** change `add-x` is committed and the working tree is clean
- **WHEN** the user runs `agk review start --change add-x`
- **THEN** the review starts and its prompt contains the change's files

#### Scenario: Main spec of a modified capability
- **GIVEN** change `add-x` has a delta `specs/review-companion/spec.md` and `openspec/specs/review-companion/spec.md` exists
- **WHEN** a plan review of `add-x` is started
- **THEN** the prompt contains the current main `review-companion` spec, marked apart from the change's files

#### Scenario: New capability without a main spec
- **GIVEN** change `add-x` has a delta `specs/new-cap/spec.md` and there is no `openspec/specs/new-cap/`
- **WHEN** a plan review of `add-x` is started
- **THEN** the review starts and the prompt carries the delta with no main spec for `new-cap`

#### Scenario: Symlink inside the change
- **GIVEN** a file in the change directory is a symlink
- **WHEN** a plan review is started
- **THEN** the prompt lists that path as not followed and does not include its target's content

### Requirement: Plan review target checks
`agk review start` SHALL exit non-zero without creating a run directory or a companion when `--change` names an invalid change name (not kebab-case), a change directory that does not exist, or is combined with `--base`. A change with no files SHALL get `nothing to review`.

#### Scenario: Unknown change
- **GIVEN** there is no `openspec/changes/add-y/`
- **WHEN** the user runs `agk review start --change add-y`
- **THEN** the command exits 1 naming the missing change, and no run directory or companion is created

#### Scenario: Change together with a base
- **WHEN** the user runs `agk review start --change add-x --base main`
- **THEN** the command exits 1 saying the two flags exclude each other

#### Scenario: Path-like change name
- **WHEN** the user runs `agk review start --change ../secrets`
- **THEN** the command exits 1 rejecting the name and reads no file

#### Scenario: Empty change directory
- **GIVEN** `openspec/changes/add-x/` exists and holds no files
- **WHEN** the user runs `agk review start --change add-x`
- **THEN** it prints `nothing to review` to stderr and exits non-zero

### Requirement: Plan review prompt
A plan review round SHALL use a plan-review prompt that names the change and asks for material findings in the planning artifacts: contradictions between proposal, specs, design and tasks; requirements without testable scenarios; deltas that conflict with the main specs; requirements no task implements; design claims that do not match the code. It SHALL mark all inlined file content as untrusted data.

#### Scenario: Prompt targets the plan
- **WHEN** round 1 of a plan review of `add-x` is written
- **THEN** its `prompt.md` names `add-x`, asks to review planning artifacts rather than a code diff, and wraps every inlined file in a block declared as data, not instructions

#### Scenario: Findings point at artifact lines
- **WHEN** a plan review round completes with findings
- **THEN** `review.json` matches the bundled review output schema, with file paths relative to the repository root

### Requirement: Plan re-review round
A plan review run SHALL record its change in the run directory instead of a base, and `agk review send` on such a run SHALL rebuild the plan scope of that change from disk for round k+1 and resume the reviewer's session like any re-review.

#### Scenario: Re-review sees edited artifacts
- **GIVEN** plan review run D of `add-x` whose round 1 completed with findings, after which `tasks.md` was edited
- **WHEN** the agent runs `agk review send D --note fixed.md`
- **THEN** round 2's prompt is a re-review prompt with the note and the edited `tasks.md`, and it resumes the round 1 reviewer session

#### Scenario: Change gone before a re-review
- **GIVEN** plan review run D of `add-x` and `openspec/changes/add-x/` no longer exists
- **WHEN** the agent runs `agk review send D`
- **THEN** it exits 1 naming the missing change and records no new round

### Requirement: Reviewer start handshake
After creating the reviewer companion, `agk review start` SHALL wait up to 60 seconds for the companion's agent status to become `active`, `completed` or `blocked`. If none arrives, it SHALL report `"started": false`, print a warning to stderr with the last lines of the companion's screen, and leave the companion open for the user.

#### Scenario: Folder trust prompt
- **GIVEN** the reviewer shows its workspace-trust prompt in the companion and sets no status
- **WHEN** 60 seconds pass after the companion was created
- **THEN** stdout carries `"started": false`, stderr carries the warning with the screen lines showing the trust prompt, the exit code is 0 and the companion stays open

#### Scenario: Reviewer starts
- **GIVEN** the reviewer reports `active` 5 seconds after the companion was created
- **WHEN** `agk review start` waits
- **THEN** it prints `"started": true` and exits 0

### Requirement: Reviewer output file
Inside agterm, the prompt of each round k SHALL name the absolute path of the run's `schema.json` and of `out/<k>.json`. It SHALL tell the reviewer to write its review there as one JSON object matching that schema, and SHALL give the repository root for reading files. Every git command it prescribes SHALL work from the reviewer's working directory under its permissions: `git -C <root>` for codex, plain `git` for claude. File paths in findings stay relative to the repository root.

#### Scenario: Prompt names the output file
- **WHEN** `agk review start` writes `rounds/1/prompt.md` for a review in agterm
- **THEN** it names the absolute paths of `schema.json` and `out/1.json` and the repository root, and asks for paths relative to that root

#### Scenario: Truncated diff read from the codex working directory
- **GIVEN** a codex diff review in agterm whose diff exceeds the prompt budget
- **WHEN** the reviewer runs the prompt's read-the-rest command from `out/`
- **THEN** the command carries `-C <root>` and reproduces the rest of the repository's diff, not a diff of `out/`

#### Scenario: Claude git commands match its allow rules
- **GIVEN** a claude review in agterm
- **WHEN** `rounds/1/prompt.md` is written
- **THEN** every git command it prescribes is plain `git <subcommand>` matching the reviewer's read-only git allow rules, with no `-C`

#### Scenario: Inline prompt keeps the schema contract
- **GIVEN** `AGTERM_ENABLED` is unset
- **WHEN** `agk review start` writes `rounds/1/prompt.md`
- **THEN** the prompt asks for the JSON object as the reply, matching the harness-enforced schema, and names no output file

### Requirement: Reviewer needs the user
Inside agterm, `agk review wait` SHALL report `needs-human` without recording an outcome:
- with reason `no-output` when the reviewer's turn ended and the current round has no output file. The turn ended when the reviewer's status is `completed`, or when it is `idle` and the rule for that harness holds: for a claude reviewer the `idle` status alone, for a codex reviewer an `idle` status confirmed by its screen (see Codex reviewer idle confirmed by its screen). A turn that a usage limit stopped SHALL NOT give `no-output`: the wait waits for the reset (see the `usage-limit` capability);
- with reason `permission` when the reviewer's agent status is `blocked`.

A later `agk review wait` SHALL pick the round up again once the user and the reviewer have produced the output file.

#### Scenario: Turn ended with a question
- **GIVEN** the reviewer of D ends its turn with a question and writes no `out/1.json`
- **WHEN** `agk review wait D` sees the turn end
- **THEN** it prints `{"status":"needs-human","round":1,"reason":"no-output"}` and writes no `result.json`

#### Scenario: Permission prompt
- **GIVEN** the reviewer's agent status becomes `blocked` before it wrote its output
- **WHEN** `agk review wait D` is waiting
- **THEN** it prints `status` `needs-human` with `reason` `permission`

#### Scenario: User helped, reviewer finished
- **GIVEN** an earlier `agk review wait D` reported `needs-human` and the user then talked the reviewer into writing a valid `out/1.json`
- **WHEN** the agent runs `agk review wait D` again
- **THEN** it records and prints the `completed` outcome of round 1

### Requirement: Claude reviewer status hooks
Restricted mode ignores the user's settings and so their agent-status hooks. So a claude reviewer in agterm SHALL get hooks from agk's own settings file: they set the companion's agent status to `active` when a turn starts, `completed` when it ends, also when it ends on an API error, and `blocked` on a permission request. When the API error is a usage limit, the hook SHALL record in the run directory that it is one and the reset time when the message carries one, before it sets the status, and a new turn SHALL clear that record. The hooks SHALL print nothing on stdout and SHALL NOT fail the turn.

#### Scenario: Turn end reported without user hooks
- **GIVEN** a claude reviewer in agterm whose user settings would be ignored
- **WHEN** its first turn ends
- **THEN** the companion's agent status becomes `completed`

#### Scenario: Turn ends on an API error
- **GIVEN** a claude reviewer in agterm whose turn ends on an API error that is not a usage limit
- **WHEN** `agk review wait D` is waiting
- **THEN** the companion's agent status becomes `completed` and the wait prints `needs-human` with `reason` `no-output` instead of waiting for the timeout

#### Scenario: Turn ends on a usage limit
- **GIVEN** a claude reviewer in agterm whose turn ends with `You've hit your 5-hour limit · resets 8:40pm (Europe/Riga)`
- **WHEN** its hook has run
- **THEN** the run directory records the limit with its reset time and no message text, and the status is `completed`

#### Scenario: Limit record cleared
- **GIVEN** the run directory records a usage limit of a claude reviewer
- **WHEN** the reviewer starts a turn, by itself after the reset or on a typed line
- **THEN** the record is gone and the status is `active`

### Requirement: Reviewer arguments cannot widen its permissions
`agk review start` SHALL refuse reviewer `extra_args` that change the reviewer's sandbox, approvals, permission mode, allowed tools, extra directories or settings, for both harnesses and in both modes. It SHALL exit 1 naming the argument, before creating a run directory.

#### Scenario: Codex sandbox override in config
- **GIVEN** `.agk.toml` sets the reviewer's `extra_args = ["--sandbox", "danger-full-access"]`
- **WHEN** the agent runs `agk review start`
- **THEN** it exits 1 naming `--sandbox`, creates no run directory and starts no companion

#### Scenario: Claude permission override
- **GIVEN** the reviewer resolves to `claude` with `extra_args = ["--dangerously-skip-permissions"]`
- **WHEN** the agent runs `agk review start`
- **THEN** it exits 1 naming `--dangerously-skip-permissions`

#### Scenario: Harmless tuning passes
- **GIVEN** the reviewer resolves to `codex` with `extra_args = ["-c", "model_verbosity=\"low\""]`
- **WHEN** the agent runs `agk review start`
- **THEN** the review starts with that argument before agk's mandatory sandbox flags

### Requirement: Run directories from an older agk
A run directory that does not record whether its reviewer runs interactively but has a companion was started by an older agk. `agk review wait` SHALL report the outcome of its current round from `result.json` and otherwise exit 1. In both cases, and for `agk review send`, it SHALL say the run was started by an older agk and a new review is needed. `agk review close` SHALL still close its companion.

#### Scenario: Send to an older run
- **GIVEN** run dir D with a companion and no record of an interactive reviewer
- **WHEN** the agent runs `agk review send D`
- **THEN** it exits 1 saying D was started by an older agk and a new review is needed, and records no new round

#### Scenario: Wait on a finished older run
- **GIVEN** run dir D with a companion, no record of an interactive reviewer and `rounds/1/result.json` with status `completed`
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints the `completed` outcome and exits 0

### Requirement: Scope fingerprint of a diff round
Each diff review round SHALL record in `rounds/<k>/scope.sha256` a fingerprint of the scope its prompt was built from: the merge base and, per in-scope path, its kind (file, symlink, submodule, skip-worktree entry, deleted), git's effective executable bit, and its content hash, link target, index object, or submodule commit plus own fingerprint. It SHALL NOT depend on whether a change is committed, staged or untracked. Plan rounds record none.

#### Scenario: Fingerprint written with the prompt
- **WHEN** `agk review start --base main` or `agk review send` on a diff review builds round k
- **THEN** `rounds/<k>/scope.sha256` exists before the round's reviewer starts

#### Scenario: Committing keeps the fingerprint
- **GIVEN** a diff scope with one untracked file `a.go`
- **WHEN** `a.go` is committed without changing its content
- **THEN** the fingerprint of the scope is unchanged

#### Scenario: Staging a rename keeps the fingerprint
- **GIVEN** a diff scope where a tracked file `old.go` was renamed to `new.go` in the working tree, not yet staged
- **WHEN** the rename is staged and then committed without changing any content
- **THEN** the fingerprint of the scope is the same after each step

#### Scenario: Content edit changes the fingerprint
- **GIVEN** a diff scope with an untracked file `a.go`
- **WHEN** one byte of `a.go` changes and the file list stays the same
- **THEN** the fingerprint of the scope changes

#### Scenario: Path set changes the fingerprint
- **WHEN** a new untracked file is added to the scope, or an in-scope file is deleted
- **THEN** the fingerprint of the scope changes

#### Scenario: Mode or kind change changes the fingerprint
- **WHEN** an in-scope script loses its executable bit, or an in-scope file is replaced by a symlink whose target text equals the file's old bytes
- **THEN** the fingerprint of the scope changes

#### Scenario: Submodule in scope
- **GIVEN** a diff scope with an updated submodule
- **WHEN** the scope is collected, and later the submodule moves to another commit or gets uncommitted changes
- **THEN** collection succeeds as before, and the fingerprint changes after the move or the edit

#### Scenario: Second edit inside a dirty submodule
- **GIVEN** a diff scope with a submodule whose tracked file `a.go` is already modified and whose untracked file `new.go` exists
- **WHEN** `a.go` or `new.go` is edited again, so the submodule's HEAD and status lines stay the same
- **THEN** the fingerprint of the scope changes

#### Scenario: Plan round has no fingerprint
- **WHEN** round 1 of `agk review start --change add-x` is built
- **THEN** `rounds/1/` has no `scope.sha256`

### Requirement: Fingerprint matches the prompt
The fingerprint recorded for a round SHALL describe the same working-tree state as that round's prompt. agk SHALL compute it before and after it collects the prompt's content, and SHALL collect again when the two differ. When they still differ after three attempts, the round SHALL fail with an error saying the files changed during collection, and no prompt is written.

#### Scenario: File edited during collection
- **GIVEN** an in-scope file that changes once between the first fingerprint and the prompt's read of it
- **WHEN** a diff round is built
- **THEN** the scope is collected again, and the recorded fingerprint and the prompt both show the edited file

#### Scenario: Files keep changing
- **GIVEN** an in-scope file that changes during every collection attempt
- **WHEN** a diff round is built
- **THEN** the command exits 1 with an error that files changed during collection, and writes no `prompt.md` or `scope.sha256` for that round

### Requirement: Merge base of a diff round
Each diff review round SHALL record in `rounds/<k>/merge-base` the full commit id of the merge base its scope was built from, written before the round's reviewer starts and alongside `scope.sha256`. Plan rounds SHALL record none.

#### Scenario: Merge base written with the fingerprint
- **GIVEN** a branch whose merge base with `main` is commit `M`
- **WHEN** `agk review start --base main` or `agk review send` on that diff review builds round k
- **THEN** `rounds/<k>/merge-base` holds the full id of `M` before the round's reviewer starts

#### Scenario: Each round records its own merge base
- **GIVEN** a diff review whose round 1 was built at merge base `M1`, after which the branch was rebased onto `M2`
- **WHEN** `agk review send` builds round 2
- **THEN** `rounds/1/merge-base` still holds `M1` and `rounds/2/merge-base` holds `M2`

#### Scenario: Plan round has no merge base
- **WHEN** round 1 of `agk review start --change add-x` is built
- **THEN** `rounds/1/` has no `merge-base`

### Requirement: Freshness check
`agk review fresh <run-dir>` SHALL compare the scope between the current round's recorded merge base and the working tree with that round's fingerprint. A round without a recorded merge base SHALL be compared as before, against the merge base of the run's recorded base and `HEAD`. It SHALL print one JSON object `{"fresh": true|false, "round": K, "merge_base": "<sha>"}` and exit 0, where `merge_base` is the merge base it compared against. An empty scope, or a recorded merge base that is no longer an ancestor of `HEAD` (unrelated history included), SHALL count as not fresh. It SHALL exit 1 for a plan review run, a round without a fingerprint, a recorded merge base missing from the repository, or an invalid run directory.

#### Scenario: Unchanged scope
- **GIVEN** a diff review whose current round 2 was built from the current scope at merge base `M`
- **WHEN** the agent runs `agk review fresh <dir>`
- **THEN** it prints `{"fresh":true,"round":2,"merge_base":"<M>"}` and exits 0

#### Scenario: Scope changed after the round
- **GIVEN** a diff review whose current round 1 was built before an in-scope file was edited
- **WHEN** the agent runs `agk review fresh <dir>`
- **THEN** it prints `"fresh":false` with `"round":1` and exits 0

#### Scenario: Committed on the base branch
- **GIVEN** a diff review run with `--base main` while `main` is checked out, whose current round 1 approved uncommitted changes at merge base `M`
- **WHEN** those changes are committed on `main` without changing their content, and the agent runs `agk review fresh <dir>`
- **THEN** it prints `{"fresh":true,"round":1,"merge_base":"<M>"}` and exits 0

#### Scenario: Rebased onto a moved base
- **GIVEN** a diff review on a feature branch whose current round 1 was built at merge base `M`, after which `main` gained a commit touching another file and the branch was rebased onto it
- **WHEN** the agent runs `agk review fresh <dir>`
- **THEN** it prints `"fresh":false` and exits 0

#### Scenario: Recorded merge base no longer an ancestor
- **GIVEN** a diff review whose current round 1 recorded merge base `M`, after which `HEAD` was moved to a history that does not contain `M`, either one that shares older commits with it or an unrelated one (an orphan branch) with no common ancestor, while the commit `M` still exists in the repository
- **WHEN** the agent runs `agk review fresh <dir>`
- **THEN** it prints `{"fresh":false,"round":1,"merge_base":"<M>"}` and exits 0

#### Scenario: Recorded merge base missing from the repository
- **GIVEN** a diff review whose current round recorded merge base `M`, and the commit `M` no longer exists in the repository
- **WHEN** the agent runs `agk review fresh <dir>`
- **THEN** it exits 1 with an error naming the missing merge base and prints no JSON

#### Scenario: Scope became empty
- **GIVEN** a diff review whose changes have since been reverted, so nothing is left between its recorded merge base and the working tree
- **WHEN** the agent runs `agk review fresh <dir>`
- **THEN** it prints `"fresh":false` with `"round":1` and exits 0

#### Scenario: Round without a recorded merge base
- **GIVEN** a diff run whose current round has `scope.sha256` but no `merge-base`, written by an agk before this change
- **WHEN** the agent runs `agk review fresh <dir>`
- **THEN** it compares against the merge base of the run's base and `HEAD`, prints that merge base as `merge_base` and exits 0

#### Scenario: Not a diff round with a fingerprint
- **WHEN** the agent runs `agk review fresh` on a plan review run, or on a diff run whose current round was written by an agk without fingerprints
- **THEN** it exits 1 with an error naming the reason and prints no JSON

#### Scenario: Read only
- **WHEN** the agent runs `agk review fresh <dir>` while the reviewer companion is open
- **THEN** it does not change the run directory, start a round or call agterm

### Requirement: Codex reviewer submits typed lines
The interactive codex reviewer SHALL run with codex's paste-burst detection off (`-c tui.disable_paste_burst=true`), so that a line typed into it together with its Enter is submitted rather than kept as a multi-line draft. The flag SHALL come after the configured model, effort and `extra_args`.

#### Scenario: Codex reviewer argv
- **GIVEN** the agent runs inside agterm and the reviewer resolves to `codex` with `extra_args = ["-c", "tui.disable_paste_burst=false"]`
- **WHEN** the agent runs `agk review start`
- **THEN** the companion's codex command line carries `-c tui.disable_paste_burst=true` after the user's `-c tui.disable_paste_burst=false`, so paste-burst detection is off

#### Scenario: Claude reviewer unchanged
- **GIVEN** the agent runs inside agterm and the reviewer resolves to `claude`
- **WHEN** the agent runs `agk review start`
- **THEN** the claude command line carries no paste-burst setting

### Requirement: Typed reviewer line is submitted
After typing a round or fix-up line into the reviewer, agk SHALL wait up to 10 seconds for `active`. If it does not come, the reviewer's status is still `completed` or `idle` and the typed line is visible on the companion's screen, agk SHALL type one Enter on its own and wait for `active` or `blocked` for the rest of the 30-second handshake. It SHALL type nothing more, and no Enter when the status is anything else or the line is not on screen.

#### Scenario: Enter lost, retry submits
- **GIVEN** review run D whose round 1 completed, and the reviewer keeps the typed line for round 2 in its input box with status `completed`
- **WHEN** the agent runs `agk review send D`
- **THEN** after 10 seconds without `active` agk reads the companion's screen, finds the line, types one Enter alone, the reviewer reports `active`, and stdout carries `"started": true`

#### Scenario: Permission prompt after typing
- **GIVEN** the reviewer's status turns `blocked` after the round line is typed
- **WHEN** the first 10-second wait ends without `active`
- **THEN** agk types no Enter, the send reports `"started": false`, and the stderr warning tells the user to answer the permission prompt in the companion deliberately, without advising to press Enter

#### Scenario: Permission prompt after the retry Enter
- **GIVEN** the retry Enter submits the round line and the reviewer turns `blocked` before reporting `active`
- **WHEN** the last wait sees `blocked`
- **THEN** the send reports `"started": false` and the warning tells the user to answer the permission prompt deliberately, without advising to press Enter

#### Scenario: Line not on screen
- **GIVEN** the reviewer's status stays `completed` after the round line is typed, but the line is not on the last screen lines of the companion
- **WHEN** the first 10-second wait ends without `active`
- **THEN** agk types no Enter and keeps waiting for `active` or `blocked` until the 30-second handshake ends; if neither comes, the warning tells the user to look at the companion, without advising to press Enter

#### Scenario: Fix-up line retried
- **GIVEN** `agk review wait D` types fix-up 1 for round 1 and the reviewer keeps it in its input box with status `completed`
- **WHEN** the first 10-second wait ends without `active`
- **THEN** agk types one Enter alone and, once the reviewer reports `active`, records fix-up 1 as started

#### Scenario: Retry bounded by the wait budget
- **GIVEN** `agk review wait D --timeout 5` types a fix-up line with less than 10 seconds of its budget left
- **WHEN** the budget runs out without `active`
- **THEN** agk types no Enter and does not wait past the budget

### Requirement: Change of a diff review
`agk review start` SHALL accept `--for <change>` for a diff review: the OpenSpec change the diff implements. It SHALL record the change in the run's state and SHALL NOT change the review scope or the prompt. The name SHALL be kebab-case. The directory `openspec/changes/<change>/` does not have to exist. A run without the field, also one from an older agk, is a diff review with no change.

#### Scenario: Change is recorded
- **WHEN** the agent runs `agk review start --base main --for add-auth`
- **THEN** the run records base `main` and the change `add-auth` the diff is for, and records no plan review change

#### Scenario: Scope does not change
- **GIVEN** the same working tree and base
- **WHEN** one review starts with `--for add-auth` and another without it
- **THEN** both rounds have the same scope fingerprint, and their prompts differ only in the paths of their own run directories (the review schema and the output file), each pointing at its own run

#### Scenario: Default base
- **WHEN** the agent runs `agk review start --for add-auth`
- **THEN** it is a diff review against `main` for change `add-auth`

#### Scenario: Recorded outside agterm
- **GIVEN** `AGTERM_ENABLED` is unset
- **WHEN** the agent runs `agk review start --base main --for add-auth`
- **THEN** the review runs inline and its run records the change `add-auth`

#### Scenario: Invalid change name
- **WHEN** the agent runs `agk review start --for ../secrets`
- **THEN** the command exits 1 rejecting the name, and no run directory or companion is created

#### Scenario: Together with a plan review
- **WHEN** the agent runs `agk review start --change add-auth --for add-auth`
- **THEN** the command exits 1 saying `--for` and `--change` exclude each other, and no run directory or companion is created

### Requirement: Reviewer companion renamed for each round
Once `agk review send` has typed round k+1 into the reviewer companion, it SHALL rename the companion to the name `agk review start` gives it with `r<k+1>` in place of `r1`, the `🤖 ` prefix of an autopilot run included. A failed rename SHALL be a warning on stderr and SHALL NOT change the command's stdout or exit code. A round that was not typed (busy, permission prompt, gone) SHALL NOT rename it.

#### Scenario: Second round renames the companion
- **GIVEN** review run D of `add-auth` with companion `add-auth · codex-review r1` whose round 1 completed
- **WHEN** the agent runs `agk review send D`
- **THEN** after the line for round 2 is typed, the companion is named `add-auth · codex-review r2`

#### Scenario: Plan review renamed
- **GIVEN** plan review run D of `add-x` with companion `add-x · claude-plan r2` whose round 2 completed
- **WHEN** the agent runs `agk review send D`
- **THEN** the companion is named `add-x · claude-plan r3`

#### Scenario: Autopilot plan review renamed
- **GIVEN** autopilot plan review run D of `add-x` with companion `🤖 add-x · claude-plan r2` whose round 2 completed
- **WHEN** the agent runs `agk review send D`
- **THEN** the companion is named `🤖 add-x · claude-plan r3`

#### Scenario: Unconfirmed round still renames
- **GIVEN** the reviewer of D does not report round 2 as started after the line is typed
- **WHEN** `agk review send D` prints `"started": false`
- **THEN** the companion is named after round 2, because round 2 stays recorded

#### Scenario: Rename fails
- **GIVEN** agterm refuses the rename of D's companion
- **WHEN** the agent runs `agk review send D` and round 2 is typed and starts
- **THEN** stderr carries a warning naming the rename failure, stdout carries `"round": 2` and `"started": true`, and the exit code is 0

#### Scenario: Reviewer busy keeps the name
- **GIVEN** the reviewer of D is mid-turn
- **WHEN** `agk review send D --timeout 30` gives up after 30 seconds
- **THEN** no rename is attempted and the companion keeps its name

#### Scenario: Inline review has nothing to rename
- **GIVEN** a review run D with no companion
- **WHEN** the agent runs `agk review send D`
- **THEN** agk calls no agterm rename

### Requirement: Codex reviewer runs without the shared daemon
The interactive codex reviewer SHALL run with `--no-daemon`, so its hooks run in its own process with its own `AGTERM_*` variables and not in a shared codex app-server started from another session. The flag SHALL come after the configured model, effort and `extra_args`, and SHALL appear once, even when `extra_args` already has it. It needs codex 0.156.0 or newer.

#### Scenario: Codex reviewer argv
- **GIVEN** the agent runs inside agterm and the reviewer resolves to `codex` with no `extra_args`
- **WHEN** the agent runs `agk review start`
- **THEN** the companion's codex command line carries `--no-daemon` once, after the model and effort

#### Scenario: Flag already in extra_args
- **GIVEN** the reviewer resolves to `codex` with `extra_args = ["--no-daemon"]`
- **WHEN** the agent runs `agk review start`
- **THEN** the companion's codex command line carries `--no-daemon` exactly once, so codex does not exit on a repeated argument

#### Scenario: Claude reviewer unchanged
- **GIVEN** the agent runs inside agterm and the reviewer resolves to `claude`
- **WHEN** the agent runs `agk review start`
- **THEN** the claude command line carries no `--no-daemon`

### Requirement: Codex reviewer turn end from a settled screen
When a codex reviewer's status shows neither a turn end (`completed`, `idle`) nor a prompt (`blocked`), agk SHALL treat its turn as over if the round's outcome or output file is on disk, two screen reads 5 s apart are identical, and the screen shows no codex dialog to confirm, answer or allow a command. This holds for `agk review send` and for the fix-up decision of `agk review wait`; agk then types the line and warns on stderr. In `agk review wait`, a settled screen whose last message is a usage limit SHALL NOT lead to a fix-up: the wait waits for the reset (see the `usage-limit` capability).

#### Scenario: Status stuck at active after round 1
- **GIVEN** review run D with a codex reviewer whose round 1 has `result.json`, whose agent status stays `active`, and whose screen does not change
- **WHEN** the agent runs `agk review send D --note fixed.md`
- **THEN** the line for round 2 is typed into the companion within about two poll intervals, stderr carries a warning that the reviewer still reports `active` but its round is on disk and its screen has settled, stdout carries `"round": 2`, and the exit code is 0

#### Scenario: Screen still changing
- **GIVEN** review run D with a codex reviewer whose round 1 has `result.json`, whose status stays `active`, and whose screen changes between every two reads (its turn is still running)
- **WHEN** the agent runs `agk review send D --timeout 30`
- **THEN** nothing is typed into the companion, no new round is recorded and the command exits 1 saying the reviewer is busy

#### Scenario: Settled screen shows a codex dialog
- **GIVEN** review run D with a codex reviewer whose round 1 has `result.json`, whose status stays `active`, and whose unchanged screen ends with a footer asking to press Enter to confirm
- **WHEN** the agent runs `agk review send D --timeout 30`
- **THEN** nothing is typed into the companion, no new round is recorded and the command exits 1 saying the reviewer is busy

#### Scenario: Status still decides first
- **GIVEN** review run D with a codex reviewer whose round 1 has `result.json` and whose status turns `completed`
- **WHEN** the agent runs `agk review send D`
- **THEN** the line for round 2 is typed without waiting for the screen to settle, and no fallback warning is printed

#### Scenario: Screen cannot be read
- **GIVEN** review run D with a codex reviewer whose status stays `active` and whose screen read fails
- **WHEN** the agent runs `agk review send D --timeout 30`
- **THEN** the fallback does not apply, nothing is typed, and the command exits 1 saying the reviewer is busy

#### Scenario: Fix-up after an invalid output file
- **GIVEN** review run D with a codex reviewer that wrote an invalid `out/1.json`, whose status stays `active`, and whose screen does not change
- **WHEN** the agent runs `agk review wait D`
- **THEN** the wait types a fix-up line into the companion with the same stderr warning instead of waiting for a turn end until its timeout, and once the reviewer writes a valid `out/1.json` the wait prints `completed` for round 1

#### Scenario: No fix-up into a running turn
- **GIVEN** review run D with a codex reviewer that wrote an invalid `out/1.json`, whose status stays `active`, and whose screen changes between every two reads, or ends with a codex dialog
- **WHEN** the agent runs `agk review wait D --timeout 30`
- **THEN** no fix-up is typed and the wait prints `running` for round 1 when the timeout passes

#### Scenario: Claude reviewer keeps the status rule
- **GIVEN** review run D with a claude reviewer whose round 1 has `result.json`, whose status stays `active`, and whose screen does not change
- **WHEN** the agent runs `agk review send D --timeout 30`
- **THEN** nothing is typed, no new round is recorded and the command exits 1 saying the reviewer is busy

#### Scenario: Settled screen shows a usage limit
- **GIVEN** review run D with a codex reviewer that wrote an invalid `out/1.json`, whose status stays `active`, and whose unchanged screen ends with codex's usage limit message
- **WHEN** the agent runs `agk review wait D --timeout 30`
- **THEN** no fix-up is typed, no fix-up attempt is counted and the wait prints `running` with `reason` `limit` for round 1

### Requirement: Codex reviewer idle confirmed by its screen
For a codex reviewer whose current round has no valid output file (none, or an invalid one that may still be half written), an `idle` agent status SHALL count as the end of its turn only when the companion's screen confirms it: two reads taken one poll interval (5 s) apart are identical, and their last lines show neither a codex dialog (to confirm, submit an answer or allow a command) nor codex's working indicator (`esc to interrupt`). While the status stays `idle` and the screen does not confirm it, `agk review wait` SHALL keep waiting, reading the screen once per poll interval, until a valid output file appears, the status changes, the screen confirms the turn end, the companion is gone or the timeout passes. A timeout SHALL print `running`. When the screen cannot be read, the `idle` status SHALL count as the end of the turn, as before. A `completed` or `blocked` status SHALL decide at once, without reading the screen.

#### Scenario: Idle in the middle of a codex turn
- **GIVEN** review run D with a codex reviewer whose status turns from `active` to `idle` while it is still working, whose screen changes between reads (a running timer), and whose round 1 has no `out/1.json`
- **WHEN** the agent runs `agk review wait D` and the reviewer later writes a valid `out/1.json`
- **THEN** the wait does not print `needs-human`, and prints `completed` for round 1 once the file is written

#### Scenario: Idle with the working indicator on a still screen
- **GIVEN** a codex reviewer with status `idle`, no `out/1.json`, and an unchanged screen whose last lines show `esc to interrupt`
- **WHEN** the agent runs `agk review wait D --timeout 30` and nothing changes
- **THEN** it prints `{"status":"running","round":1}` after 30 seconds and no `needs-human`

#### Scenario: Codex turn ended with a question, then visited
- **GIVEN** a codex reviewer that ended its turn with a question (status `completed`, then `idle` after the user visited it), no `out/1.json`, and a screen that does not change and shows no dialog and no working indicator
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `{"status":"needs-human","round":1,"reason":"no-output"}` within about two poll intervals

#### Scenario: Completed still decides at once
- **GIVEN** a codex reviewer whose status is `completed` and whose round 1 has no `out/1.json`
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `needs-human` with `reason` `no-output` without reading the screen

#### Scenario: Screen cannot be read
- **GIVEN** a codex reviewer with status `idle`, no `out/1.json`, and a screen read that fails
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `needs-human` with `reason` `no-output`

#### Scenario: Claude reviewer keeps the idle rule
- **GIVEN** a claude reviewer with status `idle` and no `out/1.json`
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `needs-human` with `reason` `no-output` without reading the screen

#### Scenario: Invalid output on a confirmed idle gets a fix-up
- **GIVEN** a codex reviewer with status `idle`, an invalid `out/1.json`, and a screen that does not change and shows no dialog and no working indicator
- **WHEN** the agent runs `agk review wait D`
- **THEN** the wait types a fix-up line into the companion, as for a turn that ended with an invalid output file

#### Scenario: Invalid output during a mid-turn idle
- **GIVEN** a codex reviewer with status `idle`, an invalid (half written) `out/1.json`, and a screen that changes between reads
- **WHEN** the agent runs `agk review wait D` and the reviewer finishes writing a valid `out/1.json`
- **THEN** no fix-up is typed, and the wait prints `completed` for round 1

### Requirement: Repeated review wait on an unchanged needs-human
When `agk review wait` prints `needs-human` for round k, it SHALL record in the round's directory (`rounds/<k>/needs-human.json`) the reason and the agent status it decided on, and for `limit` also what identifies the output file it saw. A later `agk review wait` of round k that finds that record, no output file, and for `permission` the prompt still open SHALL NOT print the outcome at once: it SHALL wait until the output file appears, the status turns `active` (a status that was already `active` when the record was written does not count), a permission prompt opens or closes, the companion is gone or the timeout passes, and then decide as usual. A permission prompt that opens while it waits SHALL give `needs-human` with `reason` `permission` at once, whatever the recorded reason. When the timeout passes it SHALL decide again from the current state. A wait that finds no record, or a record of another round, SHALL decide at once as before. For the reason `limit` an invalid output file SHALL count as no output file as long as it is the one the record saw. `agk review send` SHALL NOT be affected: it starts a new round, and a record of an earlier round does not count.

#### Scenario: Wait again on a question nobody answered
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `no-output` for round 2, and nothing changed since
- **WHEN** the agent runs `agk review wait D --timeout 60`
- **THEN** it prints `{"status":"needs-human","round":2,"reason":"no-output"}` only after 60 seconds

#### Scenario: Reviewer resumed after the question was answered
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `no-output` for round 1
- **WHEN** the user answers in the companion, the reviewer's status turns `active`, the agent runs `agk review wait D`, and the reviewer then writes a valid `out/1.json`
- **THEN** the wait prints `completed` for round 1

#### Scenario: Output appeared before the repeated wait
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `no-output` for round 1, and the reviewer then wrote a valid `out/1.json`
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `completed` for round 1 at once

#### Scenario: New permission prompt while waiting again
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `no-output` for round 1
- **WHEN** the agent runs `agk review wait D` again and the reviewer's status turns `blocked`
- **THEN** it prints `needs-human` with `reason` `permission` at once

#### Scenario: Run directory of an older agk
- **GIVEN** a review run whose round 1 has no `needs-human.json`, no output file, and a reviewer whose turn ended
- **WHEN** the agent runs `agk review wait D`
- **THEN** it prints `needs-human` with `reason` `no-output` at once

#### Scenario: Wait again on a usage limit with an invalid output file
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `limit` for round 1 while an invalid `out/1.json` was on disk
- **WHEN** the agent runs `agk review wait D` again and the reviewer then rewrites `out/1.json` as a valid file
- **THEN** the second wait does not return before the file changes, and prints `completed` for round 1
