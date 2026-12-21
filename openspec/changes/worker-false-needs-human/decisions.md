# Decisions

These are the decisions the model took in place of the user during this autopilot run.

## D1 [scope] Repeated review wait included
- Open: the idea asks to fix the false `idle` and mentions that every repeated wait returns at once; whether the repeat guard of `agk apply wait` should come to `agk review wait` in this change was left open.
- Decision: include it (`rounds/<k>/needs-human.json` for reviews, blocking repeat).
- Why: the autopilot skill relies on a repeated wait blocking; for reviews it returned at once and spun (21 times in games-tracker), so the fix is incomplete without it.

## D2 [scope] Screen confirmation instead of the status event's `previous`
- Open: the idea offers two ways to confirm a codex `idle`: the screen, or the `previous` field of the status event.
- Decision: the screen (two identical reads, no dialog, no `esc to interrupt`).
- Why: the screen is already read for codex (settler); events need a run id, a cursor and an event ring that still holds the event (design.md, decision 1).

## D3 [scope] Unreadable screen keeps the old rule
- Open: what a codex `idle` means when the screen cannot be read.
- Decision: it counts as a turn end, as today.
- Why: a real turn end must never hang until the timeout; an unreadable screen usually means the companion is going away, which the next wait reports as `cancelled`.

## D4 [impl] Report path rule in the common applier rules
- Open: the idea puts the report path rule in the applier rules; whether only pi or every harness gets it, and whether it carries the absolute run dir.
- Decision: a relative rule (`report.json` next to the prompt the latest kickoff named) in the common rules for every harness, plus a pi notes line.
- Why: every harness can compact; the claude rules file must stay byte-identical to `apply.Rules()`, so no per-run templating there.

## D5 [impl] Run the applier in a worktree
- Open: foreign paths in the checkout: `openspec/changes/autopilot-existing-change/`.
- Decision: run the applier in a worktree.
- Why: the other change's untracked files must stay out of this change's diff and review.

## D6 [scope] Same closed-companion race in the repeated apply wait
- Open: code review round 1 ("Перечитайте результат перед возвратом cancelled") found that the new
  repeated review wait prints `cancelled` over an output written just before the companion closed. The
  older repeated apply wait (`holdRepeated`) has the same race with `report.json`.
- Decision: fix the review side in this change; leave the apply side alone and file it as
  `docs/backlog/repeated-apply-wait-loses-report-when-companion-closes.md`.
- Why: the apply side is existing code that this change only refactored, and its requirement is not
  part of this plan.
