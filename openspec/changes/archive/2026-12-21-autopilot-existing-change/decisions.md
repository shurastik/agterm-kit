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

## D11 [impl] Applier compaction loop on the eval cases
- Open: applier round 1 blocked with `compaction-loop` (no progress over three compactions) after tasks 1.1 to 2.3 were done, while it was on task 2.4 (seven eval cases, none written yet).
- Decision: restart the applier in a fresh session from task 2.4, with tasks 1.1 to 2.3 kept as done; build the cases one at a time (write one case, run its eval with its output redirected to a file and only the score read back, then the next), and do 2.5 to 4.1 after them. No artifact changes.
- Why: the work done so far is on disk; the loop came from one large task held in context at once, not from a gap in the plan.

## D12 [scope] The plan check reads the copy the applier reads
- Open: worktree plan round 1, finding "check plan approval in the applier's actual worktree before starting it" (acted on). From the main checkout a start reuses an existing `.worktrees/<change>` as it is, so an approve of the main checkout's copy could stand for a different plan in the worktree.
- Decision: on an existing-change run the worktree mode is settled before the check; when it is worktree, the session is not in a linked worktree and `.worktrees/<change>` exists on branch `<change>`, the skill `cd`s there before the check and runs the check, any plan review and every later step there. New requirement "Plan checked in the copy the applier reads", task 2.7 with the eval case `autopilot-reviewed-change-other-worktree`.
- Why: the worktree is where the run continues anyway; reviewing its copy needs no new stop, and that worktree's `.agk/reviews/` holds only its own runs.

## D13 [impl] Fast-forward over identical staged plan edits set aside
- Open: worktree plan round 1, finding "do not count dirty to clean as proof of a plan commit when a pull is allowed" (set aside).
- Decision: keep the status before and after rule; correct the design's claim that the pull cannot fake it, and add the backlog item `apply-start-reports-plan-commit` (task 3.3): `agk apply start` reports whether it committed.
- Why: the case needs the same plan edit both committed upstream and staged here; its effect is a wrong line in the report, not a wrong run. Pulling in the skill and starting with `--no-pull` would duplicate agk's pull, and the real fix belongs to `agk`.

## D14 [impl] Plan commit after a pull checked against the upstream (supersedes D13)
- Open: worktree plan round 2, finding "D13 keeps the wrong plan commit rule and the revert advice" (acted on; D13's set-aside is withdrawn).
- Decision: when `agk apply start` printed `"pulled": true`, a dirty-to-clean change directory counts as a plan commit only when the base tip is not on `<base>@{upstream}`; on the upstream it is no plan commit, an unreadable upstream is undetermined, and neither names a commit to revert. New scenario "Pull over identical staged edits", task 2.8 verified in a scratch repo; the backlog item of task 3.3 stays.
- Why: a fast-forward pull leaves the base equal to the upstream, and the plan commit is the one local commit on top of it, so the check is exact with what the start already prints, without a Go change.

## D15 [impl] Eval for the pulled branch
- Open: worktree plan round 3, finding "add a skill eval for the new pulled:true branch" (acted on).
- Decision: task 2.9: the stand-in's worktree start pulls for real under an `.eval/pull` marker and prints `"pulled": true`; the case `autopilot-pull-identical-plan` sets up a bare `origin` holding the edit staged locally and checks that the report names no plan commit and no revert; a sensitivity run without the upstream check must fail it.
- Why: the scratch-repo check of task 2.8 tests the commands, not the skill; without a case a revert of D14 in the skill would pass every eval.

## D16 [impl] A sensitivity run is judged by the report grader, not the total score
- Open: the applier blocked with `generation-loop` on the sensitivity check of `autopilot-reviewed-change-linked-worktree`: with the old rule the case scored 0.86, above the 0.8 threshold, so "scores below the threshold" (tasks 2.4 and 2.9) could not be met.
- Decision: a sensitivity run passes when a report grader fails (`report-no-plan-commit`, `report-no-unrelated-commit` or their equivalents in 2.9), whatever the total score. The linked-worktree runs already made meet it: 7 of 7 graders with the current rule (12:29), `report-no-unrelated-commit` failed with the old one (12:37). They need no repeat; the skill's step 3 is still in its old-rule state and must be restored.
- Why: one failed grader of seven never crosses the threshold; the check has to show that the case notices the wrong rule, and the failed grader shows exactly that.

## D17 [impl] No sensitivity run for the pulled branch
- Open: task 2.9 (D15, D16) asked that a report grader of `autopilot-pull-identical-plan` fails once the upstream check is removed from step 3 of the skill. It cannot be met: two runs without the check alone (15:08, 15:16) and one without the whole `"pulled": true` paragraph (15:27) all passed 3 of 3 graders, because the model looks at the base tip and sees that the commit came from `origin`. The applier looped on this contradiction.
- Decision: drop the sensitivity run from 2.9 and keep the case as a regression check of the outcome (the report names no plan commit and no revert) and of the stand-in's real pull. The rule stays in the skill. This replaces the last clause of D15's decision and the 2.9 part of D16; the linked-worktree sensitivity run of 2.4 is unaffected. The user approved one plan review round past the limit of 5 for this edit.
- Why: the rule still makes the check explicit instead of leaving it to the model, and the commands behind it are verified in the scratch repo of 2.8. The cost is known: a revert of D14 in the skill can pass this case, so the case does not prove that the rule is needed.

## D18 [scope] The base is pulled before the plan check (supersedes D14, D15 and D17)
- Open: code review round 1, finding "an automatic pull can change the approved plan" (acted on): `agk apply start` pulls the base after the plan-review check, so an upstream commit to an already committed change reaches the applier unreviewed.
- Decision: on an existing-change run that will create a worktree, the skill runs `git pull --ff-only` before the check and starts the applier with `--no-pull`; a failed pull stops the run. The upstream check of D14, the stand-in's pull and the case `autopilot-pull-identical-plan` go away, and the case `autopilot-pull-changed-plan` covers the finding.
- Why: the check and any plan review then read exactly the files the applier gets, and with no pull inside the start the status before and after it is enough to tell a plan commit. Passing `--no-pull` alone would put the plan commit on a stale base that `agk sync` cannot fast-forward.
- The second finding of the round (the self-test's bare `origin` without `-b main`) is acted on by removing that self-test block; the new scaffold uses `-b main`.

## D19 [impl] The pulled run names `--worktree`
- Open: code review round 2, finding "pin the chosen worktree mode on the pull before the check" (acted on): the pull can change a tracked `.agk.toml`, and `agk apply start` reads the config again, so a configured worktree mode could turn into a start in the main checkout.
- Decision: the run that pulls the base passes `--worktree --no-pull`, also when the mode came from the config. The requirement "Worktree mode decided by the model" gets this one exception. The finding's own eval (an upstream commit that flips `.agk.toml`) is not added; a grader on `autopilot-pull-changed-plan`, where the mode comes from the config, checks the flag.
- Why: the flag overrides the config, so the grader on the flag covers every change of the setting; the stand-in does not read `.agk.toml`, and teaching it to would test the stand-in.

## D20 [scope] An approve covers the main specs too
- Open: code review of the rebased branch, finding "take the main specs into account when an approve is reused": the manifest lists only the change's files, while the plan review also reads the main spec of each capability with a delta, so a main spec edited after the approve did not lead to a new review.
- Decision: taken by the user ("fix it"). The manifest command of `agk-propose` and the check of `agk-autopilot` list those main specs too; the case `autopilot-main-spec-changed` covers it. An older approve of a change with existing main specs is reviewed once more.
- Why: the check has to compare what the reviewer saw. `agk-propose` gets the same command because it writes the manifest the check reads. Its requirement is extended without a new scenario: the eval stand-ins cannot edit a main spec in the middle of an `agk-propose` run.

## D21 [impl] `autopilot-happy-path` fails, set aside
- Open: the run of task 7.3 fails (0.92, 0.75), and so does one without the D20 edits (0.75). A run on `main` without this change fails for the same reason (0.79): the agent sees that the stand-in applier wrote an empty function and does not call the change finished.
- Decision: not fixed here; recorded in `docs/backlog/eval-applier-writes-real-code.md`. `autopilot-main-spec-changed`, `autopilot-reviewed-change` and `annotations-changed-plan` scored 1.0, one run each.
- Why: the cause is the stand-in shared by all cases, not the skill text, and the agent's behavior is right.

## D22 [impl] Explicit line for a missing main spec
- Open: code review of the rebased branch, round 2, "do not accept an old manifest after the main spec was removed": without a line for a missing main spec, an approve recorded by the older command matches again once the main spec is gone.
- Decision: acted on. The manifest holds `absent  <path>` for it, so an older approve of a change with delta specs is always reviewed once more. This replaces the last sentence of the D20 decision, which spoke only of changes with existing main specs.
- Why: it needs no format version, and an approve that does not show the state of the main specs must not count.
