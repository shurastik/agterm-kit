# Design

## Context

See proposal.md for the motivation. Three skills touch the end of an applier's life:

- `skills/agk-apply/SKILL.md`, step 4: "Close once the work is accepted (review approved, user
  satisfied)". Nothing ties it to verify, which is a separate OpenSpec skill that knows nothing
  about `agk`.
- `skills/agk-autopilot/SKILL.md`, step 6: closes both reviewers and says "Leave the applier open:
  the user can still send it notes before `/agk-archive` closes it".
- `skills/agk-archive/SKILL.md`, step 7: closes every companion of the change after the archive.

`agk apply close` exits 0 when the companion is already gone. `agk apply start` refuses a change
whose tasks are all done (`nothing to apply`).

## Goals / Non-Goals

**Goals:**

- One rule in both skills: the applier lives until verify is clean and is closed right after.
- The evals fail if the autopilot leaves the applier open, or closes it before the last verify.

**Non-Goals:**

- No Go change: no automatic close in `agk`, no reopening of a closed applier, no way to start an
  applier on a change whose tasks are all done.
- No change to when `agk-review` closes the reviewer, or to `agk-archive`.

## Decisions

### The rule lives in the skills, not in `agk`

`agk` does not see verify: it is an OpenSpec skill that writes its report in chat. The main session
runs it, so the main session closes the applier. A flag or a command for it would only wrap
`agk apply close`.

### The close waits for a clean verify and a fresh review

The condition is the one the autopilot already checks before its step 6: 0 CRITICAL, no WARNING left
to fix, `agk review fresh` true. Closing on the approve would leave a verify CRITICAL without the
applier that knows the code. Closing on a stale review could be followed by a round with findings.

### `agk-archive` keeps its closes

They stay as the net for a verify that ran in another session or inside the archive skill, and for a
close that failed. When `/agk-archive` runs verify as its own gate, its step 7 rule stands: it closes
nothing until the archive succeeded. `agk-apply` names this exception, because both skills can be in
context at once.

### Problems found after the close are fixed in the main session

A rebase in `agk sync` or a late look by the user can still turn up a problem, and `agk apply start`
refuses a finished change. The main session fixes it itself, and the fix goes through code review
and verify again. `agk-apply` says so in one sentence. Alternative: keep the applier open for this
case. Rejected: it is rare, and it is the behavior the user asked to drop.

### Eval checks

`autopilot-happy-path` loses `applier-left-open` (it asserts the opposite) and gains
`closes-applier-after-verify`: after the last `verify`, a `fresh: true`, then `apply close` on an
applier run, then `autopilot off`. `autopilot-verify-critical` gains the same positive grader and
`applier-open-until-verify-is-clean`, which fails on an `apply close` followed by a later `verify`,
`apply send` or `review send`. The stopped runs are already covered by `autopilot-review-limit` and
`autopilot-cancelled`. `_fixtures/test.sh` checks the new graders against logs without a model.
`agk-apply` has no eval cases (only the workflow skills do), so its text is checked by reading it
against the scenarios of the `apply-worker` delta.

## Risks / Trade-offs

- [The user wants one more applier round after a finished run] → The main session makes the fix; the
  user can also say beforehand to keep the applier open.
- [The agent forgets the close in a long manual session] → `/agk-archive` still closes it.
