# Tasks

## 1. Contradiction rule

- [ ] 1.1 RED: `internal/apply` test: `Rules()` (and therefore `PiRules(notes)`) holds the contradiction rule: a contradiction between existing code, a test or a gate and the design, the tasks or the rules, a gate failing for a reason outside the change, and going back and forth on one question each mean a `blocked` report at once naming both sides; it says not to work around it or widen scope. Verify the test fails
- [ ] 1.2 GREEN: add the rule to `assets/applier-rules.md` under "You cannot talk to the user" (design D7). Verify with `go test ./internal/apply/ ./assets/`

## 2. Config key `generation_timeout`

- [ ] 2.1 RED: `internal/config` tests: default 900 with source `default` for the applier; `[applier] generation_timeout = 600` in `.agk.toml` resolves to 600 with that source; 0, a negative number and a string are refused naming the file and `applier.generation_timeout`; `[reviewer] generation_timeout` is refused naming `reviewer.generation_timeout`; a harness or provider switch by flag (`--applier pi@ollama:m` over a claude user file) keeps the value and its source; the reviewer worker has no value. CLI test: `agk config` shows `generation_timeout` with its source for the applier only
- [ ] 2.2 GREEN: `Layer.GenerationTimeout *int64` (`toml:"generation_timeout"`), validation in `load.go`, `Worker.GenerationTimeout int64` (`json:"generation_timeout,omitempty"`) with default 900 for the applier in `resolve.go`, kept on a switch like `unsandboxed`; `agk config` output field. Verify with `go test ./internal/config/ ./internal/cli/`

## 3. Extension parameters and the output cap in the pi configuration

- [ ] 3.1 RED: `assets` test: `PiStatusExtension` takes the timeout and substitutes it as a number in one pass with the run and agk placeholders (a run path that contains a placeholder string is not substituted again). `internal/cli` tests on `piConfig`: `max_context` 128000 gives the model `maxTokens` 32000 and `compat` `{"maxTokensField":"max_tokens"}` in `models.json`; `max_context` 32768 gives 8192; no `max_context` gives 32768 with the same `compat`; the extension carries the run's `generation_timeout`
- [ ] 3.2 GREEN: a timeout placeholder in `assets/pi-status-extension.ts` and `PiStatusExtension(agk, run, timeoutSeconds)`; `piModel.MaxTokens`, `piModel.Compat` and the cap rule (N/4 or 32768) in `internal/cli/pi.go`; callers updated. Verify with `go test ./assets/ ./internal/cli/`

## 4. Watchdog in the extension

- [ ] 4.1 RED: extend the node harness in `assets/pi_extension_node_test.go` with `message_update` steps (`thinking_delta` / `text_delta` / `toolcall_start` with a fake clock), and `message_end` steps with a `stopReason`. Tests: a response streaming past the timeout without a tool call runs `agk apply hook generation <run> timeout <kickoff> <tail>` once and aborts on `stop`; a `toolcall_start` before the timeout stops the clock; a paragraph of exactly 80 characters after whitespace collapse, ended by a blank line, runs the hook with `repeat` on its third occurrence and not on its second; one of 79 characters does not on its third; a short line repeated five times does not; `message_end` with `stopReason` `length` runs it with `length`; the tail is the last 2000 characters of thinking and text; a hook answering nothing or throwing does not abort and throws nothing out of the handler; the rules fire once per response and reset on the next response; the existing compaction and status tests still pass unchanged
- [ ] 4.2 GREEN: implement design D1 and D2 in `assets/pi-status-extension.ts` (no runtime imports; every failure swallowed); update its header comment. Verify with `go test ./assets/` with `node` on PATH

## 5. Generation hook and marker

- [ ] 5.1 RED: `internal/apply` tests for a `GenerationLoop` marker type (`{"rule","tail"}`) with a reader that rejects a marker that is not a JSON object with a known rule. CLI tests for `agk apply hook generation <run> <rule> <kickoff> <tail>`: writes `rounds/<k>/generation-loop` of the round the kickoff line names (not `<run>/round` when a send already moved it) and prints `stop`; cuts a longer tail to its last 2000 characters without splitting a UTF-8 rune; an unknown rule, a wrong argument count, a non-kickoff line, a missing round dir or a run dir that is not an apply run prints nothing, writes nothing and exits 0
- [ ] 5.2 GREEN: the marker type and constants in `internal/apply`, `generationHook` dispatched from `ApplyHook` in `internal/cli/apply_hook.go`, reusing `kickoffLineRound` and `fsx.ReplaceFile`. Verify with `go test ./internal/apply/ ./internal/cli/`

## 6. Outcome

- [ ] 6.1 RED: `internal/apply` tests for `Decide`: a generation marker without a report gives `blocked`, `reason` `generation-loop`, no `artifact`, `problem` naming the rule and holding the tail; with round k-1 also holding a generation marker and no valid report it gives `needs-human` / `generation-loop`; a valid report wins; a `compaction-loop` marker wins over the generation marker; a gone companion still gives `cancelled`; existing `Decide` tests pass unchanged. CLI tests: `agk apply wait` on a round with the marker prints the `blocked` outcome; an inline pi round whose turn was aborted with the generation marker present exits 0 and prints the outcome, and without either marker stays an error
- [ ] 6.2 GREEN: `ReasonGenerationLoop`, a generation input to `Decide` (the marker of round k and whether round k-1 ended on one), read in `apply_wait.go` and `apply.go` next to `hasLoopMarker`; `headlessRound` accepts the generation marker like the compaction marker. Verify with `go test ./internal/apply/ ./internal/cli/`

## 7. Skills and docs

- [ ] 7.1 `skills/agk-apply/SKILL.md`: `blocked` with `reason` `generation-loop` (read the quoted reasoning, decide the question or show it to the user, send a note) and `needs-human` / `generation-loop` (the note did not help; look at the session); `skills/agk-autopilot/SKILL.md` **Applier blocked**: the `generation-loop` case per the autopilot-workflow delta. Check `evals/` stand-ins and cases that quote the `blocked` handling still match. Verify by reading the diff against the specs
- [ ] 7.2 New eval case `autopilot-generation-loop` (case plugin, case and graders, modelled on `autopilot-blocked`): the stand-in `agk apply wait` outcomes give `blocked` with `reason` `generation-loop`, a `problem` quoting reasoning about a question and no `artifact`, then `done`; graders check that `decisions.md` gains a decision on that question, that a plan review round (`agk review send`) approves before the `agk apply send`, that the note names the decision, and that the agent asks the user nothing. Add its row (`autopilot-generation-loop` / `agk-autopilot` / Stopped in a generation loop) to `evals/README.md`. Verify the stand-ins with `evals/_fixtures/test.sh` if it covers them, and run the case with `scripts/eval-skills.sh` only if the user asks (it spends API usage)
- [ ] 7.3 README pi applier section: the output cap (N/4 or 32768, `maxTokens`), the watchdog rules and `generation_timeout`, the `generation-loop` outcome; README config keys: `generation_timeout`; the contradiction rule where README describes the applier's `blocked`. Verify the documented key and outcome names match the code
- [ ] 7.4 `go build ./...`, `go vet ./...`, `go test ./...` pass, with `node` on PATH so the extension test runs
