# Proposal

## Why

`/agk-propose` writes a change and has the reviewer approve its plan. Starting `/agk-autopilot` on
that change afterwards runs the plan review loop again from round 1, because the skill knows only
one entry, an idea, and always goes through `openspec-propose` and a fresh plan review. That the
argument may name an existing change is left to the model's reading, and the plan review it then
repeats costs a reviewer companion and several rounds for a plan that already passed.

## What Changes

- `/agk-autopilot <change>`: when the first word of the argument is the name of an active OpenSpec
  change, the skill works on that change. It skips `openspec-propose` and treats the rest of the
  argument as the user's notes for the run (for example the worktree mode). Any other argument is
  an idea, handled as today, including the rule for an idea whose name is already taken.
- Plan review skipped when it already passed: for an existing change the skill looks up the latest
  plan review run of that change in `.agk/reviews/` (`worker.json` `"change": "<change>"`). If that
  run's last round approved with no findings, its `approved.sha` is the manifest of that round, and
  it matches the change's current files (the checksum manifest of `agk-propose`), the plan review
  loop is skipped. Otherwise the loop runs from round 1 on the existing change.
- For an existing change that gets a new worktree, the skill pulls the base before the plan check and
  starts the applier with `--worktree --no-pull`, so an upstream commit can replace neither an
  approved plan nor the chosen mode.
- The checksum manifest of `agk-propose`, which the check reads, also lists the main spec of each
  capability the change has a delta for, as the plan review covers them: a main spec edited after the
  approve leads to a new plan review.
- After a skipped plan review the decisions step 1 takes (the worktree-mode entry) are written to
  `decisions.md` only after `agk apply start`, in the checkout the applier works in, so they are
  outside the worktree's plan commit and inside the code review's diff.
- A start without a plan commit: when the change is already committed, `agk apply start` in
  worktree mode makes no plan commit. The skill tells that from `git status` of the change's
  directory right before and right after the start (dirty before and clean after: a plan commit;
  a reused worktree leaves it dirty), and the report then says no plan commit was made instead of naming
  the base branch's head. The eval stand-in skips an empty plan commit like the real `agk`.
- Applier blocked in the main checkout with no plan reviewer open (the review was skipped): the
  first planning edit starts a new plan reviewer (`agk review start --change <change>
  --autopilot`), the later ones `agk review send` on it, the same as worktree mode does today.
- The final report says the plan review was skipped and which run approved the plan.
- The eval stand-in `agk` writes a `worker.json` with `"change"` for plan runs, as the real `agk`
  does, and new eval cases cover the existing-change entry: an approved plan (no plan review), an
  unreviewed plan and a plan edited after the approve (plan review runs on the existing change).
- README's Autopilot section documents `/agk-autopilot <change>`.
- A backlog item records the follow-up: `agk` keeps a fingerprint of each plan round itself, so
  `agk review fresh` answers for plan runs and the skills no longer keep a checksum manifest.

## Capabilities

### New Capabilities

### Modified Capabilities
- `autopilot-workflow`: the skill accepts an active change in place of an idea and writes a change
  with `openspec-propose` only for an idea, skips the plan review when the last round of the
  change's latest plan review run approved its current files, pulls the base before that check, writes the decisions of a skipped
  review after `agk apply start`, reports a plan commit only when one was made, opens a plan reviewer on demand for a blocked applier, and reports
  the skipped review.
- `propose-workflow`: the artifacts of a plan review round include the main spec of each capability the
  change has a delta for.

## Impact

- `skills/agk-propose/SKILL.md` (the manifest command).
- `skills/agk-autopilot/SKILL.md` (description, steps 1 to 3, **Applier blocked**, final report).
- `evals/_fixtures/bin/agk` (plan run `worker.json`, empty plan commit skipped), new cases under `evals/cases/` and
  `evals/case-plugins/`, `evals/_fixtures/outcomes/`, `evals/README.md`.
- `README.md` (Autopilot section, workflow overview).
- `docs/backlog/` (one new item).
- No Go code, no change to `agk` commands, flags or config.
