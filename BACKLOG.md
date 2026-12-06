# Backlog

Known bugs and follow-ups, newest first. Each entry becomes an OpenSpec change (`/agk-explore`)
when it is picked up.

## Follow-up: notice a live switch of an Ollama applier to auto mode

A user can switch a running Ollama applier to auto mode in its companion (Shift+Tab). Its safety
classifier then goes to the same local model and times out, so every tool call stalls. `agk apply
wait` could notice it (the agent status or the screen) and report it as `needs-human` with its own
reason. Out of scope of `ollama-applier-overnight`.

## Follow-up: compact the Ollama applier's context earlier

A local model re-reads 60-100k tokens of context after every cache miss, at a few hundred tokens per
second, so a long round loses minutes to each one. Compacting the applier's context earlier (an
auto-compact threshold, or a prompt rule to keep rounds short) would shrink what each miss re-reads.
Measure first with a real overnight run. Out of scope of `ollama-applier-overnight`.

## Follow-up: caches of other package managers in the Ollama applier's sandbox

A claude applier on Ollama can write outside the working directory only to the Go build and module
caches (`sandboxWriteDirs` in `internal/cli/apply_hook.go`, found with `go test` in the manual check
of `ollama-provider`). npm, yarn, pip and cargo caches (`~/.npm`, `~/Library/Caches/pip`,
`~/.cargo/registry`) are not writable although their registries are on the default network
allowlist, so installing dependencies there probably fails. Check each one with a real run and decide
whether a write allowlist entry or a config key (like `sandbox_domains`) is the right fix.
