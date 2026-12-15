# Proposal

## Why

A pi applier can spend a whole night compacting instead of working. In the ctf run
`20261214-211940` (`max_context` 75000, thinking `high`) pi compacted 13 times; its summary grew
from 7k to 95k characters (2.7k to 30k output tokens per summary), because pi 1.10.0 merges every
new summary into the previous one with no size bound, the model copies code into it, and pi
appends its `<read-files>` block again on each compaction. After a compaction the context was the
system prompt (about 11k tokens of instruction files), the summary and a kept tail of N/4 (18750
tokens): 51k to 65k tokens against a trigger of 56k, so pi compacted again every one or two turns.
The round finished 0 of 30 tasks in 9.5 hours and `agk apply wait` had nothing to report but
`running`.

A healthy run pays for the same tail too: in games-tracker run `20261214-203515` (`max_context`
60000) the context after each of its 6 compactions was 32k to 38k tokens against a trigger of 45k,
so pi compacted every few turns and spent about 13 of 31 minutes summarizing and re-reading its
prompt.

## What Changes

- The kept recent tail of a pi applier with `max_context` N becomes the smaller of N/4 and 8192
  tokens; the compaction reserve stays N/4 (trigger at 3N/4). After a compaction the context leaves
  more room before the next trigger.
- agk's pi extension reports every compaction to agk (a hidden `agk apply hook compaction`), with
  the number of turns since the previous compaction, the summary's size and the kickoff line pi last
  received. agk records it in the round that kickoff line names and decides whether pi is in a compaction loop: three compactions in a row, each at most three
  turns after the one before it with a summary that does not shrink, or a summary as large as the whole context window allows the kept
  tail (at least N characters, about N/4 tokens).
- On a loop the extension stops pi's current work, and `agk apply wait` returns `needs-human` with
  `reason` `compaction-loop` for that round instead of waiting for a report that will not come.
- The size of pi's summaries stays up to pi and the model: pi 1.10.0 has no setting for it.
- The `agk-apply` skill and README name the new reason.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pi-applier`: the kept recent tail is capped at 8192 tokens; the pi extension reports
  compactions, and a compaction loop ends the round as `needs-human` / `compaction-loop`.

## Impact

- `internal/cli/pi.go` (settings, extension placeholders), `assets/pi-status-extension.ts` and
  `assets/assets.go` (run directory placeholder), `internal/cli/apply_hook.go` (new hidden hook
  event), `internal/apply` (loop decision, outcome reason), `internal/cli/apply_wait.go` and
  `internal/cli/apply.go` (outcome of a round with a loop marker).
- `skills/agk-apply/SKILL.md`, `README.md`.
- Only pi appliers; claude and codex workers are unchanged.
- pi's duplicated `<read-files>` block is an upstream pi bug, recorded in `BACKLOG.md`, not fixed
  here.
