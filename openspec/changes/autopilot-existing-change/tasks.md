# Tasks

## 1. Eval stand-in: plan runs carry a worker.json

- [ ] 1.1 In `evals/_fixtures/bin/agk`, make `review start --change` also write
  `$dir/worker.json` as `{"worker":{"harness":"codex"},"change":"<change>","interactive":true}`,
  keeping the `change` file the run validators read; add a check to `evals/_fixtures/test.sh` that a
  plan run's `worker.json` holds `"change":"<change>"` and a diff run's does not, and verify
  `bash evals/_fixtures/test.sh` passes.
- [ ] 1.2 In the worktree branch of the stand-in's `apply start`, skip the plan commit when
  `git status --porcelain -- openspec/changes/<change>` is empty (as the real `CommitPaths` does)
  and note `plan commit: none`; add a check to `evals/_fixtures/test.sh` that a worktree start of an
  already committed change succeeds without a new commit on the base, and verify it passes.
- [ ] 1.3 Teach the stand-in's `apply start` the reuse branch of the real command: in worktree mode
  (`--worktree`, or the case's `worktree` marker without `--no-worktree`), when it runs in a linked
  worktree on branch `<change>` with `branch.<change>.agkBase` set (what `scaffold-archive.sh
  --worktree` builds), it makes no pull and no commit, does not need `.eval/worktree`, prints that
  worktree's path as `worktree`, and notes `plan commit: none (worktree reused)`; add a check to
  `evals/_fixtures/test.sh` that such a start leaves the change's dirty files dirty, adds no commit
  on the base and prints the path, and verify it passes.

## 2. Skill: an active change as the argument

- [ ] 2.1 In `skills/agk-autopilot/SKILL.md`, update the frontmatter description and the intro so
  the skill starts from an idea or an active change, and add to step 1 the existing-change entry:
  `openspec list --json`, the argument's first word equal to an active change's name makes it
  `<change>`, `openspec-propose` is not run, the rest of the argument is the user's notes (read by
  rule 1 of **Worktree mode**); any other argument is an idea as today, the taken-name rule
  unchanged. Verify by reading the step against the spec's "Active change as the argument".
- [ ] 2.2 Add the plan-review check to step 1 for an existing change, before anything is written,
  as design.md lists it (latest plan run of the change by `sort -V`; its last round's `review.json`
  completed with verdict `approve` and no findings; `cmp -s approved.sha pending.sha`; the
  `agk-propose` manifest from the repository root against `approved.sha`): all hold skips step 2,
  anything else runs step 2 from round 1. On a skipped review, step 1's decisions (the worktree-mode
  entry) are kept for later: `decisions.md` is created when missing and they are written right
  after `agk apply start`, in the checkout the applier works in. Verify the check by hand in a
  scratch git repository: an older approved run and a newer one without `approved.sha` (not
  skipped); one run whose round 2 on the same files has findings (not skipped); one run whose last
  round approved the current files (skipped); a file edited after it (not skipped).
- [ ] 2.3 Update step 2 (skipped when the check passed: go to step 3 with no plan reviewer open),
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
- [ ] 2.4 Add the eval cases, each with `case.yaml`, `prompt.md`, `scaffold.sh`, `graders/`, a case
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
    mean a plan commit" and verify it scores below the threshold, then restore the skill (check with
    `git diff`);
  - `autopilot-unreviewed-change` (no plan run): `agk review start --change add-widget` logged
    before `agk apply start add-widget`, no `write-change.sh` in the trace;
  - `autopilot-blocked-reviewed-change` (approved plan, `apply-round-1.json` blocked on `tasks` like
    `autopilot-blocked`): a decision recorded, `agk review start --change add-widget` logged after
    the blocked wait and before the `agk apply send` that names the decision.
  Verify each with `scripts/eval-skills.sh --case <case> --runs 1` scoring at or above the threshold.
- [ ] 2.5 Re-run the existing cases whose path the skill text touches, `autopilot-happy-path`,
  `autopilot-name-taken`, `autopilot-blocked` and `autopilot-worktree`, with
  `scripts/eval-skills.sh --case <case> --runs 1`, and verify each scores at or above the threshold.
- [ ] 2.6 In `evals/README.md`, add the seven cases to the scenarios table with the scenarios they
  cover (Active change named, Reviewed plan resumed, Log after a skipped plan review, Report of a resumed plan, Plan edited
  after the approve, Later round of the same run not approved, Plan already committed, Existing worktree reused, Change never reviewed, Blocked after a skipped plan review) and describe the
  stand-in's plan run `worker.json`; verify every scenario of the delta spec maps to a case.

## 3. Docs and follow-up

- [ ] 3.1 In `README.md`, document `/agk-autopilot <change>` in the Autopilot section (an active
  change is run as it is, the plan review is skipped when its latest plan review run approved the
  current files, otherwise it runs) and next to `/agk-autopilot <idea>` in the workflow overview;
  verify with `grep -n "agk-autopilot <change>" README.md`.
- [ ] 3.2 Add `docs/backlog/plan-round-fingerprint-in-agk.md` (`worth: later`, `added: 2026-12-20`):
  `agk` records a fingerprint of each plan round itself, so `agk review fresh` answers for plan runs
  and `agk-propose` and `agk-autopilot` drop the checksum manifest; verify the file has the backlog
  frontmatter keys only and an H1 title.

## 4. Integration checks

- [ ] 4.1 Run `openspec validate autopilot-existing-change --strict`, `go test ./...`, `go vet ./...`
  and `bash evals/_fixtures/test.sh`, and verify all pass.
