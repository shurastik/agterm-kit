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
seconds. Options: warn in `agk apply start` when another live pi run uses the same endpoint, or
raise pi's request timeout in the run's settings. Also check why the wait reported `no-report` and
not the `api-error` retry ladder. Related:
`ollama-drops-prompt-cache-for-matching-prefix.md`.
