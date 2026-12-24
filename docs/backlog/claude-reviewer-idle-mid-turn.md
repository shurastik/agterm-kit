---
worth: yes
where: internal/review/decide.go
added: 2026-12-24
---

# Bug: a claude reviewer's `idle` in the middle of its turn gives a false `needs-human`

`agk review wait` takes a claude reviewer's `idle` status as the end of its turn without a check. On
2026-12-24 the plan reviewer of `wait-out-usage-limit` (`claude:opus`, Claude Code 2.1.358, run
`20261224-184331`) read `idle` about 1 m 45 s into round 1 while its screen showed the turn still
running (`esc to interrupt`). The wait printed `needs-human` / `no-output`; a second wait got the
valid output file minutes later. The change `worker-false-needs-human` fixed the same for codex only,
by confirming the `idle` on the screen, and its spec says that a claude reviewer keeps the bare rule
("Claude reviewer keeps the idle rule"). What sets the `idle` is not known: agk's own reviewer hooks
set only `active`, `completed` and `blocked`.

Confirm a claude reviewer's `idle` like codex's (claude shows the same `esc to interrupt`), or do not
count its `idle` at all, because its own `Stop` hook reports `completed`.
