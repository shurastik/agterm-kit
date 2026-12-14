# Backlog

Known bugs and follow-ups, newest first. Each entry becomes an OpenSpec change (`/agk-explore`)
when it is picked up.

## Follow-up: the agk skills do not mention the pi applier

`skills/agk-apply/SKILL.md` describes the applier as "claude by default, or codex". After
`pi-applier-context-budget` it can also be pi (`pi@ollama:<model>`, with
`[applier] unsandboxed = true`). Say so in the skill, including that a pi applier is unsandboxed and
that the session must not set the consent for the user. Found during `pi-applier-context-budget`.

## Bug: a bare `--` in `extra_args` disables agk's mandatory worker flags

agk puts its mandatory flags after the user's `extra_args` (claude provider applier: `--settings`,
`--setting-sources ""`, `--strict-mcp-config`; claude reviewer: `--restricted` settings; codex
reviewer: sandbox flags). A bare `--` in `extra_args` would end option parsing there if the harness
honours it, turning those flags into prompt text and dropping the sandbox or the read-only mode.
`CheckReviewerArgs` and `CheckProviderArgs` do not refuse it. Check how claude and codex parse `--`
and refuse it in both guards. Found by the plan review of `pi-applier-context-budget`, which refuses
it for pi.

## Follow-up: pi beyond the unsandboxed Ollama applier

`pi-applier-context-budget` adds pi only as an applier on Ollama, unsandboxed with explicit consent.
Left out: a sandbox for pi (`srt` from `@anthropic-ai/sandbox-runtime` around the whole process, or
Seatbelt with a localhost-only network), pi without a provider (cloud models through pi's own
credentials, which needs the user's `~/.pi/agent` or a copy of its auth), and a pi reviewer (needs a
harness-enforced read-only mode first).

## Bug: the eval stand-in starts a run on `agk review start --help`

`evals/_fixtures/bin/agk` skips unknown flags of `review start`, so `--help` creates a review run
instead of printing help. An autopilot agent that looks up the flags then fails the
`every-start-carries-autopilot` grader (seen once in `autopilot-happy-path`). Make `--help` print
usage and start nothing, like the real command. Found during `ask-worktree-before-apply`.

## Bug: the eval stand-in's plan commit message differs from the real one

`evals/_fixtures/bin/agk` commits the plan in worktree mode as `chore(openspec): plan <change> (agk
apply start)`, while `agk apply start` uses `docs(openspec): plan <change>` (`planCommitMessage` in
`internal/cli/worktree.go`). `evals/_fixtures/test.sh` pins the stand-in's text. Align both with the
real message and check the graders of `autopilot-worktree`. Found during
`ask-worktree-before-apply`.

## Follow-up: notice a live switch of an Ollama applier to auto mode

A user can switch a running Ollama applier to auto mode in its companion (Shift+Tab). Its safety
classifier then goes to the same local model and times out, so every tool call stalls. `agk apply
wait` could notice it (the agent status or the screen) and report it as `needs-human` with its own
reason. Out of scope of `ollama-applier-overnight`.

## Follow-up: caches of other package managers in the Ollama applier's sandbox

A claude applier on Ollama can write outside the working directory only to the Go build and module
caches (`sandboxWriteDirs` in `internal/cli/apply_hook.go`, found with `go test` in the manual check
of `ollama-provider`). npm, yarn, pip and cargo caches (`~/.npm`, `~/Library/Caches/pip`,
`~/.cargo/registry`) are not writable although their registries are on the default network
allowlist, so installing dependencies there probably fails. Check each one with a real run and decide
whether a write allowlist entry or a config key (like `sandbox_domains`) is the right fix.
