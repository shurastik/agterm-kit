---
worth: yes
added: 2026-12-17
---

# Bug: `agk finish` deletes the change's run artifacts with the worktree

In worktree mode the applier and the code reviewer keep their runs under the worktree's own
`.agk/` (`.worktrees/<change>/.agk/applies/<run>/`, `.agk/reviews/<run>/`). `agk finish` removes
the worktree, and with it every round report, `compactions.jsonl`, marker, review round and the pi
session log in `<run>/pi/sessions/`. After the merge nothing is left to analyse a run with: the pi
run of `pi-generation-loop-guard` (`20261217-174715`) could only be reconstructed from an outside
monitor log and Ollama's server log. Before removing the worktree, move its `.agk/applies/` and
`.agk/reviews/` runs into the main checkout's `.agk/` (keeping the run names, which are timestamps
and do not collide), or into a per-change archive dir; say in `agk finish`'s output where they went.
Found while analysing that run.
