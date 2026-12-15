# Tasks

## 1. Working-tree fingerprint

- [x] 1.1 RED: tests in `internal/review` for an exported `TreeFingerprint(ctx, root)` on temporary repositories: equal for two calls on an unchanged tree; differs after editing a tracked file, after adding an untracked file, after deleting a tracked file, and after a commit that moves `HEAD` with a clean tree; equal after writing a file under `.agk/` and after adding an ignored file; an error in a repository without a commit
- [x] 1.2 GREEN: `TreeFingerprint` resolves `HEAD` to a commit (`rev-parse --verify HEAD^{commit}`) and returns `fingerprintOf(ctx, root, head)`; doc comment says the hash starts with the commit and excludes `.agk/`. Verify with `go test ./internal/review/`

## 2. Loop decision

- [x] 2.1 RED: `internal/apply` tests for `CompactionLoop`: last 3 records all with the same non-empty `tree` give `no-progress`, also with turns above 3 and summaries below `max_context` (the ctf records 9/8846, 10/11215, 8/13810 with one `tree`); two records with one `tree` do not; a different `tree` in any of the last 3 does not; a record without `tree` among the last 3 does not; `turns` and `summary` keep their current results on records with and without `tree` (existing tests unchanged); `summary` still wins first when it applies
- [x] 2.2 GREEN: `Compaction` gains `Tree string` (`json:"tree,omitempty"`), constant `LoopRuleNoProgress = "no-progress"` and `noProgressRecords = 3`; `CompactionLoop` checks `summary`, then `turns`, then `no-progress`; doc comments updated. Verify with `go test ./internal/apply/`

## 3. Hook records the fingerprint

- [x] 3.1 RED: CLI tests for `agk apply hook compaction` on a real temporary repository holding the run under `.agk/applies/<run>`: the appended record carries `tree` equal to `review.TreeFingerprint` of the root; three compactions with no change in between write `rounds/<k>/compaction-loop` with `{"rule":"no-progress"}` and print `stop`, and `agk apply wait` then prints `needs-human` / `compaction-loop`; a file edited between the 2nd and 3rd compaction prevents it; writing `<run>/notes.md` between them does not; a run dir outside a git repository (or an injected fingerprint failure) appends a record without `tree`, prints nothing and exits 0
- [x] 3.2 GREEN: `compactionHook` computes the fingerprint of `rundir.Root(dir, rundir.Applies)` through an injectable `Env` func (default `review.TreeFingerprint`), puts it into the record and leaves it empty on error. Verify with `go test ./internal/cli/`

## 4. pi rules and prompts

- [x] 4.1 RED: `internal/apply` tests: `PiRules(notes)` is the common rules followed by the pi section, names `notes` verbatim (an absolute path), tells to read the proposal and design once, to read per task, and after a compaction to read the notes and grep open tasks instead of the plan; `Rules()` is unchanged and names no notes file; `FirstPrompt` with a notes path has no "Read every file under `contextFiles`" step and names the notes path; `FirstPrompt` and `FixPrompt` with an empty notes path render exactly as before (golden or contains/not-contains checks on the current text); `FixPrompt` with a notes path tells to read it first
- [x] 4.2 GREEN: `assets/applier-rules-pi.md` and `assets/apply-prompt-pi.md` (embedded in `assets.go`), an optional `{{if .Notes}}` line in `assets/fix-prompt.md`; `apply.PiRules`, `FirstPrompt(change, report, notes, inlineRules)`, `FixPrompt(k, message, report, notes, inlineRules)`. Verify with `go test ./internal/apply/ ./assets/`
- [x] 4.3 RED: CLI tests: `agk apply start` of a pi applier records `notes` = `<run>/notes.md` (absolute) in `worker.json`, writes `<run>/applier-rules.md` naming it and a round 1 prompt from the pi template; `agk apply send` of that run writes a fix prompt naming the notes; `agk apply send` of a pi run whose `worker.json` has no `notes` (an older run, no `notes.md`) writes the old fix prompt; claude and codex runs record no `notes` and write the rules and prompts they wrote before
- [x] 4.4 GREEN: `applyState.Notes` (`json:"notes,omitempty"`) set by `agk apply start` for pi; `applierFiles` writes `apply.PiRules(<run>/notes.md)` for pi; round 1 and `ApplySend` pass `run.state.Notes` to the prompt builders. Verify with `go test ./internal/cli/`

## 5. Docs and gates

- [x] 5.1 README pi applier section: the notes file `<run>/notes.md` and the reading order, and the third compaction-loop rule (3 compactions in a row with an unchanged working tree, `.agk/` excluded); `skills/agk-apply/SKILL.md` `compaction-loop` advice names reading without progress as one cause; check that `evals/` stand-ins and cases that quote this advice still match
- [x] 5.2 `go build ./...`, `go vet ./...`, `go test ./...` pass, with `node` on PATH so the extension test runs
