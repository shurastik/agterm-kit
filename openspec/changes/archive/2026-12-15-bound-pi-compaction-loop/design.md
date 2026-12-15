# Design

## Context

agk writes a pi applier's whole configuration into `<run>/pi/` (`piConfig` in `internal/cli/pi.go`):
`models.json` with the context window N, `settings.json` with `compaction.reserveTokens` and
`compaction.keepRecentTokens` both N/4, and the status extension `agk-status.ts` (the asset
`assets/pi-status-extension.ts` with the agk executable substituted for `__AGK__`). pi loads only
that extension (`--no-extensions -e <run>/pi/agk-status.ts`), in the interactive companion and in
the headless rounds outside agterm.

pi 1.10.0 compacts when the context passes `contextWindow - reserveTokens`. It summarizes everything
older than the kept tail, merging the previous summary into the new one (no output limit), and the
next context is: system prompt + summary + kept tail. Its extension API offers
`session_before_compact` (cancel, or supply a whole compaction), `session_compact` (after a
compaction, with the saved entry: `summary`, `tokensBefore`), `turn_end`, and on the handler
context `abort()`. `pi.exec` runs a command and returns its stdout and exit code.

## Goals / Non-Goals

Goals:
- More room after a compaction, so a healthy run compacts less often.
- A run caught in a compaction loop ends its round within a few compactions, with an outcome that
  names the cause, instead of running all night.

Non-Goals:
- Bounding or rewriting pi's summary text. pi 1.10.0 gives an extension no way to pass instructions
  or an output limit to its own summarizer; supplying a whole compaction would mean calling the
  model from the extension, which then needs pi's runtime modules and the provider credentials.
- Fixing pi's duplicated `<read-files>` block (upstream; `BACKLOG.md`).
- Claude and codex appliers.

## Decisions

### D1 Kept tail = min(N/4, 8192), reserve stays N/4

The trigger stays at 3N/4, as the `pi-applier` spec documents. The tail is what pi keeps verbatim
after a compaction; a larger tail only moves the next trigger closer. 8192 tokens is the tail the
smallest window (32768) already gets, which the existing spec shows to be workable. For N=60000 the
context after a compaction drops by about 6.8k tokens (15000 -> 8192), for N=75000 by about 10.5k.
Alternatives: a larger reserve (earlier trigger) shrinks the useful window instead; a tail of N/8
scales down too far for 32768.

`keepRecentTokens` is a target, not a hard bound: pi cuts between whole messages and keeps a tool
result with its tool call, so a large last tool result keeps a larger tail (a 64000-character
result keeps about 16k tokens). agk sets only the value; the loop detection of D2 covers the case
where that leaves too little room.

### D2 The extension reports, agk decides

The extension stays a thin adapter: it counts `turn_end` events since the last compaction,
remembers the text of the last `input` event that names a round prompt (`rounds/<k>/prompt.md`),
and, on `session_compact`, runs `agk apply hook compaction <run> <turns> <summary-chars>
<kickoff>` with `pi.exec` (argv, no shell) and awaits it. The decision lives in Go (`internal/apply`), where it is unit tested like every
other outcome rule; the TypeScript has no test runner in this repo. The run directory reaches the
extension the way the agk path does: `piConfig` substitutes a second placeholder, `__AGK_RUN__`,
JSON-encoded.

The hook:
- takes the round k from the kickoff text, with the same exact match the claude turn hooks use
  (`kickoffRound`: the trimmed text is exactly `Read <run>/rounds/<k>/prompt.md and follow it.`),
  never from `<run>/round`: `agk apply send` publishes round k+1 (`initRound`) before it waits for
  round k's turn to end, so a compaction that finishes round k while a send waits would land in
  k+1. Text that is not a kickoff line of this run makes the hook record nothing and print nothing;
- appends `{"turns":T,"summary_chars":S}` to `<run>/rounds/<k>/compactions.jsonl`;
- decides a loop from the round's records and the run's `max_context` N (from `worker.json`):
  the last 3 records each have `turns` <= 3 and their `summary_chars` do not decrease (each
  at least the one before it), or the newest has `summary_chars` >= N (about N/4
  tokens at 4 characters a token: the summary alone fills the room the tail is kept for). Without
  `max_context` only the first rule applies;
- on a loop writes `<run>/rounds/<k>/compaction-loop` (a small JSON object naming the rule) and
  prints `stop`; otherwise prints nothing;
- always exits 0 and never fails pi: a missing or bad run dir prints nothing.

Numbers: in the ctf run the loop compacted every 1-2 turns; in the healthy games-tracker run
compactions were several turns apart. This change's own first pi applier run (75000, round 1 of
`20261215-083444`) looped for two hours without writing a file: from its sixth compaction on they came 4, 3, 3, 3, 5,
3, 3, 3, 1, 2, 1, 1, 1 turns apart, every turn re-reading whole files. A limit of 2 would have
stopped it only after 1 h 40 min, a limit of 3 after about 50 minutes. The turn limit alone is not
enough: change `keep-mac-awake-during-runs`'s pi applier (75000, `20261215-065742`) finished all
its tasks, yet three of its compactions came 3, 3 and 2 turns apart; there the model shrank its
summary at the third (52155, 55304, then 25336 characters) and the run recovered (10, 5, 17 turns
after). In both loops the summary grew at every compaction (42361, 44493, 45948 at the point a
limit of 3 fires; 7k to 95k in the ctf run). So a loop also needs a summary that does not shrink. Three in a row at <= 3 turns stops a loop after about nine
turns and two wasted summaries more than now, and does not fire on one large file read.

### D3 On `stop` the extension aborts; the wait reports `compaction-loop`

The extension calls `ctx.abort()` when the hook printed `stop`: pi stops the current operation,
settles, and the status extension sets `completed` as for any turn end. `agk apply wait` (and the
inline round's outcome) for a round with no report and a `compaction-loop` marker prints
`needs-human` with `reason` `compaction-loop`: a report, if the applier wrote one, still decides
first. The companion stays open: the user reads the session and decides (close it and restart the
change in smaller rounds, raise `max_context`, or send a note). Alternatives: `blocked` with an
`artifact` (the autopilot would then edit a planning artifact and send it back into the same
bloated session, which loops again); cancelling further compactions instead of aborting (pi then
overflows the window and fails on the provider).

Inline (outside agterm) the abort ends pi's `--mode json` run with an `aborted` last reply, which the
pi driver turns into a `pi failed` error. `headlessRound` treats that error as a finished round when
the round holds the `compaction-loop` marker (the session is recorded as usual), so `agk apply
start` / `send` exit 0 and the following `agk apply wait` decides `compaction-loop` from the marker.
Without the marker every pi error stays an agk error.

### D5 The extension's behavior is tested with node

The Go tests cover the rule and the hook, not whether the extension registers its handlers, counts
turns and aborts. A Go test in `assets` runs the substituted extension under `node` (Node strips the
type-only import) with a stub `ExtensionAPI` and `ctx`, and skips only when `node` is not on PATH;
the development machine has it, so the gate runs it.

### D4 The marker belongs to the round

The records and the marker live in `rounds/<k>/`, so a later round (`agk apply send`) starts with
no loop history and is decided on its own compactions. pi keeps its summary across rounds, so a
session that looped once will likely loop again quickly; the three-compaction rule then stops it
again within a few turns.

## Risks / Trade-offs

- A smaller tail means pi keeps fewer recent messages verbatim after a compaction; more of the
  recent work lives only in the summary. 8192 tokens still holds several tool results.
- The `summary_chars >= N` rule uses characters as a token estimate; code-heavy summaries have
  fewer characters per token, so it fires a little late, never early on a small summary.
- `pi.exec` of the hook adds one short process per compaction (compactions take minutes).
- If pi changes the extension events, the extension's handlers stop firing and agk falls back to
  today's behavior (no loop detection); the hook never fails pi.
