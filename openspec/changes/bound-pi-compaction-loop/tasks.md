## 1. Kept tail

- [x] 1.1 RED: in `internal/cli/pi_config_test.go` (or `pi_budget_test.go`) assert `settings.json` for `max_context` 60000 (reserve 15000, tail setting 8192), 75000 (18750, 8192) and 32768 (8192, 8192); unset keeps no compaction values
- [x] 1.2 GREEN: `piConfig` sets `KeepRecentTokens` to `min(N/4, 8192)`, reserve unchanged; update the doc comment

## 2. Loop decision (Go)

- [x] 2.1 RED: unit tests in `internal/apply` for the loop rule: last 3 records with `turns` <= 3 and non-decreasing `summary_chars` is a loop (`[3,3,3]` with growing or equal summaries included, `[4,3,3]` not, `[3,3,2]` with summaries 52155, 55304, 25336 not); fewer than 3 records, or one of the last 3 above 3, is not; newest `summary_chars` >= `max_context` is a loop, also as the round's only record; `max_context` 0 applies only the turns rule
- [x] 2.2 GREEN: the rule as a pure function in `internal/apply` (record type `{"turns","summary_chars"}`, constants for 3 records and 3 turns)
- [x] 2.3 RED: `Decide` tests: no report + marker gives `needs-human` / `compaction-loop` (whatever the status, except a gone companion stays `cancelled`); a valid report + marker gives the report's status
- [x] 2.4 GREEN: `Decide` takes whether round k holds the marker; constant `ReasonCompactionLoop = "compaction-loop"`; update every caller (`apply_wait.go`, `apply.go` inline path) to read `rounds/<k>/compaction-loop`
- [x] 2.5 RED: inline (`AGTERM_ENABLED` unset) apply start/send tests with a fake pi driver whose `Headless` returns the pi error of an `aborted` reply: with `rounds/<k>/compaction-loop` present the command exits 0 and a following `agk apply wait` prints `needs-human` / `compaction-loop` (a valid report still wins); without the marker the command still fails with the pi error
- [x] 2.6 GREEN: `headlessRound` (`internal/cli/apply.go`) treats a `Headless` error of a round that holds the marker as a finished round (session still recorded), every other error unchanged

## 3. Hidden hook

- [x] 3.1 RED: CLI tests for `agk apply hook compaction <run> <turns> <summary-chars> <kickoff>`: appends the record to `rounds/<k>/compactions.jsonl` for k from the kickoff line (exact match via `kickoffRound`'s rule), also when `<run>/round` already names k+1 (a send waiting); a kickoff of another run or other text records nothing; on a loop writes `rounds/<k>/compaction-loop` and prints `stop`; a bad run dir or bad numbers print nothing and exit 0; records of an earlier round do not count
- [x] 3.2 GREEN: the `compaction` event in `internal/cli/apply_hook.go`, the round from the kickoff argument through the same matcher as `kickoffRound` (factor it out of the UserPromptSubmit JSON parsing), `max_context` from the run's `worker.json`

## 4. Extension

- [x] 4.1 RED: `assets` test: `PiStatusExtension(agk, run)` substitutes both placeholders JSON-encoded, once each; `internal/cli` pi config test asserts the written extension names the run dir
- [x] 4.1b RED: a behavior test of the extension run by `node` (Node strips the type-only import): a Go test in `assets` writes the substituted extension and a small harness to a temp dir and runs `node` on it with a stub `ExtensionAPI` (records `on` handlers; `exec` stub returns a configurable stdout or throws) and a stub `ctx` (`abort` counter). It checks: `turn_end` counts accumulate and reset after each `session_compact`; the last `input` text naming `rounds/<k>/prompt.md` is remembered (other input does not replace it); the hook argv is `["apply","hook","compaction", run, "<turns>", "<summary chars>", "<kickoff>"]`; `abort` is called only when stdout is `stop` (trimmed); a throwing `exec` neither throws out of the handler nor aborts; the compaction hook runs with `AGTERM_SESSION_ID` unset while the status calls do not. The test skips only when `node` is not on PATH
- [x] 4.2 GREEN: `__AGK_RUN__` placeholder; the extension counts `turn_end` since the last compaction, remembers the last `input` text naming a round prompt, on `session_compact` awaits `pi.exec(agk, ["apply","hook","compaction", run, turns, summaryChars, kickoff])`, resets the count, and calls `ctx.abort()` when stdout is `stop`; every failure is swallowed; header comment updated
- [x] 4.3 Check the handler signatures against pi 1.10.0's `dist/core/extensions/types.d.ts` (`session_compact` event's `compactionEntry.summary`, the handler context's `abort()`, the `input` event's `text` for an interactive line and for the inline round's stdin prompt); note the result in this task. Result (pi 1.10.0 installed, checked against `types.d.ts`, `agent-session.js`, `main.js`): `SessionCompactEvent.compactionEntry` is a `CompactionEntry` with `summary: string`, emitted (awaited) after the entry is saved; the handler context (`ExtensionContext`) has `abort(): void`; `InputEvent.text: string`. Both the companion's positional kickoff and the inline round's stdin prompt become pi's initial message, which goes through `session.prompt` -> `_runInputHandlers`, so both reach the `input` handler with the kickoff as `text` (source `interactive`); a line typed into the companion does too. `ExecOptions` has no `env`, so the extension cannot unset variables for the hook: "runs with `AGTERM_SESSION_ID` unset" in 4.1b is tested as: without `AGTERM_SESSION_ID` the compaction hook still runs while the status calls do not

## 5. Docs and gates

- [x] 5.1 `skills/agk-apply/SKILL.md` and README: `needs-human` reason `compaction-loop` (pi applier stuck compacting; look at the session, restart in smaller rounds or raise `max_context`), and the kept tail of a pi applier
- [x] 5.2 `go build ./...`, `go vet ./...`, `go test ./...` pass, with `node` on PATH so the extension test of 4.1b runs and does not skip
