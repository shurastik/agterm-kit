# Design

## Context

See proposal.md (Why) for the incident. What matters for the approach:

- The applier rules are one static asset (`assets/applier-rules.md`, `apply.Rules()`).
  `applierFiles` writes them to `<run>/applier-rules.md` for claude and pi; codex gets them
  prepended to each prompt (`inlineRules`). Prompts come from `apply.FirstPrompt` /
  `apply.FixPrompt` over `assets/apply-prompt.md` and `assets/fix-prompt.md`.
- Step 2 of `apply-prompt.md`, "Read every file under `contextFiles` before writing any code", is
  what sent the pi applier into the read-everything cycle.
- The compaction hook (`internal/cli/apply_hook.go`, `compactionHook`) appends
  `{"turns","summary_chars"}` to `rounds/<k>/compactions.jsonl` and asks
  `apply.CompactionLoop(records, maxContext)` for a rule; a rule writes the `compaction-loop`
  marker `{"rule": ...}` and prints `stop`. The wait outcome (`reason` `compaction-loop`) only
  looks at the marker's existence.
- `internal/review/fingerprint.go` already hashes a working tree against a base:
  `fingerprintOf(ctx, root, base)` covers the diff against `base` plus untracked files, `.agk/`
  excluded, with kind, executable bit and content per path, and starts the hash with the base.
- The extension gives the hook 10 s (`pi.exec` timeout); a hook that times out is ignored.

## Goals / Non-Goals

**Goals:**
- Stop a pi applier that reads without changing anything for two full windows, independently of
  how far apart its compactions are.
- Make pi's instructions fit a window that cannot hold the whole change.

**Non-Goals:**
- No new `reason` in `agk apply wait`: the outcome stays `compaction-loop`. The marker names the
  rule for whoever looks at the run.
- No change to claude or codex appliers, even with a small `max_context`.
- No fix of the duplicated `<read-files>` blocks in pi's summaries (separate BACKLOG entry).
- agk does not read, validate or seed `notes.md`.

## Decisions

### Progress is the working tree, not tool calls

The hook records a fingerprint of the working tree at every compaction. Three equal fingerprints
in a row mean no file changed across two full windows. Counting `edit`/`write` tool calls in the
extension was the alternative. It misses `bash` writes (`sed -i`, `cat >`, a formatter) and counts
an edit that was undone. The tree is what the round is supposed to change, and agk already knows
how to hash it.

### Reuse `fingerprintOf` against `HEAD`

Export a `review.TreeFingerprint(ctx, root)`: resolve `HEAD` to a commit, return
`fingerprintOf(ctx, root, head)`. The hash starts with the commit, so a commit changes it. The
diff and untracked files against `HEAD` cover edits, new files and deletions. `.agk/` is already
excluded, so `notes.md` and the run's own files never count as progress. A repository without a
commit, or a git failure, returns an error; the hook then writes the record without `tree`.
Writing a second fingerprint for the applier was the alternative, and it would drift from the
review's handling of submodules, symlinks and skip-worktree entries.

The root is `rundir.Root(dir, rundir.Applies)`, the repository that holds the run. In worktree
mode that is `.worktrees/<change>`, where pi works.

### Threshold: 3 records, same as the turns rule

`noProgressRecords = 3`: the first record is the state after window 1, records 2 and 3 show that
windows 2 and 3 changed nothing. In the ctf run this fires at the 3rd compaction (about 11 minutes
in) instead of running on. Two records (one window) would stop a run that legitimately reads a big
change before its first edit; four would let the read-everything cycle burn another window. A
record without `tree` breaks the sequence: the rule needs 3 consecutive records that all carry it.

### pi gets its own rules section and prompt variants, chosen by harness

- `assets/applier-rules-pi.md`: a section appended to the common rules for a pi run, with a
  `{{.Notes}}` placeholder for the absolute path `<run>/notes.md`. It says: the window is small,
  never read the whole change at once; read the proposal and design once; per task read only its
  entry in the tasks file, the spec scenarios it names and the code it touches (`grep -n` before
  `read`, ranges over whole files); keep `{{.Notes}}` current (decisions, signatures and locations,
  the task in hand, what is next); after a compaction read `{{.Notes}}` and
  `grep -n '^- \[ \]' <tasks file>`, never the plan again.
- `assets/apply-prompt-pi.md`: round 1 without the "read every file" step; it points at the rules'
  reading order and the notes file.
- `assets/fix-prompt.md` gets an optional `{{if .Notes}}` line ("read `<notes>` first"), so the
  fix prompt stays one template.
- `apply.Rules()` stays for claude and codex. A new `apply.PiRules(notes string)` renders the pi
  text. `FirstPrompt`/`FixPrompt` take the notes path, empty for claude and codex: a non-empty
  path selects the pi template or line. `applierFiles` writes `PiRules(<run>/notes.md)` for pi.
- The notes mode is pinned to the run like the rest of its configuration: `agk apply start` of a
  pi applier records `"notes": "<run>/notes.md"` in `worker.json` (`applyState.Notes`, like
  `turn_hooks`). Round 1 and every `agk apply send` take the notes path from there, never from the
  harness. A pi run started by an older agk has no `notes`: its rules never mentioned the file,
  so its fix prompts stay as they were. Choosing by harness at send time was the alternative. It
  would tell an old run to read a file it never kept.

The alternative was one rule for every harness, conditional on `max_context`. claude and codex
appliers with 200k+ windows lose nothing by reading the whole change once, and the notes discipline
would only add noise to their runs. pi runs only on local Ollama models, where small windows are
the normal case.

### Notes live in the run directory

`<run>/notes.md` sits next to the round files, survives every compaction and round, and is under
`.agk/`, so the fingerprint ignores it and the reviewer never sees it. The pi applier is
unsandboxed, so it can write there. A notes file inside the change directory was the alternative.
It would show up in the diff, the plan review and the archive.

## Risks / Trade-offs

- [A healthy pi round that runs only gates across 3 windows, with no edit (long test output, a
  flaky suite)] → it is stopped as `compaction-loop`. Three windows with no change is a stall worth
  a human look anyway; the companion stays open and the user can send a note.
- [The fingerprint takes longer than the extension's 10 s timeout on a huge diff] → the extension
  ignores the timed-out hook: no record, no stop, so pi keeps working as before this change. The
  diff of an applier round is small.
- [A small model ignores the notes instructions] → the no-progress guard still stops the cycle;
  the rules make a loop less likely, the guard bounds it.
- [Narrow reading loses cross-task coherence] → design and proposal are read once and kept in the
  notes; the reviewer and `openspec-verify-change` look at the whole change afterwards.

## Migration Plan

None. A run started before the upgrade keeps the rules it was written with, and its fix prompts
stay the old ones because its `worker.json` records no `notes`. Its
compactions are recorded by whichever agk binary its extension names. With the new binary, new
records carry `tree` and the no-progress rule applies to them. With the old one, nothing changes.
Old records without `tree` never count toward the rule. Rollback is reinstalling the previous
version.
