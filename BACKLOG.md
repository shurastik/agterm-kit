# Backlog

Known bugs and follow-ups, newest first. Each entry becomes an OpenSpec change (`/agk-explore`)
when it is picked up.

## Follow-up: caches of other package managers in the Ollama applier's sandbox

A claude applier on Ollama can write outside the working directory only to the Go build and module
caches (`sandboxWriteDirs` in `internal/cli/apply_hook.go`, found with `go test` in the manual check
of `ollama-provider`). npm, yarn, pip and cargo caches (`~/.npm`, `~/Library/Caches/pip`,
`~/.cargo/registry`) are not writable although their registries are on the default network
allowlist, so installing dependencies there probably fails. Check each one with a real run and decide
whether a write allowlist entry or a config key (like `sandbox_domains`) is the right fix.
