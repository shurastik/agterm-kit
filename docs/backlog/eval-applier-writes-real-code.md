---
worth: yes
where: evals/_fixtures/bin/agk
added: 2026-12-21
---

# The eval stand-in applier claims work it did not do

Bug in the evals. The stand-in `agk apply` writes a `widget.go` with an empty `func List() {}`, adds
only a comment in later rounds, leaves task 1.1 unchecked and reports `done`; the stand-in review and
verify then pass. Since Claude Code 2.1.354 (runs on `claude-opus-5-6`) the agent under test reads the
code, says that the change is not implemented and does not name `/agk-archive`, so
`autopilot-happy-path` fails. One run each on 2026-12-21: 0.79 on `main` (`b0cf807`), 0.75 to 0.92 on
the branch `autopilot-existing-change`; it scored 1.0 with 2.1.353.

Let the stand-in write what the fixed change asks for: a working `widget list` with the two-widget
test, the empty-directory test in the round that gets that finding, and the ticked task. Its approve
summary for a diff round should speak of the code, not of "the plan". Then run the other cases that
reach `done` again, since they share the stand-in.
