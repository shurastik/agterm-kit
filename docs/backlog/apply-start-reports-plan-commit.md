---
worth: later
added: 2026-12-21
---

# Follow-up: `agk apply start` reports whether it made a plan commit

The autopilot infers the plan commit from `git status --porcelain -- openspec/changes/<change>`
before and after `agk apply start`. `agk apply start` should report in its stdout whether it made a
plan commit (and its id), so the autopilot stops inferring it.
