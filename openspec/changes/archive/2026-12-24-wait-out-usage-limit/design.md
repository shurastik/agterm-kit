# Design

## Context

See proposal.md for the motivation. What shapes the approach:

- **codex** writes no output and fires no Stop hook when the limit stops a turn; agterm's status goes
  to `idle` within about two minutes. The only trace agk reads today is the screen (`idleConfirmer`
  in `internal/cli/worker.go`). The message, as seen on 2026-12-24 (codex 0.180.0):

  ```
  ■ You’ve hit your usage limit. Upgrade to Pro (https://chatgpt.com/explore/pro), visit https://chatgpt.com/
  settings/usage to purchase more credits or try again at 7:28 PM.


  › Ask Codex to do anything

    GPT-6.2 Sol high · Context 27% left · …
  ```

  Codex prints a time alone when the reset is on the same local day, else `Dec 27th, 2026 2:13 AM`.
- **claude** fires `StopFailure` on a limit, also with `--restricted`. Its input, captured against a
  local server answering 429 (Claude Code 2.1.358): `"error":"rate_limit"`,
  `"last_assistant_message":"You've hit your limit · resets 8:39pm (Europe/Riga)"`; further away
  `resets Dec 27 at 6:54pm (Europe/Riga)` and `resets Jan 1, 2027 at 9:07pm (Europe/Riga)`; real
  sessions show `You've hit your 5-hour limit · resets 11pm (Europe/Riga)`. A 429 without the
  subscription headers gives `API Error: Request rejected (429) · …` with the same `error`.
- Claude Code continues by itself 1 to 1.5 minutes after a reset less than 24 hours away. That turn
  fires `UserPromptSubmit`.
- A native claude applier's agent status stays `active` after a failed turn, so for it only
  `turn.json` counts. A codex worker's status and a claude reviewer's status (agk's own hooks) can be
  trusted to turn `active`.

## Goals / Non-Goals

**Goals:**
- One waiting procedure for both waits, with the harness differences behind a small interface.
- State on disk is enough for a later wait to carry on; no process has to live until the reset.

**Non-Goals:**
- Predicting a limit, polling usage, switching to another worker or model.
- Changing `agk apply send` / `agk review send`: a round sent into a limited worker fails and its wait
  handles the limit.
- A sidebar info line for the wait. `resets_at` and stderr carry the time.

## Decisions

### D1 Parsing lives in a new package `internal/limit`

Pure functions, no I/O:

- `CodexScreen(screen string) (msg string, ok bool)`: finds the last line that starts with `■` at
  column 0; its paragraph (up to the next blank line, lines joined with one space) must contain
  `hit your usage limit` (case-insensitive). After the paragraph at most one line may start with `›`
  (the input box) and none with `•`, `▸` or `■`. Codex indents model text under `•`, so a model
  quoting the message cannot put `■` in column 0.
- `ClaudeFailure(errorType, message string) (ok bool)`: `rate_limit` and a message that starts with
  `You've hit your` (straight or curly apostrophe) and contains `limit`.
- `ResetTime(msg string, after time.Time, local *time.Location) (time.Time, bool)`: the text after
  the last `try again at ` or `resets `, an optional trailing `(<IANA zone>)` and `.` removed. It
  accepts an optional date (`Jan 2`, `Jan 2nd`, optional `, 2006`), an optional `at` or `,`, and
  `3pm`, `3:04pm`, `3:04 PM`. A time alone is its first occurrence not earlier than `after` minus 30
  minutes; a date without a year likewise. An unknown zone falls back to `local`. It also reports
  whether the message carried a date (D4 needs to know).

Alternatives: codex's session files hold `usage_limit_exceeded` and epoch reset times, and claude's
transcript holds `resetsAt`; both are private formats that agk reads nowhere, while the screen and
the hook input are already interfaces it uses.

### D2 Where a stop is recorded

| Worker | Record | Written by | Holds until |
|---|---|---|---|
| claude applier | `turn.json`: `limit: true`, `limit_resets_at` next to `failed_at` | `agk apply hook fail` | the next turn state |
| claude reviewer | `<run>/limit-hit.json`: `failed_at`, `resets_at` | `agk review hook failed <run>` | `agk review hook active <run>` removes it |
| codex, both roles | none, read from the confirmed idle screen | | the screen changes |

`agk apply hook fail` starts to read its input. Input that cannot be read or parsed still records the
failure as today, without the limit. Only the parsed time is stored, so model text never reaches the
files.

The reviewer's hooks get the run directory as a second argument; the form without it stays valid,
because a live reviewer of an older agk calls it. Order matters, since the wait looks at the status
first: `failed` writes the record and then sets `completed`; `active` sets the status and then
removes the record. So the wait never sees `completed` with the record missing on either edge. The
run directory path is quoted like the applier's; a path with a backslash or a line break is refused
before the run starts, as `ReviewStart` already does for its other paths. A record that cannot be
written does not keep the hook from setting the status.

`limit-hit.json` also proves that a turn started. A turn that fails within a second can go from
`active` to `completed` unseen, and then a round k > 1 (or a typed fix-up) has no started marker and
`waitStep` waits for `active` only. So when `failed_at` is later than the modification time of the
round's `prompt.md` (for a pending fix-up: of its `fixup-<n>.md`), `waitInteractive` writes the
started marker and goes on with the turn end. A codex reviewer has no such record; there the
`active` of the typed line is caught by the handshake of `agk review send`, and when it is not,
`send` prints `"started": false`, which the skills already hand to the user.

`StopFailure` for an API error that is no limit also sets `completed`. Without it the reviewer looks
busy until every wait times out, and the limit could not be seen either.

### D3 One shared wait, `internal/cli/limit.go`

```go
type limitHit struct{ ResetsAt time.Time } // zero: not readable

type limitWatch struct {
    worker    workerRole
    companion string
    dir       string // run directory
    round     int
    current   func(ctx) (limitHit, bool) // does the limit still hold? re-read from disk or screen
    done      func() bool                // report / valid output / turn.json moved
    until     []string                   // "blocked", plus what says that the worker moved (see below)
    opts      *typeOpts                  // turn.json evidence of a hooked applier
    settle    *settler                   // codex seen limited while its status is still active
}
```

`(e *Env) waitLimit(ctx, w, hit, left)` returns the outcome to print (`running`/`limit`,
`needs-human`/`limit` or `permission`, `cancelled`) or "go on" with the budget that is left:

1. No reset time: `needs-human` / `limit`.
2. Read `rounds/<k>/limit.json` (`resets_at`, `seen_at`, `lines`, `last_line`). No record, or a hit
   whose `ResetsAt` is later than both the recorded `resets_at` and `last_line`, is a new limit: write
   it with `seen_at` now and `lines` 0. Else it is the recorded limit.
3. The next step is due at `ResetsAt + 3 min`, but not before `last_line + 10 min`.
4. Until then wait with `waitPolling` (so the autopilot line keeps beating). `active` or `done` means
   go on; `blocked` and a gone companion give their outcomes; a spent budget gives `running` /
   `limit`. The due time is compared with `Env.Now` between slices, so a host that slept is handled.
5. Due with 3 lines typed: `needs-human` / `limit`.
6. Due otherwise: type the line through `typeWhenIdleIf` with a guard that `current` still holds and
   `done` does not, record `lines + 1` and `last_line` when it was typed, note it on stderr, go on.

"Go on" returns to the caller's loop, which decides from scratch. A line that never started therefore
comes back as the same hit with `lines` raised, and gets its next line 10 minutes later.

`until` by worker: a claude reviewer and a codex worker whose status is `idle` or `completed` add
`active`. A hooked applier adds nothing (its status is not trusted). A codex reviewer that was seen
limited while its status is still `active` (D5, settled screen) adds `completed` and `idle` instead:
either one goes on, and the caller's loop meets the same limit again on the confirmed idle. In that
state `done` also reports a screen that no longer ends in the limit message, and the line, if it
falls due, is typed through a `settler` whose evidence is that the limit still holds.

The line:
`The usage limit has reset. Continue round <k> where you stopped, do not repeat finished work. The instructions are in <run>/rounds/<k>/prompt.md`

It is not the kickoff line on purpose: a round prompt can hold hundreds of kilobytes, and reading it
again would spend the fresh limit. The claude applier's turn hook does not match it against a kickoff
line and so keeps the round already recorded, which is the round that failed.

The 3 minutes cover Claude Code's own continuation and the minute rounding of the message, so agk
does not type into a turn that is about to start. The 10 minutes and 3 lines bound the case of a
reset that comes later than stated.

### D4 Codex: a time without a date needs an anchor

The screen does not say when the message was printed, and a wait may read it hours later. So the time
is resolved once and kept in `limit.json`:

- A message with a time alone whose hour and minute equal those of the recorded `resets_at` is the
  recorded limit, and the recorded time is used as it is. That holds however late it is read and
  whether or not a typed line started: the message still on the screen after a line that did not
  start must not move to the next day.
- Any other time alone is resolved with `after` = the latest of the modification time of
  `rounds/<k>/prompt.md`, the recorded `seen_at` and `last_line`: a message that differs from the
  recorded one was printed after it.

A new limit that resets at exactly the same minute on a later day reads as the old one; it ends in
at most 3 early lines and `needs-human`, never in a loop.

For a claude worker the hook runs at the moment of the stop, so `after` is the hook's time.

### D5 Where the waits call it

- **Review** (`waitInteractive`): when `Decide` returns `NeedsHuman`/`no-output`, `Fixup` or
  `RecordBlocked`, first ask whether a limit holds. `RecordBlocked` matters most: it writes
  `result.json`, which would fail the round for good. codex: from the screen that ended the turn,
  either the confirmed `idle` or the settled screen of a reviewer whose status is still `active` (an
  invalid output file is on disk; the settler fires within seconds, the `idle` comes up to two
  minutes later). Both `idleConfirmer` and `settler` expose the screen they read. A `completed` status
  still decides without a screen read. claude: from `limit-hit.json`.
- **Repeated review wait** (`holdRepeatedReview`): today it skips the hold as soon as an output file
  exists. `needs-human`/`limit` can be printed over an invalid file, so for that reason the record
  also holds the file's sha256 (as the apply record does for the report) and the hold ends when the
  file changes.
- **Apply, hooked** (`waitHooked`): a failed turn with `limit` goes to `waitLimit` instead of
  `retryFailed`; `retries.json` is not touched. Only `turn.json` or the report end the wait, plus
  `blocked`.
- **Apply, codex** (`ApplyWait` without turn hooks): the part after the start becomes a loop: turn
  over by a confirmed `idle` without a report, limit on that screen, `waitLimit`, again.
- `apply.Decide`: a failed turn with `limit` gives `running` with `reason` `limit` and `resets_at`
  where it gives `retry` today, so that every timeout path agrees.

A pi applier has no limit and keeps its path. A claude applier on `ollama` never produces the message.

### D6 Skills

A wait that times out costs the main session a turn; a weekly limit with the 30-minute default would
cost about 150 of them. The skills therefore start the wait after `limit` with
`--timeout` = seconds until `resets_at` + 900, but never less than the default. The wait returns
earlier when anything happens.

## Risks / Trade-offs

- [Codex changes the wording or the `■` marker] → the wait falls back to today's `no-output` /
  `no-report`; parsing is in one package with fixtures of the real screens.
- [Claude changes the message] → an unreadable time gives `needs-human` / `limit`; an unrecognized
  message goes to the retry schedule as today.
- [A line is typed while the user is writing in the input box] → same exposure as every typed line of
  agk today; it happens at most 3 times per limit and only 3 minutes after the reset.
- [Nobody waits at the reset] → the worker stays stopped until the next wait, which types at once. The
  autopilot always keeps a wait in flight.
- [Time alone that is really almost 24 hours ahead reads as just passed (30 minute tolerance)] → one
  to three early lines, then `needs-human`; the case needs a reset 23.5 to 24 hours away.
