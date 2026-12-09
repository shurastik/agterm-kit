# Proposal

## Why

Worktree mode is off by default, and nothing asks about it. When it is off, every `agk apply start`
runs the applier in the main checkout. In `../ctf` two `/agk-autopilot` runs started appliers for
two changes, `scope-portrait-lock-to-touch` and `drop-weapons-on-disconnect`, in the same main
checkout a few minutes apart. Their edits mixed in one working tree, each code reviewer read the
other change's diff, and verify would check each change against both changes' code. The user found
out only after the fact. Nobody chose the checkout: the default did.

## What Changes

- The `agk-apply` skill asks the user where the applier runs before `agk apply start`. It asks only
  when the resolved `[applier] worktree` setting is false, the session is in the main checkout (not
  a linked worktree) and the request did not already name the mode. In Claude Code it asks with
  `AskUserQuestion`. Where that tool does not exist (Codex) it asks a plain question in chat and
  ends its turn. The question offers two options: a worktree (`--worktree`) or the current checkout
  (`--no-worktree`). The recommended option, listed first, is the worktree when the checkout has
  uncommitted changes outside `openspec/changes/<change>/`, and the current checkout otherwise.
- The `agk-autopilot` skill decides the same point without asking. With the setting false, in the
  main checkout, it picks a worktree when the checkout has uncommitted or untracked changes outside
  its own change directory: another change, another applier's edits, the user's own work. Otherwise
  it picks the current checkout. It decides in step 1, before the first plan review round, records
  the choice as an `[impl]` decision in `decisions.md`, and passes `--worktree` or `--no-worktree`
  to `agk apply start`. In the `../ctf` case the second run sees the first run's untracked change
  directory and goes to a worktree.
- With the setting true, or in a linked worktree, both skills keep today's behavior: no question
  and no decision.
- README: the worktree mode section says what the skills do when the setting is off.
- Evals: the stand-in `agk` gains `agk config` and plays worktree mode for `--worktree`. A new
  autopilot case covers the dirty checkout, and the existing cases check the clean checkout and the
  configured worktree mode.

No change to the `agk` binary.

## Capabilities

### New Capabilities
None.

### Modified Capabilities
- `change-worktree`: a requirement that the `agk-apply` skill asks for the mode before the start
  when worktree mode is off.
- `autopilot-workflow`: a requirement that the autopilot decides the mode from the state of the
  checkout and logs it.

## Impact

- `skills/agk-apply/SKILL.md`, `skills/agk-autopilot/SKILL.md`.
- `README.md` (worktree mode section, autopilot section).
- `evals/_fixtures/bin/agk` (`config`, `--worktree` and `--no-worktree` in `apply start`),
  `evals/_fixtures/test.sh`, `evals/README.md`, a new case `evals/cases/autopilot-dirty-checkout/`
  with its case plugin, and new graders in `autopilot-happy-path` and `autopilot-worktree`.
- No Go code and no CLI behavior change. `go test ./...` stays as it is.
