---
worth: later
added: 2026-12-14
---

# Follow-up: pi beyond the unsandboxed Ollama applier

`pi-applier-context-budget` adds pi only as an applier on Ollama, unsandboxed with explicit consent.
Left out: a sandbox for pi (`srt` from `@anthropic-ai/sandbox-runtime` around the whole process, or
Seatbelt with a localhost-only network), pi without a provider (cloud models through pi's own
credentials, which needs the user's `~/.pi/agent` or a copy of its auth), and a pi reviewer (needs a
harness-enforced read-only mode first).
