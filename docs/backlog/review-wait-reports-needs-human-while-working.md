---
worth: yes
added: 2026-12-20
---

# Bug: `agk review wait` reports `needs-human` / `no-output` while a codex reviewer is still working

In the workspace plan review `migrate-backlogs-to-docs-backlog` (run `.agk/reviews/20261220-103913`)
`agk review wait` returned `{"status":"needs-human","reason":"no-output"}` three times, in rounds 1
and 2, while the codex companion was visibly busy ("Working (2m 20s)", running shell checks). Each
time a second `wait` later returned `completed` with a normal `review.json`. No question or
permission prompt was ever open. `wait` should keep waiting while the agent status is active (or
the screen shows a running turn) instead of treating a not-yet-written output as a human gate.
Found during that review.
