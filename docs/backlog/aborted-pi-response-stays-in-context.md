---
worth: later
added: 2026-12-17
---

# Follow-up: an aborted pi response stays in the session context

When a pi turn is aborted, the aborted assistant message is dropped from the messages pi sends to
the model (the extension's `context` hook), but it stays in the session file, so pi's context
estimate still counts it and a compaction summarizes it. In the ctf run `20261216-170858` one of
932,772 characters after a 9-hour repetition loop, recorded with usage 0, made the next round
start with a compaction that fit only because the Ollama runner had a 262K context. Strip or
truncate aborted responses from the session file itself (or from the compaction summary), so a
loop's text never reaches the model or the summary again. Found while monitoring that run.
