---
worth: yes
added: 2026-12-21
---

# Follow-up: two pi appliers on one Ollama starve each other until requests time out

On 2026-12-21 two pi appliers (`worker-false-needs-human` and `autopilot-existing-change`) ran on the
same Ollama and model at once. Requests were served one at a time, every one logged `cache miss` with
`cached=0`, so each re-processed 70 to 90 thousand tokens and waited for the other's request. Many hit
exactly 5 minutes and ended with a 500; after 3 failed retries pi ended its turn and `agk apply wait`
returned `needs-human` / `no-report`. Once one applier stopped, the other's requests took 5 to 100
seconds. It happened again on 2026-12-23 with two muse appliers of different projects: for about 100
minutes the larger run produced 2 tokens per second instead of about 34, and the smaller one finished 7
tasks, then did the other 9 in 13 minutes once it ran alone. Warn in `agk apply start` when another
live pi run uses the same endpoint, also one of another repository. A longer request timeout
(`pi-request-timeout-shorter-than-full-prefill.md`) only turns the failures into waiting. The wait
reported `no-report` and not `api-error` because the retry ladder covers only claude appliers, see
`pi-applier-turn-error-is-not-retried.md`. Related: `ollama-drops-prompt-cache-for-matching-prefix.md`.
