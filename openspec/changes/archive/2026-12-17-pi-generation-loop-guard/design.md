# Design

## Context

See proposal.md (Why). Facts the design builds on:

- agk's pi extension (`assets/pi-status-extension.ts`) already reports compactions to a hidden
  `agk apply hook compaction` and aborts pi (`ctx.abort()`) when the hook prints `stop`; the hook
  writes `rounds/<k>/compaction-loop`, and `apply.Decide` turns the marker into
  `needs-human` / `compaction-loop`. The new guard follows the same shape.
- pi 1.10 extension events: `message_update` carries each streamed `assistantMessageEvent`
  (`thinking_delta`, `text_delta`, `toolcall_start`, ...) and the `partial` message;
  `message_end` carries the final message with `stopReason`.
- pi's OpenAI-compatible adapter sends `options.maxTokens ?? model.maxTokens` (16384 by default)
  as `max_completion_tokens` for an Ollama endpoint, unless the model's `compat.maxTokensField` is
  `max_tokens`. Compaction requests take the same path but do not pass through the extension's
  `before_provider_request` hook.
- Tested against the local Ollama (`inkling-2-mini:26b-a5b-dflash2-nvfp4`, MLX runner):
  `max_completion_tokens` 40 is ignored (543 tokens, `finish_reason` `stop`); `max_tokens` 40 ends
  the response at 40 completion tokens with `finish_reason` `length`, streamed or not, reasoning
  included. That is why the 9-hour loop streamed 932,772 characters despite pi's default 16384.
- pi's length recovery compacts and retries a `length` stop whose output is below the model's
  `maxTokens`; a stop at exactly `maxTokens` ends the response.
- `pi.exec` spawns without a shell (`shell: false`) and takes no stdin, so text reaches the hook
  as an argument.

## Goals / Non-Goals

**Goals:** stop a pi response that loops within minutes, not hours; hand the main session the
question the applier was stuck on; keep a loop from running unbounded when the extension cannot
reach agk.

**Non-Goals:** interrupting a running turn from `agk apply send`, stripping the aborted response
from pi's context, a watchdog for claude or codex appliers (their harnesses have their own output
limits) — the first two are in `BACKLOG.md`.

## Decisions

### D1. The extension decides the rule, agk writes the marker and says `stop`

The watchdog's state (elapsed time, paragraph counts, whether a tool call started) lives in the
stream, so the extension evaluates the rules. It then runs `agk apply hook generation <run>
<rule> <kickoff> <tail>` and aborts only when the hook prints `stop`, exactly like the compaction
hook: a stop without a marker would end the round as `needs-human` / `no-report` and lose the
reason. When the hook cannot run, the output cap still ends the response.

Alternative: abort in the extension and let agk infer the loop from the session file. Rejected:
agk would parse pi's session format, and an inline round's error handling needs the marker anyway.

### D2. Rules and their thresholds

- `timeout`: clock starts at the response's first `message_update`, so a long prefill after a
  dropped cache does not count; it stops for good at the first `toolcall_start` of the response
  (writing a large file streams tool arguments for minutes). Checked on every update; no timer:
  a stream that delivers no updates is not generating.
- `repeat`: the response's thinking and text deltas are accumulated; each time a blank line
  completes a paragraph, its whitespace-collapsed text, if at least 80 characters, is counted; the
  third occurrence fires. Both observed loops repeated whole paragraphs verbatim; 80 characters
  keeps short stock phrases ("Let me check.") out.
- `length`: `message_end` of an assistant message with `stopReason` `length`.

Each rule fires at most once per response; a response that fired is not checked again.

### D3. Output cap: N/4, through the model configuration

The cap equals pi's compaction reserve (N/4 with `max_context` N): a response larger than the
reserve would overflow the window anyway. Without `max_context` pi keeps its own window and
compaction defaults, and the cap is a fixed 32768. `models.json` gives the model `maxTokens` = cap
and `compat` `{"maxTokensField": "max_tokens"}`: pi then sends the cap as `max_tokens` on every
request, compaction included, a request whose caller passes a smaller `maxTokens` keeps its own,
and a response cut at the cap is not compacted-and-retried.

Alternative: set `max_tokens` in the extension's `before_provider_request` hook. Rejected: the hook
does not see compaction requests, and pi would still send `max_completion_tokens` next to it.

At the measured ~29 tokens/s a 32000-token cap ends a runaway response in about 18 minutes, so
the timeout normally fires first; the cap is the backstop.

### D4. Outcome: `blocked` / `generation-loop`, then `needs-human`

A generation loop is the applier failing to say `blocked` itself, so the outcome is `blocked`,
with `reason` `generation-loop`, no `artifact`, and `problem` = "stopped in a generation loop
(<rule>); end of the response:" plus the marker's tail. The main session (or the autopilot) reads
the tail, finds the question and answers it with a note, as for any `blocked`. A second loop in
the round right after one (round k-1 holds the marker and no valid report) means the note did
not help: `needs-human` / `generation-loop`. Order in `Decide`: valid report, then
`compaction-loop`, then `generation-loop`, then the existing status rules. The tail is model
text: it reaches the main session only inside the JSON outcome, like a report's `summary`.

### D5. Marker format

`rounds/<k>/generation-loop` is a JSON object `{"rule": "...", "tail": "..."}`, written with
`fsx.ReplaceFile`. The tail is cut to its last 2000 characters by the extension and again by the
hook (rune-safe), so a direct call cannot make the marker large. The round comes from the kickoff
line, as for compactions (`kickoffLineRound`), never from `<run>/round`.

### D6. `generation_timeout` like `unsandboxed`

Applier-only key, kept across a harness or provider switch, default 900 seconds, config files
only, shown by `agk config` with its source, recorded in `worker.json` with the rest of the
worker. Only the pi extension uses it (a third placeholder, substituted in the same single pass as the run
and agk ones). Its default is set
during resolution, so a run of any harness records it; claude and codex ignore it.

### D7. Contradiction rule in the shared rules

The rule goes into `assets/applier-rules.md`, read by every harness, under "You cannot talk to the
user": a contradiction between existing code, a test or a gate and the plan or the rules, a gate
red for a reason outside the change, or going back and forth on one question means a `blocked`
report right away, naming both sides, `artifact` the plan document that has to change (`tasks`
when a gate cannot pass for an outside reason). Both observed loops were of this kind; the rule
is the cure, the watchdog the safety net.

### D8. Inline rounds

`headlessRound` already tolerates a pi error when the round holds the compaction marker; it
accepts the generation marker the same way, and the inline outcome goes through `Decide`.

## Risks / Trade-offs

- [A legitimate long reasoning response is stopped] → 900 s is about 26,000 tokens of thinking at
  the observed speed; the key raises it per project, and the outcome is a `blocked` the main
  session can answer with "go on".
- [`repeat` false positive on a legitimately repeated paragraph, such as a quoted block] → 80
  characters and three occurrences; quoted file content arrives in tool results, not in the
  response.
- [Ollama ignores `max_tokens` on another runner, or a pi update renames `compat.maxTokensField`]
  → the watchdog still fires; the cap is only the backstop. No test runs pi's real adapter (tests
  never touch a real harness), so the field name is checked against pi's documented
  `models.json` schema.
- [The aborted response stays in pi's context and the next round starts with a compaction] → known,
  tracked in `BACKLOG.md`; the 296K-token estimate after the 9-hour loop compacted to a clean
  summary.
- [Runs started by an older agk have no watchdog] → their extension is fixed at start; restart the
  run to get it.
