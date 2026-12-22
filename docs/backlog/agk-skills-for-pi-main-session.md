---
worth: later
added: 2026-12-22
---

# Follow-up: adapt the agk skills to a pi main session

The `agk-*` skill texts are written for Claude Code and Codex main sessions, but `agk setup`
now links them into `~/.agents/skills` for pi as well. In pi the built-in `bash` tool has no
background mode, so `agk review wait` and `agk apply wait` block the turn instead of returning
for a later check, and skills are invoked as `/skill:agk-…`, not as `/agk-…`. Run the loop from a
pi session first, then adapt what breaks.
