## 1. Kept tail

- [ ] 1.1 RED: in `internal/cli/pi_config_test.go` (or `pi_budget_test.go`) assert `settings.json` for `max_context` 60000 (reserve 15000, tail setting 8192), 75000 (18750, 8192) and 32768 (8192, 8192); unset keeps no compaction values
- [ ] 1.2 GREEN: `piConfig` sets `KeepRecentTokens` to `min(N/4, 8192)`, reserve unchanged; update the doc comment

## 2. Loop decision (Go)

- [ ] 2.1 RED: unit tests in `internal/apply` for the loop rule: last 3 records with `turns` <= 2 is a loop; fewer than 3 records, or one of the last 3 above 2, is not; newest `summary_chars` >= `max_context` is a loop; `max_context` 0 applies only the turns rule
- [ ] 2.2 GREEN: the rule as a pure function in `internal/apply` (record type `{"turns","summary_chars"}`, constants for 3 and 2)
- [ ] 2.3 RED: `Decide` tests: no report + marker gives `needs-human` / `compaction-loop` (whatever the status, except a gone companion stays `cancelled`); a valid report + marker gives the report's status
- [ ] 2.4 GREEN: `Decide` takes whether round k holds the marker; constant `ReasonCompactionLoop = "compaction-loop"`; update every caller (`apply_wait.go`, `apply.go` inline path) to read `rounds/<k>/compaction-loop`
- [ ] 2.5 RED: inline (`AGTERM_ENABLED` unset) apply start/send tests with a fake pi driver whose `Headless` returns the pi error of an `aborted` reply: with `rounds/<k>/compaction-loop` present the command exits 0 and a following `agk apply wait` prints `needs-human` / `compaction-loop` (a valid report still wins); without the marker the command still fails with the pi error
- [ ] 2.6 GREEN: `headlessRound` (`internal/cli/apply.go`) treats a `Headless` error of a round that holds the marker as a finished round (session still recorded), every other error unchanged

## 3. Hidden hook

- [ ] 3.1 RED: CLI tests for `agk apply hook compaction <run> <turns> <summary-chars>`: appends the record to `rounds/<k>/compactions.jsonl` for k from `<run>/round`; on a loop writes `rounds/<k>/compaction-loop` and prints `stop`; a bad run dir or bad numbers print nothing and exit 0; records of an earlier round do not count
- [ ] 3.2 GREEN: the `compaction` event in `internal/cli/apply_hook.go`, reading `max_context` from the run's `worker.json`

## 4. Extension

- [ ] 4.1 RED: `assets` test: `PiStatusExtension(agk, run)` substitutes both placeholders JSON-encoded, once each; `internal/cli` pi config test asserts the written extension names the run dir
- [ ] 4.1b RED: a behavior test of the extension run by `node` (Node strips the type-only import): a Go test in `assets` writes the substituted extension and a small harness to a temp dir and runs `node` on it with a stub `ExtensionAPI` (records `on` handlers; `exec` stub returns a configurable stdout or throws) and a stub `ctx` (`abort` counter). It checks: `turn_end` counts accumulate and reset after each `session_compact`; the hook argv is `["apply","hook","compaction", run, "<turns>", "<summary chars>"]`; `abort` is called only when stdout is `stop` (trimmed); a throwing `exec` neither throws out of the handler nor aborts; the compaction hook runs with `AGTERM_SESSION_ID` unset while the status calls do not. The test skips only when `node` is not on PATH
- [ ] 4.2 GREEN: `__AGK_RUN__` placeholder; the extension counts `turn_end` since the last compaction, on `session_compact` awaits `pi.exec(agk, ["apply","hook","compaction", run, turns, summaryChars])`, resets the count, and calls `ctx.abort()` when stdout is `stop`; every failure is swallowed; header comment updated
- [ ] 4.3 Check the handler signatures against pi 1.10.0's `dist/core/extensions/types.d.ts` (`session_compact` event's `compactionEntry.summary`, the handler context's `abort()`); note the result in this task

## 5. Docs and gates

- [ ] 5.1 `skills/agk-apply/SKILL.md` and README: `needs-human` reason `compaction-loop` (pi applier stuck compacting; look at the session, restart in smaller rounds or raise `max_context`), and the kept tail of a pi applier
- [ ] 5.2 `go build ./...`, `go vet ./...`, `go test ./...` pass, with `node` on PATH so the extension test of 4.1b runs and does not skip
