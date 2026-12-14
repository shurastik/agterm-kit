# Tasks

## 1. Measure what the harnesses accept

- [x] 1.1 Find the smallest `CLAUDE_CODE_AUTO_COMPACT_WINDOW` Claude Code 2.1.346 accepts: start
  `claude` with decreasing values (e.g. `200000`, `100000`, `60000`, `40000`, `32768`) and read the
  startup warning ("isn't a usable size … at least …k"). Record the value and the Claude Code version
  in `design.md` D2. Verify by one start just below it (warning shown) and one at it (no warning).
- [x] 1.2 Check with codex 0.171.0 that `-c model_auto_compact_token_limit=40000` is accepted
  (`codex exec -c model_auto_compact_token_limit=40000 --help` or a one-line `codex exec` run exits
  0 without a config error). Record the result in `design.md` D1.

## 2. Configuration: harness pi, `max_context`, `unsandboxed`

- [x] 2.1 Test first in `internal/config`: `pi` is a known harness for the applier; `[reviewer]
  harness = "pi"` and `ParseFlag` for `--reviewer pi@ollama:m` are refused naming the role; an
  applier resolving to `pi` without provider is refused; `permission_mode` on a pi applier is
  refused. Then implement (`Harnesses`, role-aware `ParseFlag`, `Layer.validate`, `state.check`).
  Verify with `go test ./internal/config/...`.
- [x] 2.2 Test first: `max_context` parses as a positive integer in both tables, a string or a value
  ≤ 0 is refused naming file and key, a harness/provider switch drops it, values below 32768 (and
  below the claude minimum from 1.1 for a claude worker) are refused naming key, source, harness and
  minimum. Then implement (`Layer.MaxContext`, `Worker.MaxContext`, `switchTo`, `state.check`).
  Verify with `go test ./internal/config/...`.
- [x] 2.3 Test first: `unsandboxed` is a boolean in `[applier]` only, refused in `[reviewer]` and as
  a non-boolean, kept across a harness/provider switch, default `false`. Then implement. Verify with
  `go test ./internal/config/...`.
- [x] 2.4 Test first in `internal/cli`: `agk config` prints `max_context` (when set) and
  `unsandboxed` with their sources, and `--reviewer pi…` exits 1. Then implement in `config.go`'s
  output. Verify with `go test ./internal/cli/...` and the worker-config scenarios of the delta.
- [x] 2.5 Document `max_context` and `unsandboxed` in README **Configuration** (keys table, sources,
  what a switch drops or keeps, `max_context` as each harness's compaction trigger and not a hard
  limit) and add the recommendation to the **Local models (Ollama)** section:
  why the context should stay below the machine's memory cliff, with the measured example (~67k on a
  36 GiB Mac with `inkling-2-mini:26b-a5b-dflash2-nvfp4`) and how to read `cache miss … cached=0` in
  `~/.ollama/logs/server.log`. Verify that every key and default named in the specs appears.

## 3. `max_context` for claude and codex

- [x] 3.1 Test first in `internal/harness`: the worker environment of a claude worker with
  `MaxContext` sets `CLAUDE_CODE_AUTO_COMPACT_WINDOW=<n>` (overriding the caller's value), with or
  without a provider; no variable without `MaxContext`. Then turn `ProviderEnv` into the worker's
  environment (provider variables plus compaction) and keep every caller on it. Verify with `go
  test ./internal/harness/...`.
- [x] 3.2 Test first: codex argv (interactive applier, interactive reviewer, `exec`, `exec … resume`)
  carries `-c model_auto_compact_token_limit=<n>` after the user's `extra_args` when `MaxContext` is
  set, and nothing otherwise. Then implement in `codexTuning`'s tail. Verify with `go test
  ./internal/harness/...`.
- [x] 3.3 Test first in `internal/cli`: the companion command line of a claude applier and of a
  claude reviewer with `max_context` carries `CLAUDE_CODE_AUTO_COMPACT_WINDOW`, and the inline
  review and headless applier turns get it in their environment (fake exec). Then fix any path that
  bypasses the worker environment. Verify with `go test ./internal/cli/...`.

## 4. pi driver and run configuration

- [x] 4.1 Add the pi status extension template to `assets/` (embedded): `agent_start` → `<agk>
  review hook active`, `agent_settled` → `<agk> review hook completed`, through `pi.exec` with a
  short timeout, errors ignored, no-op without `AGTERM_SESSION_ID`, no runtime imports. Test that
  the rendered file holds the agk path as a JSON string literal for a path with spaces and quotes.
  Verify with `go test ./assets/... ./internal/cli/...`.
- [x] 4.2 Test first: `agk apply start` for a pi applier writes `<run>/pi/models.json` (provider
  `ollama`, `baseUrl` `<endpoint>/v1`, the model, `contextWindow` only with `max_context`),
  `settings.json` (default provider and model, compaction on, no packages; with `max_context` N
  also `compaction.reserveTokens` and `keepRecentTokens` N/4, e.g. 8192 at 32768 and 15000 at
  60000; without it neither), `agk-status.ts`, and the rules file. Then implement in
  `applierFiles`. Verify with `go test ./internal/cli/...`.
- [x] 4.3 Test first in `internal/harness`: `Pi.Interactive` argv is `pi --agent-dir D --session-dir
  D/sessions --session-id S --provider ollama --model M [--thinking E] <extra_args> --no-extensions
  -e D/agk-status.ts --no-skills --no-prompt-templates --no-approve --offline
  --append-system-prompt <rules> <kickoff>`; `harness.New("pi")` returns it. Test the instruction
  files on temporary roots: `AGENTS.md` + `CLAUDE.md` adds `--append-system-prompt <root>/CLAUDE.md`
  before the kickoff; `AGENTS.override.md` + `CLAUDE.md` and `AGENTS.MD` + `CLAUDE.MD` likewise;
  only `CLAUDE.md` or only `AGENTS.md` adds nothing. Then implement. Verify with `go test
  ./internal/harness/...`.
- [x] 4.4 Test first: `Pi.Headless` runs the same argv with `--mode json`, the prompt on stdin, the
  run's session, and renders assistant text, bash commands and errors from a recorded JSONL sample
  through `termsafe` into the round log. Then implement. Verify with `go test
  ./internal/harness/...`.
- [x] 4.5 Test first in `internal/harness`: `CheckProviderArgs` for a pi worker refuses each flag of
  the delta's list as `--flag`, `--flag=value` and attached short form (including
  `--no-context-files` and `-nc`), refuses the bare `--`, and
  passes `--tools read,bash`. Add a `resolveConfig`/`ApplyStart` test in `internal/cli` that
  `extra_args = ["--"]` and `extra_args = ["-nc"]` each exit 1 naming `applier.extra_args` before
  any worktree, run directory or companion. Then implement. Verify with `go test ./internal/harness/... ./internal/cli/...`.

- [x] 4.6 Check the generated compaction settings against the installed pi 1.8.0: a small Node
  script outside the repository (not shipped) loads pi's compaction functions (`shouldCompact`,
  `prepareCompaction`) with the settings agk writes for N = 32768 and a synthetic history of 30000
  tokens, once with the cut between turns and once inside a turn, and verify that `shouldCompact` is
  true, `prepareCompaction` returns messages to summarize, and the kept tail is about 8192 tokens.
  Also record what pi does when stubbed summaries leave the context above N (expected per D1: no
  further compaction, the full context is sent); the check passes when pi behaves as D1 describes.
  Record the results in `design.md` D1.

## 5. pi applier in `agk apply`

- [x] 5.1 Test first in `internal/cli`: `agk apply start --applier pi@ollama:m` without
  `unsandboxed` exits 1 naming the key, before the provider check, pull, worktree and run directory
  (fake git and agterm record no calls); with it, the run records a session id, `worker.json` holds
  `unsandboxed` and `max_context`, and the companion is `<change> · pi-apply r1` running the pi argv.
  Then implement in `ApplyStart`. Verify with `go test ./internal/cli/...`.
- [x] 5.2 Test first: outside agterm the pi applier's round 1 and a round 2 from `agk apply send`
  run headless in the same session; inside agterm `agk apply send` types the kickoff line into the
  same companion once the status is `completed`. Then implement (`ApplySend` builds pi's files,
  `inlineRules` false for pi). Verify with `go test ./internal/cli/...`.
- [x] 5.3 Add `pi` to `setup.Optional` with a test that `agk setup` reports it missing as optional
  and exits 0. Verify with `go test ./internal/setup/...`.
- [x] 5.4 Document the pi applier in README: **Requirements** (`pi`, optional, tested 1.8.0),
  **Local models (Ollama)** (`--applier pi@ollama:<model>`, what agk passes and what it does not
  load, that the user's `~/.pi/agent` is not used, how `max_context` sets pi's trigger at 3N/4 and
  that `max_context` is a compaction trigger, not a hard limit: long summaries can make pi compact
  again or leave the context above it, in which case raise it), and a plain warning that a pi applier has no
  sandbox and needs `unsandboxed = true`. Verify the text matches the pi-applier delta.

## 6. Integration

- [x] 6.1 Run the gates: `go build ./... && go vet ./... && go test ./...`; verify all green.
- [x] 6.2 Manual check in agterm with a real pi 1.8.0 and Ollama: `agk apply start <test change>
  --applier pi@ollama:<model>` with `unsandboxed = true` and `max_context = 40000`; verify the
  companion reaches `active`, the agent status turns `completed` at the turn end, `agk apply send`
  submits the typed line (Enter is not turned into a newline), and pi starts compacting at about
  30000 tokens (3N/4) (pi's compaction entry in `<run>/pi/sessions/`); record the context size after
  it. Use a
  test repository with both `AGENTS.md` and `CLAUDE.md` carrying distinct markers and ask the
  applier to quote both. If the typed line is not submitted, find pi's
  paste setting, put it in the generated `settings.json` with a test, and repeat. Record the
  outcome in `design.md`.
- [x] 6.3 Manual check of the claude path: a claude applier on Ollama with `max_context = <the
  minimum from 1.1>` starts compacting at or before that size (Claude Code's compaction message in
  the companion); record the observed trigger in `design.md` D1.

## Workflow follow-up

- Codex review of the diff until clean, then `/openspec-verify-change` with 0 CRITICAL, then
  `/agk-archive`.
