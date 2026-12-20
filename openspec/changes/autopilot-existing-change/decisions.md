# Decisions

The decisions the model took in place of the user during this `/agk-autopilot` run. The entry form
(first word of the argument), the check living in the skill and the backlog item for a plan-round
fingerprint in `agk` were settled with the user in the exploration before the run and are not
listed here.

## D1 [impl] Change name
- Open: the idea gives no change name.
- Decision: `autopilot-existing-change`.
- Why: it names what the change adds (an existing change as the autopilot's input) and is not taken.

## D2 [scope] Only the latest plan review run of the change counts
- Open: several plan review runs of the change may exist; an older one may have approved the same files a newer one did not.
- Decision: the skip relies only on the latest plan run of the change (`sort -V` over `.agk/reviews/`); a newer run without an approve of the current files means the plan review runs again.
- Why: a newer run that did not approve is the latest word on the plan; trusting an older approve would skip findings the reviewer raised since.

## D3 [scope] `agk-propose`'s handoff stays `/agk-apply <change>`
- Open: `agk-propose` could also name `/agk-autopilot <change>` as a next step.
- Decision: leave `agk-propose` unchanged; README documents `/agk-autopilot <change>` instead.
- Why: the propose-workflow spec requires exactly one named next step; changing that is a separate choice for the user, not needed to stop the repeated plan review.

## D4 [scope] Resume covers the plan stage only
- Open: an existing change may also have an earlier applier or code review run.
- Decision: an existing-change run picks up only the plan review; it starts the applier as for a new change.
- Why: the problem is the repeated plan review after `/agk-propose`; resuming an implementation in flight is a different, larger change.

## D5 [impl] Skipped review in the report as its own requirement
- Open: the report of a skipped plan review could be written into the existing "Final report and stop before archive" requirement.
- Decision: a separate ADDED requirement "Skipped plan review reported".
- Why: the modified requirement text exceeds 500 characters and fails `openspec validate --strict`; an existing requirement is not trimmed to fit.

## D6 [impl] Run the applier in a worktree
- Open: the checkout holds `openspec/changes/worker-false-needs-human/`, another change's untracked files.
- Decision: run the applier in a worktree.
- Why: another run's change is in the main checkout; the worktree keeps the applier's work apart from it.

## D7 [impl] Decisions of a skipped review written after `agk apply start`
- Open: plan round 1, finding "decisions after a skipped review never reach the code review in a worktree" (acted on). The reviewer suggested a code review based on the plan commit's parent, or an extra round that reads `decisions.md` whole.
- Decision: on a skipped plan review, `decisions.md` and step 1's entries are written only after `agk apply start`, in the checkout the applier works in.
- Why: the file is then outside the plan commit and inside the code review's diff, with no change to `agk` or to the code review base, and no extra reviewer round.

## D8 [scope] A set-aside approve does not skip the plan review
- Open: plan round 1, finding "approved.sha may belong to an older round of the same run" (acted on): the check now requires the last round to approve with no findings, and `approved.sha` to equal that round's `pending.sha`; an `agk-propose` approve whose findings the user set aside still has findings.
- Decision: such an approve does not skip; the plan review runs again.
- Why: the user's set-aside lives only in that session's chat, not on disk; reviewing again is the safe side.

## D9 [impl] A plan commit is told apart by `git status` before the start
- Open: plan round 2, findings "the worktree eval fails on an empty plan commit" and "the report assumes a plan commit was always made" (both acted on). `agk apply start` prints no field saying whether it committed.
- Decision: `git status --porcelain -- openspec/changes/<change>` in the checkout the start runs in, right before and right after `agk apply start`: dirty before and clean after is a plan commit, anything else is none, and the report then says no plan commit was made and names no commit to revert (plan round 3 finding "a dirty plan directory does not mean a commit when the worktree is reused", acted on: a status before the start alone was not enough). The stand-in skips an empty plan commit like the real `agk`.
- Why: it needs no change to `agk`, and it does not depend on the plan commit's subject, which the stand-in already writes differently.

## D10 [impl] The stand-in reproduces a reused worktree
- Open: plan round 4, finding "the linked-worktree eval does not reproduce the reuse branch" (acted on).
- Decision: the stand-in's `apply start` gains the reuse branch (no pull, no commit, the current worktree's path), the case runs with the `worktree` marker, and a one-off sensitivity run with the old before-only rule must fail it.
- Why: without the reuse branch the case passes with either rule and proves nothing.
