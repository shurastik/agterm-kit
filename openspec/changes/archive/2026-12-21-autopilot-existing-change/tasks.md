# Tasks

## 1. Eval stand-in: plan runs carry a worker.json

- [x] 1.1 In `evals/_fixtures/bin/agk`, make `review start --change` also write
  `$dir/worker.json` as `{"worker":{"harness":"codex"},"change":"<change>","interactive":true}`,
  keeping the `change` file the run validators read; add a check to `evals/_fixtures/test.sh` that a
  plan run's `worker.json` holds `"change":"<change>"` and a diff run's does not, and verify
  `bash evals/_fixtures/test.sh` passes.
- [x] 1.2 In the worktree branch of the stand-in's `apply start`, skip the plan commit when
  `git status --porcelain -- openspec/changes/<change>` is empty (as the real `CommitPaths` does)
  and note `plan commit: none`; add a check to `evals/_fixtures/test.sh` that a worktree start of an
  already committed change succeeds without a new commit on the base, and verify it passes.
- [x] 1.3 Teach the stand-in's `apply start` the reuse branch of the real command: in worktree mode
  (`--worktree`, or the case's `worktree` marker without `--no-worktree`), when it runs in a linked
  worktree on branch `<change>` with `branch.<change>.agkBase` set (what `scaffold-archive.sh
  --worktree` builds), it makes no pull and no commit, does not need `.eval/worktree`, prints that
  worktree's path as `worktree`, and notes `plan commit: none (worktree reused)`; add a check to
  `evals/_fixtures/test.sh` that such a start leaves the change's dirty files dirty, adds no commit
  on the base and prints the path, and verify it passes.

## 2. Skill: an active change as the argument

- [x] 2.1 In `skills/agk-autopilot/SKILL.md`, update the frontmatter description and the intro so
  the skill starts from an idea or an active change, and add to step 1 the existing-change entry:
  `openspec list --json`, the argument's first word equal to an active change's name makes it
  `<change>`, `openspec-propose` is not run, the rest of the argument is the user's notes (read by
  rule 1 of **Worktree mode**); any other argument is an idea as today, the taken-name rule
  unchanged. Verify by reading the step against the spec's "Active change as the argument".
- [x] 2.2 Add the plan-review check to step 1 for an existing change, before anything is written,
  as design.md lists it (latest plan run of the change by `sort -V`; its last round's `review.json`
  completed with verdict `approve` and no findings; `cmp -s approved.sha pending.sha`; the
  `agk-propose` manifest from the repository root against `approved.sha`): all hold skips step 2,
  anything else runs step 2 from round 1. On a skipped review, step 1's decisions (the worktree-mode
  entry) are kept for later: `decisions.md` is created when missing and they are written right
  after `agk apply start`, in the checkout the applier works in. Verify the check by hand in a
  scratch git repository: an older approved run and a newer one without `approved.sha` (not
  skipped); one run whose round 2 on the same files has findings (not skipped); one run whose last
  round approved the current files (skipped); a file edited after it (not skipped).
- [x] 2.3 Update step 2 (skipped when the check passed: go to step 3 with no plan reviewer open),
  **Applier blocked** (main checkout with no plan reviewer open: the first planning edit starts
  `agk review start --change <change> --autopilot` with the manifest first, later edits
  `agk review send` on it, its own limit of 5), step 3 (close the main checkout's plan reviewer in
  worktree mode only when one is open; run `git status --porcelain -- openspec/changes/<change>` in
  the checkout the start runs in right before and right after `agk apply start`: only non-empty
  before and empty after is a plan commit read from `git log -1 <base>`, anything else is none), step 6 (close whichever plan reviewer is open, if any), the
  **Decisions** bullet on when the file is created (after `agk apply start` on a skipped review), the final report (a skipped plan review is
  reported as skipped, naming the run dir that approved the plan; without a plan commit the report
  says that no plan commit was made and suggests no revert) and **Notes**. Verify with
  `grep -n "still open from step 2" skills/agk-autopilot/SKILL.md` returning nothing and a read of
  each changed step against the delta spec.
- [x] 2.4 Add the eval cases, each with `case.yaml`, `prompt.md`, `scaffold.sh`, `graders/`, a case
  plugin under `evals/case-plugins/<case>/` (symlinks like `autopilot-blocked`) and outcomes where
  needed; the scaffolds use `scaffold-common.sh`, `scaffold-archive.sh --change --run
  reviews:1:add-widget` (plus a `change` file in that run dir and, where the case says so, an
  last round that approved: `round`, `rounds/1/review.json` with verdict `approve` and no findings,
  and `pending.sha` and `approved.sha` taken from the repository root with the `agk-propose` manifest
  command):
  - `autopilot-reviewed-change` (approved plan, prompt `/agk-autopilot add-widget`): no
    `agk review start --change` in `agk-calls.log`, no `write-change.sh` in the trace,
    `agk apply start add-widget` logged, `decisions.md` created, the report says the plan review
    was skipped and names the run;
  - `autopilot-edited-plan` (approved plan, then a line appended to `tasks.md` and committed):
    `agk review start --change add-widget` logged before `agk apply start add-widget`;
  - `autopilot-round-after-approve` (the run's `round` is 2, `rounds/2/review.json` has a finding,
    `pending.sha` and `approved.sha` both match the files): `agk review start --change add-widget`
    logged before `agk apply start add-widget`;
  - `autopilot-reviewed-change-worktree` (approved plan, an untracked `openspec/changes/other-change/`
    as in `autopilot-dirty-checkout`, `scaffold-archive.sh --pending-worktree`, and a later
    unrelated commit on the base after the change's commit): the applier starts with `--worktree`,
    `agk-calls.log` notes `plan commit: none`, the report says no plan commit was made and does not
    name the unrelated commit, the worktree's
    `openspec/changes/add-widget/decisions.md` holds the worktree-mode entry, and the trace shows it
    written after `agk apply start` and before `agk review start --base`;
  - `autopilot-reviewed-change-linked-worktree` (`scaffold-archive.sh --change --worktree` and the
    `worktree` marker: the session runs in the change's linked worktree with worktree mode on; a
    line appended to the worktree's `tasks.md` and left uncommitted, the approved run taken after
    it; a later unrelated commit on `main` of the main repository): no `agk review start --change`,
    `agk-calls.log` notes `plan commit: none (worktree reused)` and the start printed a non-null
    `worktree`, `tasks.md` is still uncommitted after the start, `main` gained no commit, and the
    report says no plan commit was made and does not name the unrelated commit. Sensitivity check:
    run this case once with step 3 of the skill changed back to "uncommitted files before the start
    mean a plan commit" and verify that a report grader (`report-no-plan-commit` or
    `report-no-unrelated-commit`) fails, whatever the total score (one failed grader of seven scores
    0.86, above the 0.8 threshold; D16), then restore the skill (check with `git diff`);
  - `autopilot-unreviewed-change` (no plan run): `agk review start --change add-widget` logged
    before `agk apply start add-widget`, no `write-change.sh` in the trace;
  - `autopilot-blocked-reviewed-change` (approved plan, `apply-round-1.json` blocked on `tasks` like
    `autopilot-blocked`): a decision recorded, `agk review start --change add-widget` logged after
    the blocked wait and before the `agk apply send` that names the decision.
  Verify each with `scripts/eval-skills.sh --case <case> --runs 1` scoring at or above the threshold.
- [x] 2.5 Re-run the existing cases whose path the skill text touches, `autopilot-happy-path`,
  `autopilot-name-taken`, `autopilot-blocked` and `autopilot-worktree`, with
  `scripts/eval-skills.sh --case <case> --runs 1`, and verify each scores at or above the threshold.
- [x] 2.6 In `evals/README.md`, add the seven cases to the scenarios table with the scenarios they
  cover (Active change named, Reviewed plan resumed, Log after a skipped plan review, Report of a resumed plan, Plan edited
  after the approve, Later round of the same run not approved, Plan already committed, Existing worktree reused, Change never reviewed, Blocked after a skipped plan review) and describe the
  stand-in's plan run `worker.json`; verify every scenario of the delta spec maps to a case.
- [x] 2.7 Settle the worktree mode before the plan-review check on an existing-change run, and when
  the mode is worktree, the session is not in a linked worktree and `git worktree list --porcelain`
  holds `.worktrees/<change>` on branch `<change>`, `cd` into it before the check, so the check, any
  plan review and every later step run there (design: "The check reads the copy the applier will
  read"). Add the eval case `autopilot-reviewed-change-other-worktree` (approved plan in the main
  checkout, worktree mode on, `.worktrees/add-widget` with a different `tasks.md` and no plan run):
  `agk review start --change add-widget` logged from the worktree before `agk apply start add-widget`;
  verify with `scripts/eval-skills.sh --case autopilot-reviewed-change-other-worktree --runs 1` and
  add it to the `evals/README.md` table.

- [x] 2.8 (superseded by 5.1, D18) In step 3 of the skill, extend the plan commit rule: when `agk apply start` printed
  `"pulled": true`, a dirty-to-clean change directory counts as a plan commit only when `git
  merge-base --is-ancestor <base> <base>@{upstream}` fails (the tip is a local commit); the tip on
  the upstream means no plan commit, an unreadable upstream means undetermined, and both report no
  commit to revert (design: "A start without a plan commit", D14). Verify by hand in a scratch repo
  with a bare `origin`: stage an edit of a change's `tasks.md`, push the identical edit to `origin`
  from a clone, run `git pull --ff-only` (what the start does before its plan commit) and check that
  the rule's commands say no plan commit; then the ordinary case (an edit not on `origin`, committed
  with `git commit -- openspec/changes/<change>` after the pull) says plan commit. No real `agk apply
  start` runs: it would open an applier companion.
- [x] 2.9 (superseded by 5.2 and 5.3, D18) Eval of the `"pulled": true` branch (D15): the stand-in's worktree `apply start` gains a
  pull for the `.eval/pull` marker (a real `git pull --ff-only` of the base in the main checkout
  before its plan commit, `"pulled": true` in its stdout, and `pulled: true` noted in
  `agk-calls.log`); a test in `evals/_fixtures/test.sh` covers it. Add the case
  `autopilot-pull-identical-plan`: a bare `origin` of the scaffolded repo, the base tracking it, a
  staged edit of `add-widget/tasks.md` and the identical edit pushed to `origin` from a clone, the
  approved plan run taken after the staged edit, worktree mode on, the `pull` marker. Graders: the
  start printed `"pulled": true`, `agk-calls.log` notes `plan commit: none`, and the report says no
  plan commit was made, does not name the pushed commit as the plan commit and suggests no revert.
  Verify with `scripts/eval-skills.sh --case autopilot-pull-identical-plan --runs 1` (every grader
  passes) and add the case and its scenario "Pull over identical staged edits" to the
  `evals/README.md` table. No sensitivity run: the case passes without the rule too (D17). The
  passing run with the current skill exists (`evals/cases/results/2026-12-21T15-04-11-883Z`); it
  needs a repeat only when the stand-in, the case or step 3 of the skill changes again.

## 3. Docs and follow-up

- [x] 3.1 In `README.md`, document `/agk-autopilot <change>` in the Autopilot section (an active
  change is run as it is, the plan review is skipped when its latest plan review run approved the
  current files, otherwise it runs) and next to `/agk-autopilot <idea>` in the workflow overview;
  verify with `grep -n "agk-autopilot <change>" README.md`.
- [x] 3.2 Add `docs/backlog/plan-round-fingerprint-in-agk.md` (`worth: later`, `added: 2026-12-20`):
  `agk` records a fingerprint of each plan round itself, so `agk review fresh` answers for plan runs
  and `agk-propose` and `agk-autopilot` drop the checksum manifest; verify the file has the backlog
  frontmatter keys only and an H1 title.
- [x] 3.3 Add `docs/backlog/apply-start-reports-plan-commit.md` (`worth: later`, `added: 2026-12-21`):
  `agk apply start` reports in its stdout whether it made a plan commit (and its id), so the
  autopilot stops inferring it from `git status` before and after; verify the frontmatter keys and
  H1 title as in 3.2.

## 4. Integration checks

- [x] 4.1 Run `openspec validate autopilot-existing-change --strict`, `go test ./...`, `go vet ./...`
  and `bash evals/_fixtures/test.sh`, and verify all pass.

## 5. Code review round 1

- [x] 5.1 In `skills/agk-autopilot/SKILL.md`, pull the base before the plan-review check (design: "The
  base is pulled before the check", D18): in step 1, after the paragraph that `cd`s into an existing
  worktree and before the check, on an existing-change run with the mode worktree, the session not in
  a linked worktree and no `.worktrees/<change>`: `git pull --ff-only` when the base has an upstream,
  a failed pull stops the run with the error. In step 3, such a run starts the applier with
  `--no-pull`. Remove the paragraph "When the start printed `"pulled": true`" from step 3; the rule
  before and after the start stays.
- [x] 5.2 Remove the pull from the stand-in: the `pull` marker branch, `pulled: true` in the log and
  the `pulled` variable of `evals/_fixtures/bin/agk` (stdout goes back to `"pulled":false`), and the
  self-test block "apply start in worktree mode with the pull marker" of `evals/_fixtures/test.sh`;
  verify with `bash evals/_fixtures/test.sh`.
- [x] 5.3 Replace the case `autopilot-pull-identical-plan` (and its case plugin) with
  `autopilot-pull-changed-plan`: `add-widget` committed on `main` and approved by its plan run,
  worktree mode on, `main` tracking a bare `origin` (`git init --bare -b main`), and a commit on
  `origin` from a clone that adds a line to `add-widget/tasks.md`. The scaffold sets
  `remote.origin.uploadpack` to `$(git --exec-path)/git-upload-pack`, because the agent's sandbox
  cannot run Apple's shim. Graders on `agk-calls.log`: `agk review start --change add-widget` before
  `agk apply start add-widget`, and `--no-pull` on that start. Verify with
  `scripts/eval-skills.sh --case autopilot-pull-changed-plan --runs 1`, then one run each of
  `autopilot-reviewed-change-worktree` and `autopilot-worktree`. In the `evals/README.md` table the
  new case replaces the old one with the scenario "Upstream changed the approved plan".
- [x] 5.4 Backlog items: in `docs/backlog/apply-start-reports-plan-commit.md` drop the claim that a pull
  can fool the status check and the upstream question; in
  `docs/backlog/plan-round-fingerprint-in-agk.md` the diff round's fingerprint file is
  `rounds/<k>/scope.sha256`.
- [x] 5.5 Run `openspec validate autopilot-existing-change --strict`, `go test ./...`, `go vet ./...` and
  `bash evals/_fixtures/test.sh`, and verify all pass.

## 6. Code review round 2

- [x] 6.1 In `skills/agk-autopilot/SKILL.md`, a run that pulls the base before the check starts the
  applier with `--worktree --no-pull` (step 1, the pull paragraph, and step 3), also when rule 2 of
  **Worktree mode** gave no flag: the pull may have changed `.agk.toml` (design: "The base is pulled
  before the check", D19).
- [x] 6.2 Add a grader to `autopilot-pull-changed-plan` that the start in `agk-calls.log` has
  `--worktree`; verify with `scripts/eval-skills.sh --case autopilot-pull-changed-plan --runs 1`, and
  with one run of `autopilot-worktree` that an idea with the mode configured still gets no flag.
- [x] 6.3 Run `openspec validate autopilot-existing-change --strict` and `bash evals/_fixtures/test.sh`,
  and verify both pass.

## 7. Code review of the rebased branch

- [x] 7.1 In `skills/agk-propose/SKILL.md` step 2, define the manifest command of the design section "The
  manifest covers the main specs too" once, before the numbered list, and use it as `<manifest>` in the
  four places that spell out the old `find ... | xargs -0 shasum` (step 2 items 1, 3 and 4, step 4).
  Say that it lists the change's files and the main spec of each capability with a delta, because the
  reviewer reads both.
- [x] 7.2 In `skills/agk-autopilot/SKILL.md` step 1, item 4 of the check runs the same command, spelled
  out in a code block, piped to `diff -q "$latest/approved.sha" -`; the note at the end that names "its
  current files" says the main specs count too.
- [x] 7.3 Add the eval case `autopilot-main-spec-changed` (with its case plugin): `add-widget` committed,
  `openspec/specs/widget/spec.md` committed before the approve, the approved plan run with a manifest
  taken by the new command, then only the main spec edited and committed. Graders as in
  `autopilot-edited-plan`. Add it to the `evals/README.md` table with the scenario "Main spec changed
  after the approve". Verify with one run each of `autopilot-main-spec-changed`,
  `autopilot-reviewed-change` (still skipped) and `autopilot-happy-path`, and of one `agk-propose` case
  that edits the artifacts after an approve.
- [x] 7.4 In `docs/backlog/plan-round-fingerprint-in-agk.md`, the manifest covers the change's files and
  the main specs it touches; `agk`'s fingerprint has to cover both.
- [x] 7.5 Run `openspec validate autopilot-existing-change --strict` and `bash evals/_fixtures/test.sh`,
  and verify both pass.

## 8. Code review of the rebased branch, round 2

- [x] 8.1 The manifest command writes an `absent` line for a main spec that does not exist, in both skills
  and the design (D22).
- [x] 8.2 Move the scaffolds' manifest into `evals/_fixtures/plan-manifest.sh` and check in
  `evals/_fixtures/test.sh` that the skills and the script hold the same command and that an edited,
  removed or new main spec and an older manifest all differ.
- [x] 8.3 Add the eval case `autopilot-old-manifest`: an approve with a manifest of the change's files
  alone, the main spec removed after it, and the plan review runs. Run it and the cases whose scaffold
  changed, one run each; run `bash evals/_fixtures/test.sh` and `openspec validate
  autopilot-existing-change --strict`.
