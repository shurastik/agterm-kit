---
worth: later
added: 2026-12-14
---

# Follow-up: the agk skills do not mention the pi applier

`skills/agk-apply/SKILL.md` describes the applier as "claude by default, or codex". After
`pi-applier-context-budget` it can also be pi (`pi@ollama:<model>`, with
`[applier] unsandboxed = true`). Say so in the skill, including that a pi applier is unsandboxed and
that the session must not set the consent for the user. Found during `pi-applier-context-budget`.
