---
worth: yes
added: 2026-12-14
---

# Bug: a bare `--` in `extra_args` disables agk's mandatory worker flags

agk puts its mandatory flags after the user's `extra_args` (claude provider applier: `--settings`,
`--setting-sources ""`, `--strict-mcp-config`; claude reviewer: `--restricted` settings; codex
reviewer: sandbox flags). A bare `--` in `extra_args` would end option parsing there if the harness
honours it, turning those flags into prompt text and dropping the sandbox or the read-only mode.
`CheckReviewerArgs` and `CheckProviderArgs` do not refuse it. Check how claude and codex parse `--`
and refuse it in both guards. Found by the plan review of `pi-applier-context-budget`, which refuses
it for pi.
