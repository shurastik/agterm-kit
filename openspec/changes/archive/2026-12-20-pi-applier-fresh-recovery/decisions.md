# Decisions

These are the decisions the model took in place of the user during this autopilot run.

## D1 [scope] Aborted responses are dropped, not shortened
- Open: the idea says to keep aborted responses out of model requests, but does not say whether to drop them or replace them with a stub.
- Decision: drop every assistant message with `stopReason` `aborted` from each model request, and leave the session file as it is.
- Why: a stub still puts words of the loop back in front of the model. The next prompt (a fix or fresh note) already says why the turn stopped. An unchanged list is returned only when nothing was dropped, so Ollama's prompt cache survives.

## D2 [scope] The compaction summary stays out of this change
- Open: the BACKLOG entry asks that the loop's text never reach the summary either, and pi builds the summary without the `context` hook.
- Decision: this change filters model requests only. The BACKLOG entry is narrowed to the summary.
- Why: filtering the summary means agk replaces pi's compaction and calls the model itself (`session_before_compact`). That is a separate piece of work, and a fresh session already removes the summary when it matters.

## D3 [scope] `--fresh` is for pi appliers only
- Open: the idea is about the pi applier and leaves claude and codex open.
- Decision: `agk apply send --fresh` exits 1 for any other harness, before it records or types anything.
- Why: agk detects loops only for pi, and only pi's extension can start a new session in the live process.

## D4 [scope] The loop ladder looks at the whole streak of looping rounds
- Open: the idea says "a loop in a fresh round, or right after it, needs a human" without defining "right after".
- Decision: the streak is the run of rounds in a row, ending at k, that hold a loop marker and no valid report. Any fresh round in it makes the outcome `needs-human`. A round with a valid report breaks the streak.
- Why: it stops a fresh round that loops followed by a note that loops again, however long the run, and it gives a new problem after real progress the full ladder again.

## D5 [impl] The new session id reaches `worker.json` through a hidden hook
- Open: after `/agk-fresh` the session id in `worker.json` is stale, and agk could find the new one in two ways.
- Decision: the extension calls `agk apply hook session <run> <id>` on `session_start` with `reason` `new`. The hook validates the id and rewrites only `session`.
- Why: `worker.json` stays the truth on disk without guessing from the newest file in `pi/sessions/`, which races with pi.

## D6 [impl] The real-pi smoke check is a workflow follow-up, not a tracked task
- Open: typing `/agk-fresh` into a live pi TUI cannot be exercised by `go test` or by the applier.
- Decision: the smoke check is a bullet under `## Workflow follow-up` in tasks.md, for the user.
- Why: it needs a live companion and Ollama. The extension's behaviour is covered by the node harness tests on a stub API.

## D7 [impl] `openspec validate` runs without `--strict`
- Open: `--strict` flags every requirement over 500 characters.
- Decision: the integration task runs `openspec validate pi-applier-fresh-recovery` without `--strict`.
- Why: 6 of the project's 13 main specs fail `--strict` for the same reason. The project's gate is the non-strict validation.

## D8 [impl] Run the applier in the current checkout
- Open: `git status --porcelain --untracked-files=all` shows no foreign paths, only `openspec/changes/pi-applier-fresh-recovery/`.
- Decision: run the applier in the current checkout.
- Why: there is no other work in the checkout to keep apart from this change.

## D9 [scope] Fresh sessions only for runs that support them
- Open: plan review round 1. A run started before this change has an extension without `/agk-fresh`. pi would hand the typed line to the model in the old session and report `started: true` falsely, and the new ladder would still offer `fresh: true` for such a run.
- Decision: acted on. `agk apply start` of a pi applier records `fresh_sessions: true` in `worker.json`. Runs without it keep the outcomes from before the change (no `fresh`, `needs-human` for a compaction loop and a second generation loop), and `agk apply send --fresh` refuses them with exit 1 before recording anything.
- Why: the capability belongs to the extension the run started with, and a flag pinned at start is the project's pattern for that (`turn_hooks`, `notes`). Reading the extension file to find out would match source text.

## D10 [impl] The no-progress requirement follows the ladder
- Open: plan review round 1. The requirement "No-progress compaction loop" and its scenario still required `needs-human` in round 1, which conflicts with the new ladder.
- Decision: acted on. A MODIFIED delta makes its outcome the ladder's (`blocked` + `fresh`), and task 1.2 updates `TestCompactionHookNoProgressStopsTheRound`.
- Why: a no-progress loop is a compaction loop like the others, and a clean context is the remedy for it too.

## D11 [impl] Older runs keep the exact earlier rules
- Open: plan review round 2. The older-run fallback counted any streak of 2 or more as `needs-human`, so a compaction loop followed by a generation loop would stop for a human where it used to be `blocked`.
- Decision: acted on. Without `fresh_sessions`, the outcomes are the ones from before this change, rule for rule: a compaction loop is `needs-human`, and a generation loop is `needs-human` only after a generation loop in round k-1, otherwise `blocked`. A new scenario covers the mixed streak.
- Why: D9 promised the earlier outcomes for older runs, and the streak rule exists only for runs that can start fresh.

## D12 [impl] Shape of `Decide`'s history
- Open: applier round 1 stopped in a generation loop (repeat) while weighing where the streak, the flags and round k's compaction rule go in `Decide`'s signature.
- Decision: `func Decide(k int, report []byte, status string, waitErr error, turn *Turn, loop bool, generation *GenerationLoop, h History) Outcome`, with `type History struct { Streak int; Fresh bool; PrevGeneration bool; FreshSessions bool; CompactionRule string }`. `Streak` counts the looping rounds ending at k, k included (0 when round k is not looping). `Fresh` says whether any of them holds the `fresh` marker. `PrevGeneration` says whether round k-1 holds a generation-loop marker and no valid report. `FreshSessions` is the run's flag. `CompactionRule` is round k's compaction marker rule, "" when there is no marker or it does not parse. The CLI builds `History` in one helper, `loopHistory(dir string, k int, freshSessions bool) apply.History`, used at every call site.
- Why: `loop` and `generation` stay as they are, so the existing call sites and tests change only in their last argument. Everything new travels in one value that a table test can spell out.
