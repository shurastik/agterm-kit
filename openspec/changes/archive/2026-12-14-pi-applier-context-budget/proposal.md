# Proposal

## Why

An applier on a local Ollama model slows down sharply once its context gets long. The log of an
overnight run (`inkling-2-mini:26b-a5b-dflash2-nvfp4`, claude applier, 36 GiB Mac) shows why: below
about 67k tokens almost every request reuses the cached prefix and takes 5-40 s. Above it Ollama's
MLX runner evicts the recurrent-state snapshots under memory pressure (`mlxrunner/retention.go`),
every request logs `cache miss … matched=129024 cached=0`, and each one re-reads the whole 130k+
context in 4-6 minutes. The harness sends a strictly growing prompt, so the fix is not on its side:
the context has to stay below the point where the machine runs out of room. Today agk has no way to
set that. Claude Code also spends 34k tokens on its own system prompt and tools before the applier
reads anything, so less room is left for the work before that point.

## What Changes

- New worker key `max_context` (tokens, no default, both roles): the context size at which the
  worker's harness starts compacting the conversation. It sets the harness's own auto-compaction
  trigger; it is not a hard limit on what a request may carry. agk passes it to the harness: claude through
  `CLAUDE_CODE_AUTO_COMPACT_WINDOW`, codex through `-c model_auto_compact_token_limit=N`, pi through
  the context window of the model it generates for the run. A value below what the harness accepts
  is refused by the config check.
- New harness `pi` (the pi coding agent, `pi` CLI), applier only and only with provider `ollama`
  (`--applier pi@ollama:<model>`). pi's own system prompt is a few thousand tokens, so an applier on
  pi compacts less often under the same `max_context`.
  - It runs with a configuration agk writes into the run directory (`--agent-dir`): a `models.json`
    with the Ollama endpoint and the model, a `settings.json`, and agk's own pi extension that sets
    the companion's agent status. The user's pi extensions, skills, prompt templates, credentials and
    project-local `.pi/` resources are not loaded.
  - pi has no sandbox and no permission prompts. A pi applier runs every command with the user's
    permissions, so agk starts it only when the applier's configuration sets the new key
    `unsandboxed = true` (files only, no flag); otherwise `agk apply start` exits 1 explaining why.
  - `extra_args` of a pi worker that would change its model, endpoint, configuration directory,
    session, extensions or output mode are refused.
  - The pi reviewer is refused: agk cannot make pi read-only.
- `agk setup` reports `pi` as optional; `agk config` shows `max_context` and `unsandboxed`.
- README: the pi applier, `max_context`, `unsandboxed` and what running unsandboxed means.

## Capabilities

### New Capabilities

- `pi-applier`: the pi harness as an applier on Ollama: its configuration directory, command line,
  status reporting, rounds inside and outside agterm, the `unsandboxed` consent and the guard on its
  `extra_args`.

### Modified Capabilities

- `worker-config`: harness `pi` (applier only, provider `ollama` required), the keys `max_context`
  and `unsandboxed`, their validation, how a harness or provider switch treats them, `agk config`
  output, and how `max_context` reaches the claude and codex harnesses on every path (interactive,
  headless, inline review).
- `installation`: `agk setup` reports `pi` as an optional tool.

## Impact

- Code: `internal/config` (harness list, keys, validation, resolution), `internal/harness` (new pi
  driver, compaction wiring of the claude and codex drivers, pi `extra_args` guard), `internal/cli`
  (apply start/send for pi, run-directory files, `agk config` output, refusal of a pi reviewer),
  `internal/setup` (optional `pi`), `assets/` (pi status extension template).
- External: `pi` CLI (tested with 1.8.0) on `PATH` for a pi applier; claude 2.1.346 and codex 0.171.0
  for `max_context`.
- No change for users who set neither `max_context` nor harness `pi`.
- Out of scope: pi without a provider (cloud models through pi's own credentials), a pi reviewer, a
  sandbox for pi, and the Ollama runner's own memory behaviour.
