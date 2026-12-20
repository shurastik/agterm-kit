---
worth: later
added: 2026-12-17
---

# Upstream bug: Ollama drops the prompt cache for a matching prefix

In pi applier runs on Ollama (`inkling-2-mini:26b-a5b-dflash2-nvfp4`, MLX runner) many requests log
a matching prefix but no cached tokens (matched > 0, cached = 0) and re-process the whole prompt:
78 such requests, about 152 minutes, in the games-tracker run `20261216-084608`; 108, about 196
minutes including generation, in the ctf run `20261216-170858`. That is 40 to 50% of the model's
time. Not agk's code: reproduce with a minimal client and report it to Ollama, or check whether
another runner or setting keeps the cache. Found while monitoring those runs.
