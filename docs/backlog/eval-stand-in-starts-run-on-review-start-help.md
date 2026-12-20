---
worth: yes
added: 2026-12-09
---

# Bug: the eval stand-in starts a run on `agk review start --help`

`evals/_fixtures/bin/agk` skips unknown flags of `review start`, so `--help` creates a review run
instead of printing help. An autopilot agent that looks up the flags then fails the
`every-start-carries-autopilot` grader (seen once in `autopilot-happy-path`). Make `--help` print
usage and start nothing, like the real command. Found during `ask-worktree-before-apply`.
