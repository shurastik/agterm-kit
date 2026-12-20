---
worth: later
added: 2026-12-17
---

# Follow-up: `agk apply send` cannot interrupt a running turn

`agk apply send` waits for the worker's turn to end (600 s by default), then types the kickoff line.
A pi applier stuck in one endless response never ends its turn: in the ctf run `20261216-170858`
two sends timed out after 10 minutes each and rolled `round` back from 2 to 1, and only the user's
Esc in the companion unblocked it. Add `agk apply send --interrupt`: a flag file in the run dir that
agk's pi status extension checks on `message_update` and answers with `ctx.abort()`, after which
the send types the line as usual. Found while monitoring that run.
