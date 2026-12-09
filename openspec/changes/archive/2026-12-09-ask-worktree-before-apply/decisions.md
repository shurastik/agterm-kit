# Decisions

These are the decisions the model took in place of the user during the `/agk-autopilot` run.

## D1 [impl] Autopilot takes over the change in progress
- Open: `/agk-autopilot` was invoked without an idea, while `/agk-propose` had already written `ask-worktree-before-apply` and its plan review was in round 2.
- Decision: continue this change from the plan review loop (step 2) under the autopilot rules: no revdiff pass, no questions, decisions logged here. The plan reviewer started by `/agk-propose` stays the plan reviewer of the run.
- Why: the invocation came right after the change was written, in the same session, and gave no other idea; starting a second change would duplicate it.

## D2 [impl] The applier runs in the current checkout
- Open: `[applier] worktree` resolves to false here, and the run has to choose where the applier works.
- Decision: the current checkout (`main` of the main checkout), started without `--worktree`.
- Why: `git status` shows nothing outside `openspec/changes/ask-worktree-before-apply/`, and no other change or applier is in flight here, which is the rule this change introduces.
