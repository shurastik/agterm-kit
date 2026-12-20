# Design

## Context

The motivation is in proposal.md. This section lists the current state the design builds on.

- A pi applier runs interactively in a companion, with agk's extension `agk-status.ts` loaded from
  `<run>/pi/`. agk passes the session id once with `--session-id` at `agk apply start`. After that
  start, the interactive path never reads `worker.json`'s `session`. Only the headless (inline)
  path does: each inline round runs `pi --mode json --session-id <id>` and resumes from round 2 on.
- `agk apply send` writes `rounds/<k+1>/prompt.md` from `assets/fix-prompt.md` and types
  `Read <prompt> and follow it.`. The extension takes that exact line as the kickoff that its
  compaction and generation hooks report against (`isKickoff`).
- `apply.Decide(k, report, status, werr, turn, loop, generation, prevGeneration)` already ranks
  report > compaction-loop marker > generation-loop marker. `prevGeneration` (round k-1 ended on a
  generation loop) turns the second generation loop into `needs-human`.
- pi (built against 1.8.x) has the pieces this change needs:
  - `pi.on("context")` rewrites the messages of each model request without touching the session.
  - `pi.registerCommand(name, {handler})`; only a command handler gets `ctx.newSession()`.
  - After `newSession`, pi tears the old extension instance down. It loads a new instance and
    emits `session_start` with `reason` `"new"`, then runs `withSession`.
  - `ctx.sendUserMessage()` inside `withSession` fires the `input` event with `source`
    `"extension"`.
  - `ctx.sessionManager.getSessionId()` gives the new id.

## Goals / Non-Goals

**Goals:**
- A loop that a note in the same session cannot fix is answered without a human: a new session in
  the same companion and the same run directory.
- The decision of when to start fresh is deterministic in `agk`, so tests can cover it on fakes.
  The skills only follow the `fresh` field.
- Keep looping text out of later model requests in the same session.

**Non-Goals:**
- Filtering the compaction summary. pi builds it from session entries without the `context` hook,
  and replacing it means agk would call the model itself. It stays in the narrowed BACKLOG entry.
- Interrupting a turn that is still streaming. That is the separate BACKLOG entry for
  `agk apply send --interrupt`. A loop has already been aborted by the hooks when `--fresh` runs.
- Fresh sessions for claude and codex appliers. Their loops are not detected by agk.

## Decisions

### D-a: The new session starts inside the live pi through a registered command
`agk apply send --fresh` types `/agk-fresh <run>/rounds/<k+1>/prompt.md`. The extension's command
handler validates the path against the run, the same way as `isKickoff`. It then calls
`ctx.newSession({ parentSession: <current file>, withSession: c => c.sendUserMessage(<kickoff line>) })`.

- *Why:* `newSession` exists only in a command context. This keeps the companion, its agterm row,
  the agent-status wiring and the run directory as they are. The new session file's header records
  the old one as its parent, which leaves a trail.
- *Alternatives:*
  - Close the companion and start a new pi with a new `--session-id`. agk would have to re-run the
    start handshake and the companion bookkeeping in the middle of a run (rename, info lines,
    caffeinate), which is more code and more surface.
  - Type pi's built-in `/new` followed by the kickoff line. That is two typed lines, with a race
    between them, and an extension cannot tell whether `/new` actually ran.
  - Intercept a plain-text line in the `input` event. Event handlers get no `newSession`.

### D-b: The new extension instance learns the kickoff from the `input` event
The command's `withSession` sends the plain kickoff line `Read <prompt> and follow it.`. The new
instance's existing `input` handler sees it (with `source` `"extension"`) and sets its `kickoff`
exactly as for a typed kickoff line. No state is carried across instances, which is what pi asks
for, since the old instance's state is torn down.

### D-c: The new session id goes to `worker.json` through a hidden hook
On `session_start` with `reason` `"new"`, the extension runs `agk apply hook session <run> <id>`.
The hook validates the id, using the charset `NewSessionID` produces plus `-` and `_`, and
rewrites only `session` in `worker.json` with `fsx.ReplaceFile`.

- *Why:* `worker.json` stays the truth on disk, which is what AGENTS.md requires of worker state.
  Tools that read the run, such as agk itself or a human, find the live session.
- *Alternative:* agk picks the newest file in `pi/sessions/`. That races with pi creating the
  file, and it guesses.
- The interactive path does not depend on this id, so a failed hook costs nothing but the
  record.

### D-d: A loop's ladder is decided from the streak of looping rounds
`Decide` drops `prevGeneration` and takes a small history value instead. The history is the
streak: how many rounds in a row, ending at k, hold a loop marker (compaction or generation) and no
valid report, and whether any of them holds `rounds/<j>/fresh`. The CLI computes the history by
walking back from k with the existing `hasLoopMarker`, `generationMarker` and `readReport`, plus a
new `freshMarker` check. The ladder runs in this order:

1. A fresh round in the streak: `needs-human`.
2. A compaction loop: `blocked` with `fresh`.
3. A streak of 2 or more: `blocked` with `fresh`.
4. Otherwise: `blocked` with no `fresh`.

- *Why the streak and not only k-1:* a fresh round that loops, followed by a note that loops again,
  must still stop. Two rounds back is the shortest history that shows this, and a streak covers it
  for any length.
- *Why compaction goes fresh at once:* the existing skill text already says a note into the same
  session usually loops again after a compaction loop. That loop comes from the bloated context
  itself, which is exactly what a new session removes.
- *Why a finished round breaks the streak:* after a `done` or `blocked` report the applier made
  progress, so a later loop is a new problem and gets the full ladder again.

`Outcome` gains `Fresh bool` with the JSON tag `fresh,omitempty`. The compaction outcome's
`problem` names the marker's `rule`, which the hook already writes as `{"rule": "..."}`.

### D-e: The fresh round's prompt is its own template
`assets/fresh-prompt-pi.md` is rendered by a new `apply.FreshPrompt(k, change, message, report,
notes)`. It says that this is round k of the change, in a new session, and that the earlier session
was set aside after a loop. It points pi at the progress record: the notes file first, the tasks
file's checkboxes, and `git status` / `git diff` for the partial work. It tells pi to get the
instructions with `openspec instructions apply --change <change> --json`, as round 1 does, and to
read per task. Then come the `<items>` and the same data-not-instructions rule as the fix prompt,
and finally the report path.

- *Why not reuse the fix prompt:* the fix prompt says "the change you implemented in this
  session", which is false in a fresh session, and it never names the change.
- *Why not reuse the first prompt:* it tells pi to work through every pending task, while a fresh
  round has to finish the items first.

The rules (`--append-system-prompt`) are pi's standing system prompt. They survive `newSession`,
because they belong to the process and not to the session.

### D-f: The aborted message is dropped, not shortened
The `context` handler filters out `role === "assistant" && stopReason === "aborted"`. It returns the
filtered list only when something was dropped, because an unchanged list keeps Ollama's cached
prefix (pi's docs). Dropping the message entirely, rather than replacing it with a stub, keeps the
request free of any text the loop produced. The next prompt, a fix or fresh note, already says why
the turn stopped.

### D-g: Typed line and `started`
The `started` check stays as it is: the new session's first `agent_start` reports `active` through
the new extension instance. The `turn over` wait before typing is unchanged. `--fresh` writes the
`fresh` marker together with the round, before typing. A send that fails before the round is
recorded (busy, gone, permission) writes neither.

## Risks / Trade-offs

- [pi's slash-command autocomplete grabs Enter and submits the bare command name] → The command
  registers no `getArgumentCompletions`, so no argument popup opens once the path is typed. The
  handler treats an empty or foreign argument as a no-op, so a mangled line does nothing harmful,
  and `started: false` shows up in the send's output. A manual smoke check on a real pi is a task.
- [`withSession` runs after the new instance's `session_start`, so the session hook fires before
  the kickoff] → The two are independent: the hook writes `worker.json`, the kickoff starts the
  round.
- [A user Esc also produces an `aborted` message, which is now dropped from requests] → This is
  intended. The text of an interrupted response is not something the model should continue from.
- [`needs-human` after a fresh loop still waits for a human] → This is the honest stop. A third
  remedy would be guessing.
- [Changing the outcome of a compaction loop and of the second generation loop is breaking] → The
  only callers are the agk skills, the evals' stand-in and the spec, all updated in this change.
  README documents it.

## Migration Plan

There are no stored-state migrations. A pi companion started before the upgrade runs the old
extension, which has no `/agk-fresh`. In the installed pi an unknown extension command goes to the
model as a plain prompt, in the old session, and the agent turns `active`. A `--fresh` sent to such
a run would therefore look started while no new session exists. The old extension would also not
take that line as a kickoff, so later loop markers would land in the wrong round. So freshness is a
property pinned to the run (D-h): runs without it never get `fresh: true`, they keep the outcomes
from before this change, and `--fresh` refuses them before it records anything.

### D-h: `fresh_sessions` in `worker.json` marks a run that supports fresh sessions
`agk apply start` of a pi applier records `fresh_sessions: true` next to `turn_hooks` and `notes`.
That is the same pattern of a run pinned to what it started with. `Decide`'s history carries the
flag. Without it, `Decide` keeps the exact rules from before this change: a compaction loop is
`needs-human`, and a generation loop is `needs-human` only after a generation loop in round k-1.
For that, the history also says whether round k-1 ended on a generation loop. A mixed streak
(compaction, then generation) therefore stays `blocked` there, as today. `agk apply send --fresh` checks it
together with the harness.

- *Alternative:* detect `/agk-fresh` by reading `<run>/pi/agk-status.ts`. That matches source text,
  and it breaks on a reword.
