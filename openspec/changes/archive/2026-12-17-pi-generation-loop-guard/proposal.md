# Proposal

## Why

A pi applier on a local model can fall into a repetition loop inside a single response: it argues
with itself about a contradiction (an existing test against the design, a red gate against the
rule not to fix what is out of scope) and never calls a tool. There is no compaction and no tool
call, so none of agk's guards sees it, and `agk apply send` cannot interrupt it. In the ctf run
`20261216-170858` two such loops took 75 minutes and 9 hours 5 minutes of a 15-hour run, and both
needed the user to press Esc; the work itself took about 4.5 hours.

## What Changes

- **Applier rule: a contradiction is an immediate `blocked`.** The applier rules (all harnesses)
  tell the applier to stop at once with a `blocked` report naming both sides when existing code, a
  test or a gate contradicts the design, the tasks or the rules, or when a gate fails for a reason
  outside the change, and to stop the same way when it notices it is going back and forth on one
  question. It does not deliberate, work around it or widen scope.
- **Generation watchdog in agk's pi extension.** The extension watches the assistant response pi
  is streaming (`message_update`). It stops the response (`ctx.abort()`) when it has streamed for
  longer than the run's `generation_timeout` without starting a tool call, or when one paragraph of
  it has appeared three times. It reports the stop to a new hidden hook, `agk apply hook
  generation`, which writes the marker `rounds/<k>/generation-loop` with the rule and the end of
  the response.
- **Output cap per response.** The run's `models.json` gives the model `maxTokens` = the cap and
  `compat.maxTokensField` = `max_tokens`, so every model request pi sends, compaction included,
  carries `max_tokens`. pi otherwise sends `max_completion_tokens`, which Ollama ignores (a local
  test streamed 543 tokens against a limit of 40), while it honours `max_tokens`, reasoning and
  streaming included. The cap is N/4 with `max_context` N (pi's compaction reserve), 32768
  without. A response that ends at the cap (`stopReason` `length`) counts as a generation loop,
  rule `length`.
- **New outcome.** A round with a `generation-loop` marker and no report ends as `blocked` with
  `reason` `generation-loop` and a `problem` naming the rule and quoting the end of the response,
  so the main session (or the autopilot) can decide the contradiction and send a note. When the
  previous round also ended on a generation loop without a report, the outcome is `needs-human`
  with `reason` `generation-loop` instead.
- **New config key** `[applier] generation_timeout`: seconds a pi response may stream without a
  tool call, default 900. Applier only, config files only, no effect on claude or codex.
- **Skills.** `agk-apply` and `agk-autopilot` handle `blocked` with `reason` `generation-loop`:
  read the quoted reasoning, decide what the applier was stuck on, and send a note; a new eval case
  covers the autopilot path; README documents the watchdog, the cap, the outcome and the key.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `pi-applier`: the extension's generation watchdog and output cap, the `generation` hook and its
  marker, the `generation-loop` outcome, `maxTokens` in the run's pi configuration.
- `apply-worker`: the applier rule that a contradiction or an external gate failure is an
  immediate `blocked`.
- `worker-config`: the `generation_timeout` key.
- `autopilot-workflow`: the autopilot resolves a `generation-loop` stop like a `blocked` report.

## Impact

- `assets/pi-status-extension.ts` (watchdog, length stop, hook call) and its node test
  harness `assets/pi_extension_node_test.go`; `assets/applier-rules.md`.
- `internal/cli/pi.go` (`maxTokens` and `compat.maxTokensField`, the timeout parameter), `internal/cli/apply_hook.go` (new
  `generation` hook), `internal/cli/apply.go` / `apply_wait.go` (marker read for the outcome and the
  inline round), `internal/apply/report.go` (`Decide`, new reason), a new marker type in
  `internal/apply`.
- `internal/config` (key load, validation, resolution, `agk config` output), `worker.json` of new
  runs.
- `skills/agk-apply/SKILL.md`, `skills/agk-autopilot/SKILL.md`, a new `evals/` case and its row in
  `evals/README.md`, `README.md`.
- No new dependency. Runs started by an older agk keep their old extension and have no watchdog.
