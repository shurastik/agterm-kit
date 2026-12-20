# Proposal

## Why

On 2026-12-20 autopilot runs in three projects (ctf, games-tracker, igaming) were stopped by
`needs-human` outcomes that no human was needed for:

- A codex reviewer's agterm status drops from `active` to `idle` in the middle of its turn, about
  every 122 s, and goes back to `active` with its next tool call. `agk review wait` reads a bare
  `idle` as the end of the turn. With no output file yet it prints `needs-human` / `no-output`.
  While the status stays `idle`, every later wait prints the same at once; in games-tracker that
  happened 21 times. The orchestrators took these for permission prompts and fetched the user, or
  polled a review file of their own invention.
- A pi applier lost its round's report path through compactions: the path is given only at the end
  of the round prompt, and the summaries kept the prompt's path, not the report's. It wrote
  `rounds/4/report.md` instead of `rounds/3/report.json`. The wait then gave a correct but
  avoidable `no-report`.

## What Changes

- For a codex worker, an `idle` status with no output (reviewer) or no report (applier) no longer
  ends the turn on its own. agk reads the companion's screen to confirm it: the turn is over only
  when two reads one poll interval apart are identical, show no codex dialog and show no working
  indicator. A screen that still changes means the turn is still running, and the wait goes on.
  `completed` and `blocked` keep deciding at once. Claude and pi workers keep the status rule.
- `agk review wait` records the `needs-human` it prints (`rounds/<k>/needs-human.json`), like
  `agk apply wait` already does. A repeated wait on the same unchanged situation waits until
  something changes (the output file appears, the reviewer starts working again, a prompt opens or
  closes, the companion is gone) or the timeout passes. It no longer returns at once.
- The applier rules (the system prompt, which survives compaction) say where the report goes:
  `report.json` in the directory of the round prompt named by the latest kickoff line, never another
  name, extension or round. A pi applier is also told to write the current round's report path into
  its notes file at the start of every round.
- The `agk-review` and `agk-apply` skills: on `needs-human` with `no-output` / `no-report`, check
  first whether the output or report file exists and whether the companion is still working, and go
  to the user only when it is not.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `review-companion`: a codex reviewer's `idle` needs a confirming screen before it counts as a
  turn end; a repeated `agk review wait` on an unchanged `needs-human` blocks instead of returning
  at once.
- `apply-worker`: a codex applier's `idle` needs a confirming screen before `no-report`; the round
  report path rule is stated in the applier's rules.
- `pi-applier`: the notes file records the current round's report path.

## Impact

- Code: `internal/review/decide.go`, `internal/cli/wait.go`, `internal/cli/worker.go` (settler and
  screen markers), the codex path of `agk apply wait` in `internal/cli/apply.go`, the review
  needs-human record (new, next to the apply one in `internal/cli/apply_wait.go`).
- Assets: `assets/applier-rules.md`, `assets/applier-rules-pi.md`.
- Skills: `skills/agk-review/SKILL.md`, `skills/agk-apply/SKILL.md`.
- Docs: `README.md` (the wait and `needs-human` sections).
- No new dependency, flag or config key. Run directories of an older agk keep working: a run
  without a review needs-human record decides at once, as before.
