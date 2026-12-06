# Proposal

## Why

A claude applier on a local Ollama model is slow, so it is meant to run unattended, overnight. A run
on 2026-12-06 (games-tracker, change `fix-media-viewer-focus-spec-race`, run
`.agk/applies/20261206-121520`) stopped five times for a human and finished no task in about six
hours:

- Every background Bash command (`run_in_background`) opened a permission prompt
  (`bashMiss:no-rule-match`, `bashMiss:too-complex`): `autoAllowBashIfSandboxed` covers only
  foreground commands, and agk's settings have no `allow` rule.
- The E2E gate could not start its server: `listen EPERM: operation not permitted 127.0.0.1`. The
  sandbox does not allow binding a local port, and editing the settings of a live run did not take
  effect, so two rounds ended `blocked` with 0/5 tasks.
- After a second `needs-human`, the autopilot session stopped waiting; the round ended unseen and
  sat there for 13 minutes until the user typed into the main session.
- A turn ended on an API error ("There's an issue with the selected model"), with no report, and
  the run sat idle for two hours.

Separately, the applier starts with about 28k tokens of prompt, partly MCP servers, plugins and
skills that it never uses. A local model reads that slowly, and pays it again after every cache
miss.

## What Changes

- A claude applier on a provider gets the `allow` rule `Bash` in its settings, so every Bash
  command, foreground or background, runs without a permission prompt. Confinement stays with the
  sandbox (no unsandboxed commands) and agk's deny rules.
- Its sandbox allows binding local ports (`allowLocalBinding`) from the start, so test servers and
  E2E gates run.
- Its argv adds `--strict-mcp-config` and `--disable-slash-commands`: no MCP servers, no skills or
  custom commands.
- A claude applier's turn that ends on an API error (the `StopFailure` hook) is recorded as failed,
  and `agk apply wait` retries it: after a pause it types the round's kickoff line again, up to a
  limit, then prints `needs-human` with reason `api-error`.
- `agk apply wait` run again on a `needs-human` it already reported, with nothing changed since,
  waits for a change (the prompt answered, a new turn, the report) instead of printing the same
  outcome at once, so "wait again" is a real wait.
- The `agk-autopilot` skill, on `needs-human`, always starts the next wait before it ends its turn;
  it never leaves the run without a wait in flight.
- Out of scope (to `BACKLOG.md`): noticing a live switch of the applier to auto mode on a provider;
  compacting the applier's context earlier.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `model-provider`: the sandboxed claude applier runs every Bash command without a prompt, may bind
  local ports, and starts without MCP servers, skills and custom commands.
- `apply-worker`: a claude turn that ended on an API error is retried by `agk apply wait`, and a
  repeated wait on an unchanged `needs-human` waits for a change.
- `autopilot-workflow`: on `needs-human` the skill always starts the next wait before ending its
  turn.

## Impact

- `internal/cli/apply_hook.go` (settings: `allow`, `allowLocalBinding`, the `StopFailure` hook
  event), `internal/apply/turn.go` (failed turn state), `internal/apply/report.go` (`api-error`
  reason), `internal/cli/apply_wait.go` (retry, repeated-wait marker), `internal/harness/claude.go`
  (provider applier argv).
- `skills/agk-autopilot/SKILL.md`, `skills/agk-apply/SKILL.md` (the new reason and the retry);
  `evals/` cases of `agk-autopilot` if one covers `needs-human`.
- `README.md`: the provider applier's sandbox and flags, the API-error retry.
- Runs started by an older agk keep their settings; the retry needs the new hook, so it applies to
  new runs only.
