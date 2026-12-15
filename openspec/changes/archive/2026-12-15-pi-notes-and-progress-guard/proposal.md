# Proposal

## Why

A pi applier on a small local model with an 80k window spent 35 minutes on round 1 of the ctf change
`smooth-own-camera` without writing a line. It had 7 compactions and 76 tool calls, none of them
`edit` or `write`. The round prompt tells it to "read every file under `contextFiles` before
writing any code". For that change the files come to about 200 KB, more than the window holds, so
pi compacted before the model finished reading. After each compaction the model started reading the
whole set again. The current loop rules missed it: compactions came 6–17 turns apart, and the
summary (8.8k → 31.6k characters) stayed far below `max_context`. Nothing stops this cycle short of
the summary rule, about an hour later.

## What Changes

- **Notes and narrow reading for a pi applier.** pi's rules and round prompts stop asking it to
  read the whole change first. It reads `design.md` and the proposal once and, per task, only that
  task's lines in `tasks.md`, the spec scenarios and the code the task touches. It keeps working
  notes in `<run>/notes.md`: decisions, signatures, where things are, the task it is on. After a
  compaction and at the start of every later round it reads its notes, plus the open tasks found
  with a `grep`, instead of the plan again. claude and codex appliers keep their current rules and
  prompts.
- **No-progress guard.** With every compaction record the compaction hook stores a fingerprint of
  the working tree (HEAD plus the tracked and untracked changes, `.agk/` excluded). When the last 3
  records of a round carry the same fingerprint, nothing changed in the repository across two full
  context windows. That is a third compaction-loop rule, `no-progress`: the hook writes the same
  `compaction-loop` marker (rule `no-progress`) and prints `stop`. The outcome stays `needs-human`
  with `reason` `compaction-loop`. Writing only `notes.md` does not count as progress, because it
  lives under `.agk/`.
- README and the `agk-apply` skill describe the notes and the new rule.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pi-applier`: compaction records carry a working-tree fingerprint, the loop rule gains
  `no-progress`, and a new requirement covers the pi applier's notes file and reading rules in its
  rules and prompts.

## Impact

- `assets/`: a pi section of the applier rules (with the notes path), pi variants of the first and
  fix-round prompts.
- `internal/apply/`: prompt and rules rendering per harness, `Compaction` with a `Tree` field,
  `CompactionLoop` with the `no-progress` rule.
- `internal/review/`: an exported working-tree fingerprint against `HEAD`, reusing `fingerprintOf`.
- `internal/cli/`: `applierFiles` writes the pi rules with the notes path, the prompt builders pass
  the harness, `compactionHook` computes the fingerprint (no record field when it fails).
- `README.md` (pi applier section), `skills/agk-apply/SKILL.md` (`compaction-loop` advice).
- Not in scope: the duplicated `<read-files>` blocks in pi's summaries (a separate BACKLOG entry),
  claude or codex appliers with a small `max_context`.
