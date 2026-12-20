# Proposal

## Why

A pi applier that loops has no autonomous way out. The aborted, looping response (8.5k to 27k
characters in the ctf runs `20261218-084618` and `20261219-095818`) stays in the session context,
so a note sent into the same session can make the model pick the loop up again. A second generation
loop in a row and every compaction loop end the round as `needs-human`, and the run then sits idle
for hours until the user comes back. The manual way out (`agk apply close` and a new `agk apply
start`) breaks the run's history: a new run directory, rounds counted from 1 again, and a code
review that no longer belongs to it. In the fresh ctf run the same kind of loop was resolved by one
note sent into a clean context, so a clean context is the remedy. The autopilot needs to apply it
by itself.

## What Changes

- agk's pi extension keeps aborted assistant responses out of what pi sends to the model (pi's
  `context` hook). The session file is not changed.
- New `agk apply send --fresh <run-dir> (<file> | --stdin)`, for a pi applier only. Round k+1 runs
  in a new pi session of the same run, in the same live companion. agk types
  `/agk-fresh <rounds/<k+1>/prompt.md>`, a command that agk's extension registers. The command
  starts a new pi session with `ctx.newSession()` and sends that new session the round's kickoff
  line. The run directory and its round numbering stay. A fresh round's prompt restates the change
  and tells pi where its progress is recorded: the tasks file, the notes file and the partial work
  in the working tree. Outside agterm the headless round runs under a new session id.
- The loop outcomes become a ladder decided in `apply.Decide`. A loop outcome can now carry
  `"fresh": true`:
  - first generation loop: `blocked`, as now (a note into the same session);
  - generation loop for the second round in a row: `blocked` with `fresh: true`, instead of
    `needs-human`. **BREAKING** for callers that branch on that `needs-human`;
  - compaction loop: `blocked` with `reason` `compaction-loop` and `fresh: true`, instead of
    `needs-human`. **BREAKING** for callers that branch on that `needs-human`;
  - a loop in a round started with `--fresh`, or in a round of the unbroken run of looping rounds
    that follows it: `needs-human`, as the honest stop.
- The `agk-apply` and `agk-autopilot` skills answer `fresh: true` themselves: they decide what the
  applier was stuck on and send the note with `agk apply send --fresh`, without asking the user.
  `needs-human` stays a stop for the user.
- README documents `--fresh` and the new loop outcomes. The BACKLOG entry "an aborted pi response
  stays in the session context" is narrowed to what this change leaves open: the compaction
  summary.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pi-applier`: the extension drops aborted responses from model requests and registers the
  `/agk-fresh` command. The compaction loop outcome becomes `blocked` with `fresh: true`. A second
  generation loop in a row becomes `blocked` with `fresh: true`. A loop after a fresh round needs
  a human.
- `apply-worker`: the follow-up round gains `--fresh`, which starts a new session of the same run.
  Other harnesses refuse it.
- `autopilot-workflow`: the skill answers a loop outcome with `fresh: true` by sending a fresh
  round itself.

## Impact

- `assets/pi-status-extension.ts`: the `context` hook, the `/agk-fresh` command, and a hook call
  that reports the new session id.
- `assets/`: a fresh-round prompt template.
- `internal/apply`: the `Decide` ladder, `Outcome.Fresh`, and the fresh prompt.
- `internal/cli`: `apply send --fresh`, a hidden `agk apply hook session`, the fresh round marker
  `rounds/<k>/fresh`, and the session id kept in `worker.json`.
- `skills/agk-apply/SKILL.md`, `skills/agk-autopilot/SKILL.md`, `README.md`, `BACKLOG.md`, and the
  autopilot evals' stand-in `agk` if it emulates loop outcomes.
- No new dependency. The extension still imports nothing at runtime.
