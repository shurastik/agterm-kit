# Tasks

## 1. Companion commands under caffeinate

- [ ] 1.1 Add an `Env` field holding the caffeinate path (empty = no prefix); the real `Env` (`internal/cli/env.go`) sets it to `/usr/bin/caffeinate` only when that file exists and is executable (through the existing `IsExec`-style check, injectable). Verify with a unit test of the constructor's resolution: present and executable → path, missing or not executable → empty.
- [ ] 1.2 RED: tests that `agk apply start` (claude, codex, pi) and `agk review start` (diff and `--change`, codex and claude) inside agterm, with the field set, start the companion with `'/usr/bin/caffeinate' '-i' ` followed by exactly the command they produce with the field empty, including a worker with no `env` prefix and a provider worker with `-u` variables. Verify the tests fail.
- [ ] 1.3 GREEN: prefix the companion command in one place (`envCommand` or `startCompanion`'s caller), quoted like every other word. Verify 1.2 passes and `go test ./...` keeps every existing exact command assertion green with the field empty.

## 2. Inline turns under caffeinate

- [ ] 2.1 RED: test of a `harness` wrapper around a `StreamExec` that, given a caffeinate path, calls the inner exec with name `/usr/bin/caffeinate` and args `-i`, the original name, then the original args, passing dir, env, stdin and out through unchanged and returning the inner error as is; with an empty path it calls the inner exec unchanged. Verify the test fails.
- [ ] 2.2 GREEN: implement the wrapper and use it in `DefaultRuntime` with the path resolved like 1.1. Verify 2.1 passes; add a test (real `RunStreaming`, a temp script standing in for caffeinate that execs its args after `-i`) that a non-zero exit of the wrapped command still comes back as an error and that cancellation stops the whole group.
- [ ] 2.3 Verify headless applier and inline review paths go through `Runtime.Exec` only (no other `exec.Command` of a harness): `grep` for harness exec call sites and note the result in the task.

## 3. Docs and manual check

- [ ] 3.1 README.md: in the worker/companion section, say that on macOS every worker runs under `caffeinate -i`, so the Mac does not idle-sleep while a worker runs, on battery too (display sleep, lid close and a critically low battery still sleep it), that an open companion keeps it awake until closed, and that nothing changes on hosts without `/usr/bin/caffeinate`. Verify the paragraph renders and names no config key.
- [ ] 3.2 Manual check in agterm with the built binary: start a reviewer (`agk review start --change keep-mac-awake-during-runs`), confirm `pmset -g assertions` lists a `caffeinate` `PreventUserIdleSystemSleep` while it runs and that the agent status glyph still follows the reviewer's turns; close it with `agk review close` and confirm the assertion is gone. Record the observations in this task line.
- [ ] 3.3 Run `go build ./...`, `go vet ./...` and `go test ./...`; all pass.
