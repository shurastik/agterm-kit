---
worth: yes
where: internal/cli/apply_wait.go
added: 2026-12-24
---

# Bug: a pi applier whose turn ends on an error is not retried

When a pi turn ends on an error, pi settles, the status extension reports `completed` and
`agk apply wait` prints `needs-human` / `no-report`. The retry ladder (`retryFailed`, up to 8 retries,
then `api-error`) needs the `turn.json` that only a claude applier's hooks write, so a pi run stops at
the first error that pi itself gives up on.

On 2026-12-24 this cost a night: in run `20261224-011018` (another project,
`muse-glimmer-1.5:30b-nvfp4`, Ollama 0.40.25, pi 1.11.0) one tool call could not be parsed, and the
applier stood still from 01:45 to 09:29 with 7 of 49 tasks done, until the user had it restarted. The
last assistant message in the session has `stopReason` `error` and `errorMessage`
`parse Glimmer call to edit: missing ATEM function_calls wrapper`. Ollama sent it inside a stream with
HTTP status 200. pi's `isRetryableAssistantError` returns false for that text, so pi did not retry at
all. Context use was 23%. It is rare: 1 of 2041 muse responses in the pi session logs kept on the
machine. Whether the model or Ollama's parser is at fault is unknown, the raw output is not logged.

The same gap explains the `no-report` in `parallel-pi-appliers-time-out-on-one-ollama.md`: there pi
gave up after its 3 retries of a timed-out request.

Have the extension record a turn that ended on an error (the error text and the time, for the round)
and let `agk apply wait` retry it like a claude turn, by typing the round's kickoff line again. A
parse error needs only a short first pause; a dead endpoint needs the existing ladder. When the
retries are used up, report `api-error` with the error text (through `termsafe`) instead of
`no-report`. An aborted turn, a generation loop and a compaction loop keep their own outcomes.
