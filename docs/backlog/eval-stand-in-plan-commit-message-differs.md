---
worth: yes
added: 2026-12-09
---

# Bug: the eval stand-in's plan commit message differs from the real one

`evals/_fixtures/bin/agk` commits the plan in worktree mode as `chore(openspec): plan <change> (agk
apply start)`, while `agk apply start` uses `docs(openspec): plan <change>` (`planCommitMessage` in
`internal/cli/worktree.go`). `evals/_fixtures/test.sh` pins the stand-in's text. Align both with the
real message and check the graders of `autopilot-worktree`. Found during
`ask-worktree-before-apply`.
