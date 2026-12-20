# Backlog

Known bugs and follow-ups, newest first. Each entry becomes an OpenSpec change (`/agk-explore`)
when it is picked up.

## Bug: `agk review wait` reports `needs-human` / `no-output` while a codex reviewer is still working

In the workspace plan review `migrate-backlogs-to-docs-backlog` (run `.agk/reviews/20261220-103913`)
`agk review wait` returned `{"status":"needs-human","reason":"no-output"}` three times, in rounds 1
and 2, while the codex companion was visibly busy ("Working (2m 20s)", running shell checks). Each
time a second `wait` later returned `completed` with a normal `review.json`. No question or
permission prompt was ever open. `wait` should keep waiting while the agent status is active (or
the screen shows a running turn) instead of treating a not-yet-written output as a human gate.
Found during that review.

## Bug: `agk finish` deletes the change's run artifacts with the worktree

In worktree mode the applier and the code reviewer keep their runs under the worktree's own
`.agk/` (`.worktrees/<change>/.agk/applies/<run>/`, `.agk/reviews/<run>/`). `agk finish` removes
the worktree, and with it every round report, `compactions.jsonl`, marker, review round and the pi
session log in `<run>/pi/sessions/`. After the merge nothing is left to analyse a run with: the pi
run of `pi-generation-loop-guard` (`20261217-174715`) could only be reconstructed from an outside
monitor log and Ollama's server log. Before removing the worktree, move its `.agk/applies/` and
`.agk/reviews/` runs into the main checkout's `.agk/` (keeping the run names, which are timestamps
and do not collide), or into a per-change archive dir; say in `agk finish`'s output where they went.
Found while analysing that run.

## Follow-up: `agk apply send` cannot interrupt a running turn

`agk apply send` waits for the worker's turn to end (600 s by default), then types the kickoff line.
A pi applier stuck in one endless response never ends its turn: in the ctf run `20261216-170858`
two sends timed out after 10 minutes each and rolled `round` back from 2 to 1, and only the user's
Esc in the companion unblocked it. Add `agk apply send --interrupt`: a flag file in the run dir that
agk's pi status extension checks on `message_update` and answers with `ctx.abort()`, after which
the send types the line as usual. Found while monitoring that run.

## Follow-up: an aborted pi response stays in the session context

When a pi turn is aborted, the aborted assistant message is dropped from the messages pi sends to
the model (the extension's `context` hook), but it stays in the session file, so pi's context
estimate still counts it and a compaction summarizes it. In the ctf run `20261216-170858` one of
932,772 characters after a 9-hour repetition loop, recorded with usage 0, made the next round
start with a compaction that fit only because the Ollama runner had a 262K context. Strip or
truncate aborted responses from the session file itself (or from the compaction summary), so a
loop's text never reaches the model or the summary again. Found while monitoring that run.

## Follow-up: the plan review misses a task that breaks an existing test

In the ctf change `smooth-own-camera` the design changed the hard-snap condition while the tasks
required every existing test to stay green unchanged; one existing test asserted the old behaviour.
Neither the planner nor the plan review (`agk review start --change`) caught it, and the pi applier
spent 75 minutes in a repetition loop on the contradiction until decision D12 was sent. Have the
plan review check that a task whose change breaks an existing test names that test and its new
expectation. Found while monitoring the ctf run `20261216-170858`.

## Follow-up: give a pi applier per-task context instead of the whole plan

The ctf change `smooth-own-camera` had about 65K tokens of plan artifacts (instructions JSON, design,
spec, tasks, proposal). The pi applier read them in full despite the prompt's "read the proposal
and design once" rule, and its first compaction came after 9 minutes at a 128K window. Feed the
applier the current task with the design and spec sections it names (an extension hook that injects
them per task, or a per-task prompt), instead of relying on the model to read selectively. Found
while monitoring the ctf run `20261216-170858`.

## Follow-up: forbid worktree-mutating checks and reading secrets in the applier rules

Seen in pi applier runs: `git stash` in the main checkout to check a test against the old code
(games-tracker `20261216-084608`), backups of production files in `/tmp` for mutation checks (ctf
`20261216-170858`), and `cat .env` that put the IGDB client secret into the session log and the
model's context (games-tracker `20261216-084608`; the log was deleted by hand). Add to the applier
rules: no `git stash`, checkout or other operation that rewrites the working tree to test a
hypothesis, and never read the values of secret files (`.env*`, credentials); read their keys only.
Found while monitoring those runs.

## Upstream bug: Ollama drops the prompt cache for a matching prefix

In pi applier runs on Ollama (`inkling-2-mini:26b-a5b-dflash2-nvfp4`, MLX runner) many requests log
a matching prefix but no cached tokens (matched > 0, cached = 0) and re-process the whole prompt:
78 such requests, about 152 minutes, in the games-tracker run `20261216-084608`; 108, about 196
minutes including generation, in the ctf run `20261216-170858`. That is 40 to 50% of the model's
time. Not agk's code: reproduce with a minimal client and report it to Ollama, or check whether
another runner or setting keeps the cache. Found while monitoring those runs.

## Upstream bug: pi duplicates the `<read-files>` block on every compaction

pi 1.10.0 appends `<read-files>` (and `<modified-files>`) to every compaction summary
(`formatFileOperations` in `dist/core/compaction/compaction.js`). On the next compaction the update
prompt gets the previous summary with that block inside, the model copies it into the new summary,
and pi appends a fresh block: in the ctf run `20261214-211940` the last summary held five copies. It
inflates every summary a little more on each compaction. Not agk's code: report it to pi, or strip
earlier blocks if agk ends up rewriting summaries. Found while analysing that run.

## Bug: the pi applier's status extension lands in the project's source tree

`piConfig` writes pi's whole configuration to `<repo>/.agk/applies/<run>/pi/`, including agk's
status extension `agk-status.ts`. `.agk/` is git-ignored but sits inside the working tree, so the
project's own tooling picks up the `.ts` file: in games-tracker (run `20261214-203515`,
`drop-unused-hours-columns`) `npm run lint` failed on it, and the applier added `.agk` to the
ESLint ignores of `tools/eslint-config/index.mjs` to get the gate green (commit `329899b`). `tsc`
with a broad `include`, vitest or other globbing tools can trip the same way. Keep the extension (or
the whole pi agent dir) outside the working tree, for example in a per-run directory under the
user's cache dir with `<run>/pi` pointing to it, or give it a name no TS/JS tooling matches. Found
while measuring the pi applier's speed in games-tracker.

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
