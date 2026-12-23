---
worth: yes
where: internal/cli/pi.go
added: 2026-12-23
---

# Bug: pi's request timeout is shorter than a full prefill on Ollama

pi's `httpIdleTimeoutMs` defaults to 300000 and `agk` does not set it in the run's `settings.json`.
Ollama sends nothing while it processes the prompt, and on `muse-glimmer-1.5:30b-nvfp4` a prompt with
no cached prefix is processed at about 200 tokens per second, so a request above roughly 60K tokens
cannot answer in time. `generation_timeout` does not help: its clock starts at the first update of
the response.

Seen on 2026-12-23 in a single applier run (`20261223-093024`, another project, nothing else on that
Ollama at the time): a compaction request of 57,612 tokens ended with a 500 at exactly 5 minutes, the
retry took 17m40s, and the next request of 96,167 tokens with a full cache miss could not fit either.
The run went on only after `agk apply send --fresh`.

Write `httpIdleTimeoutMs` into the run's settings, for example 20 minutes, at least for Ollama
(`retry.provider.timeoutMs` defaults to it). Check that a dead endpoint is still noticed in reasonable
time. Until this is fixed, do not raise `max_context`. Related:
`parallel-pi-appliers-time-out-on-one-ollama.md`, `ollama-drops-prompt-cache-for-matching-prefix.md`.
