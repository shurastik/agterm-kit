# Decisions

The decisions the model took in place of the user during the autopilot run.

## D1 [scope] No bound on the summary text itself
- Open: the idea asks to bound pi's summary "and/or" detect the loop.
- Decision: detect the loop and shrink the kept tail; leave the summary text to pi.
- Why: pi 1.10.0 passes no instructions or output limit from an extension to its summarizer; the only way would be to run the whole compaction from the extension (model call, pi runtime imports, credentials), a larger and more fragile change.

## D2 [scope] A loop ends the round as needs-human / compaction-loop, not blocked
- Open: the idea suggests ending the round as `blocked`.
- Decision: `needs-human` with `reason` `compaction-loop`.
- Why: `blocked` needs a planning artifact to fix; the autopilot would edit one and send it into the same bloated pi session, which loops again. The user has to decide (restart, raise `max_context`, split the work).

## D3 [scope] Loop rule: 3 compactions in a row at most 2 turns apart, or summary chars >= max_context
- Open: the thresholds of "compaction loop".
- Decision: the two rules of design D2.
- Why: the ctf loop compacted every 1-2 turns; the healthy games-tracker run did not; a summary of about N/4 tokens fills the room of the kept tail by itself.

## D4 [impl] Kept tail min(N/4, 8192), reserve N/4
- Open: the idea suggests reserve 16384 or N/4.
- Decision: keep reserve N/4 (trigger 3N/4 as specified), cap the tail at 8192.
- Why: changing the trigger shrinks the usable window; the tail alone gives the headroom after a compaction.

## D5 [impl] Run the applier in a worktree
- Open: the main checkout holds a foreign change: `BACKLOG.md`.
- Decision: run the applier in a worktree.
- Why: the applier must not mix its work with other uncommitted files.
