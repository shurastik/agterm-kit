# Design

## Context

See proposal.md for why. This is how the code works today:

- `review.Decide` (`internal/review/decide.go`) treats `completed`, `idle` and a settled screen
  alike: `turnOver := status == "completed" || status == "idle" || settled`. With no output file
  that gives `NeedsHuman` / `no-output`.
- `waitInteractive` → `waitStep` (`internal/cli/wait.go`) waits for `[completed, blocked, idle]`
  once the round started. `Ctl.Wait` returns at once when the current status is already one of
  `until`. So while a false `idle` stands, every wait decides at once.
- The codex applier has no turn hooks. Its path in `ApplyWait` (`internal/cli/apply.go`) waits for
  `[completed, blocked, idle]` once, then calls `apply.Decide`, which maps `completed` / `idle` with
  no report to `no-report`. A repeated wait is already guarded by `needs-human.json`
  (`internal/cli/apply_wait_again.go`): it blocks until the status turns `active` from the recorded
  one. The first wait still gives the false outcome.
- `settler` (`internal/cli/worker.go`) already reads a codex companion's screen twice, one poll
  slice apart, and checks the last lines for codex dialog footers. It needs evidence on disk (an
  output or report file), so it cannot confirm an `idle` with nothing on disk.
- `waitPolling(ctx, companion, until, left, done)` waits for a status in `until` slice by slice
  (`pollSlice` = 5 s) and calls `done` between slices; `done` may read the screen.
- In the event ring, a real codex turn end is `active -> completed` (the Stop hook,
  `--auto-reset`), then `completed -> idle` when the user visits the companion. The false ones are
  `active -> idle` mid-turn, at a steady ~122 s cadence, always followed by `active` from the next
  tool hook. The writer was not identified (the codex logs show no hook at those seconds).

## Goals / Non-Goals

**Goals:**
- No false `no-output` / `no-report` from a mid-turn `idle` of a codex worker.
- A repeated `agk review wait` on an unchanged `needs-human` blocks instead of spinning.
- An applier that lost its round prompt through compaction can still find its report path.

**Non-Goals:**
- Finding or fixing whoever writes the mid-turn `idle` (agterm, codex or the user's status
  script). agk has to be robust to it either way.
- Changing claude or pi workers' turn-end rules: their statuses come from agk's own hooks or
  extension, and no false `idle` was seen there.
- Salvaging a misfiled report (`report.md`, a wrong round): it would hide the applier's mistake
  and invite guesses about which file is meant.

## Decisions

### 1. Confirm a codex `idle` by its screen, not by the status event's `previous`

The screen is already read for codex (`settler`), it shows the truth (codex's `Working (Ns • esc
to interrupt)` line ticks every second while a turn runs), and it needs no new agterm call. The
alternative, reading `previous` from `agtermctl events`, needs a run id, a cursor and the ring to
still hold the event. A `completed -> idle` that happened before the wait started would also need
a history read. It is more plumbing, and it still fails when the ring wrapped.

The confirmation rule: two reads one `pollSlice` apart are identical, and the last `dialogLines`
lines carry no codex dialog marker and no working marker. The working marker is checked as well as
the identical screens because a frozen render (a slow tool call whose timer the TUI stopped
redrawing) must not pass on the identity alone. The working markers live next to
`codexDialogMarkers`: `esc to interrupt` (lower-cased match, like the dialog markers).

### 2. An `idleConfirmer`, not the `settler`

`settler` answers "is the turn over although the status is not?" and needs evidence on disk.
This check answers "is this `idle` a real end?" with nothing on disk. They share the two-read
logic. A small helper both use (read the screen, compare with the previous read, check the
markers) keeps one code path for the screen. `idleConfirmer` differs from `settler` in two ways:
it needs no evidence, and it treats an unreadable screen as confirmed. That keeps today's
behavior when agterm cannot serve the screen: the companion is probably gone, and the next
`Ctl.Wait` reports `ErrGone`. It also never hangs a real turn end until the timeout.

### 3. Wait shape: `waitPolling` with the screen check as `done`

When the status is `idle` and the harness is codex with no valid file on disk (none, or an invalid output file that may be half written during a mid-turn `idle`), the wait calls
`waitPolling(ctx, companion, []string{"active", "completed", "blocked"}, left, done)`. Here
`done` is "a valid output (any report) file exists, or the screen confirms the `idle`". A confirmed `idle` with an invalid output file goes on to the usual fix-up. `idle` is not in
`until`, so `Ctl.Wait` does not return at once; each slice ends after 5 s, and `done` reads the
screen. The outcomes:

- `active`: the turn runs on; reset the confirmer and go back to the normal wait.
- `completed` or `blocked`: decide as usual.
- `done` with the file: decide from the file.
- `done` with a confirmed screen: decide as a turn end (`no-output` / `no-report`).
- the deadline: `running`.

In `review.Decide`, `idle` counts as a turn end only through a new `idleConfirmed` input (true
for every non-codex harness, so claude keeps the old rule). The codex applier's path in
`ApplyWait` gets the same loop before `apply.Decide`. `apply.Decide` does not change, because the
caller passes it the status only once `idle` is confirmed.

### 4. Review `needs-human.json` mirrors the apply record

The record is `rounds/<k>/needs-human.json`: `{"reason", "status"}`. Its file name and JSON shape
follow `needsHumanRecord`; the review one needs no turn state or report. A wait that finds the
record (and no output file) waits with `waitPolling` for `[active, blocked]`, with `done` = the
output file exists. It ignores an `active` that was the recorded status (the rule apply uses). A
`blocked` gives `permission` at once. Then it falls through to the normal decision. For a
recorded `permission`, it waits for the status to leave `blocked`. The record is written right
where `waitInteractive` prints `needs-human`. `agk review send` starts round k+1, so a record of
round k never applies to the new round.

### 5. Report path stated in the common rules, plus a pi notes line

The rule goes into `assets/applier-rules.md` (every harness), under "The round report": the
report is `report.json` in the directory of the prompt file the latest kickoff line named. The
kickoff line is `Read <run>/rounds/<k>/prompt.md and follow it.` (a pi fresh round types
`/agk-fresh <run>/rounds/<k>/prompt.md`), so the path is derivable from what compaction
summaries were seen to keep. `assets/applier-rules-pi.md` adds: at the start of every round,
write the round's report path into the notes. The rules are the system prompt (claude `--append-
system-prompt-file`, pi's rules file) or are repeated in every prompt (codex), so they survive
compaction. Templating the absolute run dir into the common rules was rejected: the claude rules
file is the same bytes as `apply.Rules()` (tests rely on it). The relative rule is enough.

### 6. Skill guidance

`skills/agk-review/SKILL.md` (`no-output`) and `skills/agk-apply/SKILL.md` (`no-report`): before
telling the user, check whether `<dir>/out/<round>.json` (review) or
`<dir>/rounds/<round>/report.json` (apply) exists, and if it does, wait again at once, since the
wait picks the file up. Otherwise tell the user and wait again. These are text changes. They are
covered by no eval case, because the eval suite covers the four workflow skills only.

## Risks / Trade-offs

- [A codex UI change renames `esc to interrupt`] → the identical-screens check still holds while
  the timer ticks. A wrong marker only weakens the extra check, it does not cause a false `idle`.
  The marker sits in one list next to the dialog markers.
- [A real turn end that stays `idle`, for example a screen with a blinking cursor element that
  changes] → the wait runs to its timeout and prints `running`, never a false `needs-human`. The
  skills already wait again on `running`. Codex's idle composer does not animate.
- [Screen reads cost a call every 5 s while a false `idle` stands] → ~2 min windows at most,
  until the next tool hook sets `active`. This is cheap next to a needless user interrupt.
- [The review needs-human record makes a stuck question wait for the whole timeout] → the same
  trade-off apply already made; the timeout re-decides and prints the same outcome.

## Migration Plan

Nothing to migrate. Run directories of an older agk have no review `needs-human.json`, so they
decide at once. Their worker is pinned, so the codex check applies to their codex workers from
the new binary on. Rollback is a binary downgrade.
