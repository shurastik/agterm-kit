# Proposal

## Why

`agk setup` wires the `agk-*` skills into Claude Code and Codex only, so a main session in pi has no
`agk-*` skills at all. pi reads user skills from `~/.agents/skills`, the shared Agent Skills
location, and agk already treats pi as a known tool (an optional dependency, an applier harness).

## What Changes

- `agk setup` also links every shipped `agk-*` skill into `~/.agents/skills` when pi is set up on the
  machine (its config directory, `$PI_CODING_AGENT_DIR` or `~/.pi/agent`, exists). Without pi the
  target is reported as skipped and `~/.agents` is not created.
- The rules that hold for the Claude Code and Codex skill links hold there too: idempotent, repoint,
  conflict on a real file or directory, removal of stale `agk-*` and legacy links, one plan for a
  skills directory shared by two agents, and refusal of that directory as the skills source.
- `agk setup` help, the usage text, `README.md`, `AGENTS.md` and the Homebrew caveats name pi.

Only the links change. The texts of the skills are not adapted to a pi main session (they are written
for Claude Code and Codex); that work is recorded as a backlog item.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `installation`: `agk setup` links the skills for pi into `~/.agents/skills` as a third agent.

## Impact

- Code: `internal/setup/plan.go` (agent list, link planning, source check), `internal/setup/apply.go` (creating
  the target of a dangling skills directory symlink), help text in
  `internal/cli/setup.go` and `internal/cli/main.go`; tests in both packages.
- Docs: `README.md`, `AGENTS.md`, `packaging/homebrew/agk.rb.tmpl`, the Purpose of the
  `installation` spec, one new `docs/backlog/` item.
- Users: a machine with pi gets new symlinks in `~/.agents/skills` at the next `agk setup`. Codex
  reads that directory too and lists a skill reached through two links to one file once.
- The pi applier is not affected: agk starts it with `--no-skills`.
