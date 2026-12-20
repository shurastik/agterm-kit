---
worth: later
added: 2026-12-06
---

# Follow-up: notice a live switch of an Ollama applier to auto mode

A user can switch a running Ollama applier to auto mode in its companion (Shift+Tab). Its safety
classifier then goes to the same local model and times out, so every tool call stalls. `agk apply
wait` could notice it (the agent status or the screen) and report it as `needs-human` with its own
reason. Out of scope of `ollama-applier-overnight`.
