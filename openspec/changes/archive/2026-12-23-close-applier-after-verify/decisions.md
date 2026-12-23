# Decisions

The decisions the model took in place of the user during the unattended run.

## D1 [scope] The rule covers both skills
- Open: the user said the main session should close the applier after verify, without naming the manual loop or the autopilot.
- Decision: change both `agk-apply` and `agk-autopilot`; a stopped autopilot run still closes nothing.
- Why: the user does not use the applier after verify in either mode, and a stopped run has not passed verify.

## D2 [scope] What counts as a successful verify
- Open: the idea does not say what to do with WARNINGs or code that changed while verify ran.
- Decision: close at 0 CRITICAL with nothing left to send to the applier and `agk review fresh` true.
- Why: it is the condition the autopilot already ends on; anything less can still need the applier.

## D3 [impl] Skill text only, no Go change
- Open: `agk` could close the applier itself or allow a new start on a finished change.
- Decision: change skills, evals and docs only; a problem found after the close is fixed in the main session.
- Why: `agk` does not see verify, and `agk apply close` already does the work.

## D4 [impl] Run the applier in the current checkout
- Open: `[applier] worktree` is false; `git status` shows no foreign paths, only `openspec/changes/close-applier-after-verify/`.
- Decision: run the applier in the current checkout.
- Why: there is no other work in the checkout to keep apart.

## D5 [impl] Eval failures caused by the stand-in applier set aside
- Open: `closes-applier-after-verify` failed in 2 of 3 runs of `autopilot-happy-path` with the new skill (case score 0.81), because the stand-in applier writes an empty `List()` and the agent stops the run as not implemented before it closes anything. The run on the old skill (task 1.3) failed for the same outside reason, and so did a control run of `autopilot-verify-critical` on the old skill, so there is no clean failing model run for the old text.
- Decision: do not fix the stand-in here; it is the backlog item `eval-applier-writes-real-code`, which gets today's scores. The evidence for this change is `autopilot-verify-critical`: with the first grader 3 of 3 runs passed; with the pattern tightened after code review round 1, 2 of 3 passed, and the third ended without naming `/agk-archive`, so as an unfinished run. The failing side is covered by the log checks in `evals/_fixtures/test.sh`, which reject a run that never closes the applier.
- Why: the failure is older than this change and touches every case that shares the stand-in.
