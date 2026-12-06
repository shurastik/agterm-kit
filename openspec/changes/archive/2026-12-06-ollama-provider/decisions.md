# Decisions

These are the decisions the model took in place of the user during the autopilot run (`/agk-autopilot`).
The user confirmed during exploration: support for both roles and both harnesses, a `provider` preset
instead of hand-written environment variables, the flag form `HARNESS[@PROVIDER][:MODEL]`, no `auto`
mode on Ollama, `acceptEdits` + sandbox + deny rules for a claude applier on Ollama, and a network
allowlist made of a default list shipped with agk plus `sandbox_domains` in the config. Everything
below was decided by the model.

## D1 [scope] Model required with a provider
- Open: whether a worker on `ollama` may leave `model` unset.
- Decision: a provider without a model is a resolution error.
- Why: Ollama has no default model; an unset model would start a companion that fails on its first turn.

## D2 [scope] Endpoint and credentials
- Open: how the worker finds the Ollama server, and how cloud models authenticate.
- Decision: endpoint from the caller's `OLLAMA_HOST` (scheme and port `11434` added when missing), else `http://localhost:11434`, pinned in the run; no API key settings at all, cloud models go through the local server after `ollama signin`.
- Why: `OLLAMA_HOST` is Ollama's own variable; keeping keys out of agk keeps secrets out of companion command lines and config files.

## D3 [scope] `auto` with Ollama is an error, not a silent substitution
- Open: what happens when the config sets `permission_mode = "auto"` for a claude applier on Ollama.
- Decision: resolution fails naming the key and its source; any other mode (`acceptEdits` default, `bypassPermissions`, ...) stays a user choice, with the sandbox on in every case.
- Why: a silent switch would hide that the configured mode is not what runs; the spike showed `auto` stalls behind Ollama.

## D4 [scope] Scope of `sandbox_domains`
- Open: where `sandbox_domains` is valid and what a harness or provider switch does with it.
- Decision: only under `[applier]` in files, and only effective for a claude applier on `ollama` (anything else is a resolution error); a harness or provider switch drops it like `model`.
- Why: it only means something for the sandboxed applier; dropping it on a switch keeps a flag override like `--applier codex` from failing on a file value meant for another worker.

## D5 [scope] A flag without `@PROVIDER` means no provider
- Open: whether `--applier claude:sonnet` keeps a provider set in a file.
- Decision: no `@PROVIDER` in the flag means the harness's own service, a provider switch.
- Why: a flag should describe the whole worker identity; otherwise `claude:sonnet` would ask Ollama for `sonnet`.

## D6 [scope] Provider check before a run
- Open: whether agk checks the server and model before starting (left open in exploration).
- Decision: `agk apply start` and `agk review start` call `GET <endpoint>/api/tags` before creating anything and exit 1 naming the endpoint or `ollama pull <model>`; re-review and follow-up rounds do not check again.
- Why: a dead server or missing model otherwise shows up as a companion that hangs; later rounds already proved the server and fail visibly in the worker.

## D7 [scope] Sandbox hardening and web tools
- Open: how a sandboxed applier behaves on a host outside the allowlist in a companion (left open in exploration), and its web tools.
- Decision: `network.strictAllowlist: true`, `allowUnsandboxedCommands: false`, `failIfUnavailable: true`; `WebFetch` and `WebSearch` denied.
- Why: strict allowlist denies without a permission prompt, so the applier never stalls on `needs-human`; the web tools are outside the sandbox and would prompt; a missing sandbox must fail rather than run unconfined.

## D8 [scope] Same-worker warning across harnesses
- Open: whether `claude@ollama:m` reviewing `codex@ollama:m` counts as the same worker.
- Decision: yes, the same non-native provider with the same model warns whatever the harnesses.
- Why: the independence of a review comes from the model, not from the agent shell around it.

## D9 [scope] Default sandbox domains
- Open: which hosts the default allowlist holds.
- Decision: Go proxy and checksum DB plus `storage.googleapis.com`, GitHub hosts, npm/yarn registries, PyPI, crates.io hosts; kept in an embedded asset.
- Why: covers dependency installation for the stacks in the user's workspace (Go, Node, Python) plus Rust, without opening the general internet.

## D10 [scope] No timeout or effort changes
- Open: `--effort` for non-Anthropic models, slow local models, Ollama's context length.
- Decision: `effort` passes through unchanged; wait and send timeouts stay; README advises `OLLAMA_CONTEXT_LENGTH` of 64k or more and notes speed and effort.
- Why: none of them has a measured failure; changing defaults without evidence would affect native workers too.

## D11 [impl] Provider as a worker key with a driver layer
- Open: provider as a third harness, a generic `env` key, or a worker key.
- Decision: `provider` on `config.Worker`; drivers report environment pairs and codex flags; `envCommand` and `Runtime.stream` append the pairs after the inherited environment.
- Why: keeps one driver per harness, reuses the existing `env K=V` prefix, and lets the provider override inherited `ANTHROPIC_*` values.

## D12 [impl] Codex endpoint through `CODEX_OSS_BASE_URL`
- Open: how codex learns a non-default Ollama endpoint.
- Decision: set `CODEX_OSS_BASE_URL=<endpoint>/v1` next to `--oss --local-provider ollama`.
- Why: codex 0.171 reads that variable for its OSS provider; it avoids a `-c model_providers...` override of a built-in provider.

## D13 [impl] Change name
- Open: the change name.
- Decision: `ollama-provider`.
- Why: names the feature as users will configure it.

## D14 [scope] A claude worker on Ollama ignores the user's Claude settings files
- Open: plan round 1, "Исключите унаследованные обходы sandbox из эффективных настроек" and "Закрепите маршрут Ollama с учётом настроек окружения Claude" (acted on).
- Decision: the claude applier on `ollama` runs with `--setting-sources ""` (the reviewer already runs `--restricted`); agk's applier settings add the reviewer's agent-status hooks so agterm still sees turn ends; managed settings still apply.
- Why: Claude merges sandbox lists across sources and lets settings `env` override the process; isolating the sources is the only way the endpoint and the sandbox are agk's alone, and refusing on conflicting keys would have to track every such key. Verified: with `--setting-sources ""` none of the user's hooks fire.

## D15 [scope] Provider workers refuse rerouting `extra_args`
- Open: plan round 1, "Защитите обязательные флаги applier от переопределения через extra_args" (acted on).
- Decision: for workers with a provider, `extra_args` that set the model, settings, setting sources, `--bare`, permission mode or skip flags, extra directories (claude), or the model, OSS provider, profile or `model_provider` keys (codex) are refused at resolution; the claude applier's mandatory flags move after the tuning for provider workers only.
- Why: the last `--settings` or `--permission-mode` wins in claude, so one user argument would drop the sandbox or bring back `auto`; native workers keep today's freedom and argv.

## D16 [scope] Other Claude backends removed from a claude worker on Ollama
- Open: plan round 1, the `CLAUDE_CODE_USE_BEDROCK` / `VERTEX` part of "Закрепите маршрут Ollama" (acted on).
- Decision: remove every backend selector of Claude Code 2.1.337 (`CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_VERTEX`, `CLAUDE_CODE_USE_FOUNDRY`, `CLAUDE_CODE_USE_ANTHROPIC_AWS`, `CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD`, `CLAUDE_CODE_USE_MANTLE`, `CLAUDE_CODE_USE_GATEWAY` and `CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST`; plan round 2 named the missing ones), and `ANTHROPIC_UNIX_SOCKET` (code review round 1: it reroutes the transport past `ANTHROPIC_BASE_URL`), from the worker's environment (`env -u` in the companion command, dropped in headless runs), and also map `ANTHROPIC_SMALL_FAST_MODEL` and `CLAUDE_CODE_SUBAGENT_MODEL` to the model.
- Why: those selectors win over `ANTHROPIC_BASE_URL`; the extra model variables keep background and subagent calls on the local model.

## D17 [scope] Go caches writable in the applier sandbox
- Open: applier round 1 found `go test ./...` failing in the sandbox on `~/Library/Caches/go-build` (design risk 1, the build cache rather than the module cache).
- Decision: accept the applier's fix: the sandbox block sets `sandbox.filesystem.allowWrite` to `~/Library/Caches/go-build`, `~/.cache/go-build` and `~/go/pkg/mod`; npm, pip and cargo caches stay closed and are a BACKLOG follow-up.
- Why: without the Go build cache the applier cannot run the tests TDD needs; only the Go caches were verified end to end, so only they are opened. A sandboxed process can now write into the shared Go module cache, which Go verifies against `go.sum`.
