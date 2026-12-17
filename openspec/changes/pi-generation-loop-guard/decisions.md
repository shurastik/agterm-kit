# Decisions

These are the decisions the model took in place of the user during the autopilot run.

## D1 [scope] What a generation loop ends as
- Open: the idea asks for "blocked with reason generation-loop" first and needs-human on a repeated loop "in the same round"; a stopped round cannot loop again before the next round is sent, and a `blocked` report normally names an artifact.
- Decision: the outcome is `blocked` with `reason` `generation-loop`, no `artifact`, `problem` quoting the rule and the tail; it becomes `needs-human` / `generation-loop` when the round right before also ended on a generation loop without a report.
- Why: "the same round" cannot happen once the round ended; two loops in consecutive rounds mean the note did not help. Without an artifact the skills decide from the quoted reasoning.

## D2 [scope] Shape of the timeout setting
- Open: the idea says "about 15 minutes, configurable" without a key, a unit or an off switch.
- Decision: applier key `generation_timeout` in seconds, default 900, positive only (no off switch), config files only, kept across harness and provider switches, no effect on claude or codex, refused in `[reviewer]`.
- Why: agk's other timeouts are in seconds; it follows the `unsandboxed` pattern (an applier-only key that survives a flag switch); with the cap in place an off switch only removes a safety net.

## D3 [scope] Output cap: done, at N/4
- Open: the idea makes the `max_tokens` cap conditional on Ollama's MLX runner honouring it and pi handling a `length` stop.
- Decision: implement it. Cap = N/4 with `max_context` N, else 32768, as the model's `maxTokens` in `models.json` with `compat.maxTokensField` `max_tokens`. A `length` stop counts as a generation loop (rule `length`). Revised after plan review round 1, which found that pi sends `max_completion_tokens` for Ollama and that compaction requests skip `before_provider_request`; the hook approach was dropped.
- Why: local requests showed Ollama ignores `max_completion_tokens` (543 tokens against 40) and honours `max_tokens` (cut at 40, `finish_reason` `length`, streamed or not, reasoning included); that is why the loop streamed 932,772 characters despite pi's default limit. A matching `maxTokens` keeps pi from compacting and retrying a capped response.

## D4 [scope] Watchdog thresholds
- Open: the idea names "no tool call for N minutes" and "the same paragraph three times" without defining the clock or a paragraph.
- Decision: the clock runs from the response's first streamed update until its first `toolcall_start`; a paragraph is text between blank lines, whitespace collapsed, of at least 80 characters; the third occurrence fires.
- Why: a long prefill after a dropped cache is not generation, streaming a large tool call is work, and 80 characters keeps short stock phrases from counting; both observed loops repeated whole paragraphs verbatim.

## D5 [impl] Who aborts
- Open: the extension could abort on its own or only after agk recorded the loop.
- Decision: abort only when `agk apply hook generation` printed `stop` after writing the marker, like the compaction hook.
- Why: an abort without a marker ends as `needs-human` / `no-report` and loses the reason; the cap still ends a response when the hook cannot run.

## D6 [scope] Contradiction rule for every harness
- Open: the idea places the rule in "the applier's prompt/rules" without naming harnesses.
- Decision: add it to the shared `assets/applier-rules.md`, so claude, codex and pi appliers all get it.
- Why: stopping with `blocked` on a contradiction is the right behavior for any applier, and one rules file keeps the harnesses consistent.

## D7 [impl] Run the applier in a worktree
- Open: the checkout holds foreign work: `BACKLOG.md`.
- Decision: run the applier in a worktree.
- Why: autopilot rule for a checkout with other uncommitted work.

## D8 [impl] No test against pi's real adapter
- Open: plan review round 1 recommends a network-free test that runs pi's real OpenAI adapter and checks the final payload of a normal and a compaction request.
- Decision: set aside; the tests check the `models.json` agk writes (`maxTokens`, `compat.maxTokensField`), and the behavior of pi and Ollama was checked by hand while planning (design, Context).
- Why: agk's tests never run a real harness (AGENTS.md conventions: fakes for every external command), and pi is not a dependency of the repository; a test importing it from the user's global install would break on machines without pi.
