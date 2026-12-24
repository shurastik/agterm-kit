# AGENTS.md

This file provides guidance to coding agents working in this repository.

## Overview

agterm-kit (`agk`) is a Go CLI that wires coding-agent workflows into [agterm](https://agterm.app)
companions through `agtermctl`. It runs two workers next to the main agent session, each in its own
visible terminal companion:

- the **applier** (`agk apply`): an interactive, autonomous claude, codex or pi session (pi: on
  Ollama only, unsandboxed, with `[applier] unsandboxed = true`) that implements
  an OpenSpec change and later fixes findings it is sent, reporting each round in a file;
- the **reviewer** (`agk review`): a read-only codex or claude review of the diff with structured
  findings. In agterm it is an interactive harness session you can talk to: it writes its findings to
  a file that `agk review wait` validates, and a re-review is typed into the same live session.
  Outside agterm it runs headless and inline (`codex exec` / `claude -p` with the bundled schema).

The reviewer also reviews plans: `agk review start --change <name>` checks an OpenSpec change's
artifacts instead of a diff. The `agk-propose` skill (`/agk-propose`) runs the plan step around it:
the project's `openspec-propose` workflow writes the change, the reviewer reviews it until it
approves, the user annotates it in revdiff, and the skill stops before implementation. The
`agk-explore` skill (`/agk-explore`) is the step before it: it follows the project's
`openspec-explore` workflow and hands a settled idea to `/agk-propose` instead of `/openspec-propose`.
The `agk-archive` skill (`/agk-archive`) is the close step: it archives through the project's
`openspec-archive-change` only after the last code review approved the code as it is now (this
session's own `agk review` results plus `agk review fresh`, else a fallback `agk review start
--base`) and `openspec-verify-change` passed after it with 0 CRITICAL, then closes the change's
applier and reviewer companions. It never fixes anything or pushes, and never commits in the main
checkout. In a change worktree (branch `<change>` with `branch.<change>.agkBase`, made by `agk apply
start` in worktree mode) it also commits the code and runs `agk sync` before the gates, syncs again
before the archive, commits the archive and merges with `agk finish`.

The `agk-autopilot` skill (`/agk-autopilot <idea>`) runs the whole loop unattended: it writes the
change, reviews the plan until it approves (no revdiff), has the applier implement it, reviews the
diff and sends the accepted findings to the applier, and runs `openspec-verify-change` until it
reports 0 CRITICAL, checking `agk review fresh` after each approve and verify. The model decides
every point the other skills would ask the user about and records it in
`openspec/changes/<change>/decisions.md` (`[scope]` / `[impl]` entries); it stops only for
`needs-human`, `cancelled`, an `agk` error or a review loop past 5 rounds per reviewer, ends with a
report and `/agk-archive <change>` as the next step, closes the applier and the reviewers on a
finished run, and never archives, commits, pushes or runs `agk finish`.

Which harness and model each role uses comes from flags, `.agk.toml` and `~/.config/agk/config.toml`.
Installed with Homebrew; `agk setup` links the agent skills that teach the main session the loop.

## Commands

```bash
go build -o .bin/agk ./cmd/agk   # Build binary
go test ./...                    # Unit tests
go vet ./...                     # Vet
go mod tidy                      # Sync deps
scripts/eval-skills.sh           # Skill evals (claude plugin eval; spends API usage, not in go test)
```

## Install and usage

Installation, the quick start and the worker configuration (TOML layers, keys, `agk config`) are
documented for users in [README.md](README.md); do not duplicate them here. Dev loop from a checkout:
`go build -o .bin/agk ./cmd/agk && .bin/agk setup --skills-dir ./skills`.

The commands, for an agent driving `agk` (`agk --help` has the flags):

```bash
agk apply start <change> [--applier H[@P][:M]] [--worktree | --no-worktree] [--no-pull] [--autopilot]
                                             # applier companion; prints {"companion","dir","started","worktree","pulled"};
                                             # worktree mode ([applier] worktree = true): pull the base --ff-only
                                             # (--no-pull skips), commit the plan, run in .worktrees/<change>
agk apply wait <dir>                         # {"status":"done|blocked|needs-human|cancelled|running","round":K,...}
                                             # claude run with turn hooks (turn.json): a turn that ended with background
                                             # work in flight is a pause: running + "reason":"background"
                                             # usage limit: running + "reason":"limit" + resets_at
agk apply send <dir> (<file>|--stdin)        # next round with findings/notes once the turn is over
agk apply close <dir>
agk review start [--base main [--for <change>] | --change <change>] [--reviewer H[@P][:M]] [--autopilot]
                                             # reviewer companion; prints {"companion","dir","started"}
                                             # (inline: {"companion":null,"dir"});
                                             # --change reviews an OpenSpec change's plan, not a diff
agk review wait <dir> [--timeout SECONDS]    # {"status":"completed|blocked|needs-human|cancelled|running","round":K,...}
                                             # needs-human + reason no-output|permission|limit: the reviewer needs the user;
                                             # running + reason limit + resets_at: waiting out a usage limit
agk review send <dir> [--note FILE] [--timeout SECONDS]
                                             # re-review round, typed into the same reviewer session once its turn
                                             # is over (default 600 s)
agk review fresh <dir>                       # {"fresh":true|false,"round":K,"merge_base":"<sha>"}: read-only; does the
                                             # current diff scope, read against the round's recorded merge base
                                             # (rounds/<k>/merge-base), still match its fingerprint (rounds/<k>/scope.sha256)?
                                             # a commit on the base branch keeps it fresh, an edit or a rebase does not;
                                             # a recorded merge base no longer an ancestor of HEAD is stale; a round without
                                             # merge-base uses merge-base(run base, HEAD); a plan run, a round without a
                                             # fingerprint, a merge base missing from the repo or a bad dir exits 1
agk review close <dir>
agk autopilot on|off                         # sidebar mark of the calling agterm session: on sets the info line
                                             # "🤖 autopilot" (1200 s expiry, refreshed by the waits and sends of
                                             # --autopilot runs while it is live), off clears it; prints
                                             # {"session":"<id>"|null,"marked":<bool>}; no-op outside agterm
agk sync <change> [--no-pull]                # worktree mode: pull the base --ff-only (skipped without upstream or
                                             # --no-pull), rebase branch <change> onto it in .worktrees/<change>;
                                             # {"change","base","pulled","rebased","head"}; a conflict aborts, exit 1
agk finish <change>                          # worktree mode: needs a clean, archived, synced worktree; ff-merges the
                                             # base in the main checkout (no pull, no rebase), closes the worktree's
                                             # run companions, removes it, deletes the branch;
                                             # {"change","base","head","closed"}; a rerun completes what is left
agk config                                   # resolved workers and the source of every value
agk setup [--skills-dir DIR] [--dry-run]
agk version
```

The agent-facing workflows live in `skills/agk-apply/SKILL.md`, `skills/agk-review/SKILL.md`,
`skills/agk-explore/SKILL.md` (the brainstorm step: `/agk-explore` follows `openspec-explore` and
names `/agk-propose` at the handoff), `skills/agk-propose/SKILL.md` (the plan step:
`/agk-propose` writes a change, reviews it with `agk review start --change` and the user's revdiff
pass, and stops before `agk apply`) and `skills/agk-archive/SKILL.md` (the close step:
`/agk-archive` checks the review and verify gates, archives and closes the change's companions) and
`skills/agk-autopilot/SKILL.md` (the unattended run: `/agk-autopilot` follows `agk-propose` steps
0 to 2, `agk-apply`, `agk-review` and `openspec-verify-change`, decides instead of asking, logs the
decisions and stops before `/agk-archive`).

## Layout

| Path | Purpose |
|------|---------|
| `cmd/agk/` | CLI entry point and subcommands |
| `internal/agterm/` | `Ctl` interface over `agtermctl` (exec + `--json`: companions, status, info, wait, type, text) and a fake for tests |
| `internal/config/` | Worker configuration: TOML layers, flags (`HARNESS[@PROVIDER][:MODEL]`), resolution with per-key sources; worker identity is (harness, provider); `provider` (`ollama`), `sandbox_domains`, `max_context` (with per-harness minimum), `unsandboxed`, the Ollama endpoint normalization |
| `internal/harness/` | `Driver` per harness (claude, codex, pi): interactive applier and reviewer argv, headless applier turn, structured inline review turn; reviewer `extra_args` guard; worker environment (`WorkerEnv`: provider variables to set and remove, claude's compaction window; codex `--oss` and compaction flags; `CheckProviderArgs`); event-stream rendering; `RunStreaming` |
| `internal/worktree/` | Real-git operations of worktree mode (`Git`): locate the main checkout and `.worktrees/<change>`, pull `--ff-only`, plan commit through a pathspec, `worktree add` with `branch.<change>.agkBase`, status, archived-on-branch, rebase with abort, ff-only merge, remove, `branch -d`; tested on temporary repositories with a bare `origin` |
| `internal/rundir/` | `.agk/<kind>/<run>/` directories: numbering, rounds, `worker.json` |
| `internal/apply/` | Applier prompts and rules, round report validation, wait decision, openspec state |
| `internal/limit/` | Usage limit messages: codex's screen, claude's `StopFailure` input, the reset time; no I/O |
| `internal/review/` | Review scope from git (with a working-tree fingerprint per diff round), prompts (with the output-file variant) and the fix-up prompt, review JSON parse/validate, wait decision (`Decide`), info lines |
| `internal/cli/` | Subcommands over an injectable `Env` (Ctl, Driver, Collect, clock, ...); `worker.go` holds the plumbing both workers share (start handshake, sliced waits, typing a line once the turn is over) |
| `internal/fsx/` | `ReplaceFile`: temp file + rename, never writes through symlinks |
| `internal/setup/` | `agk setup`: skills dir resolution, link/ignore/dependency plan, apply |
| `internal/termsafe/` | Keeps untrusted model output from driving a terminal: control characters and bidi overrides become visible escapes |
| `internal/buildinfo/` | `Version`, stamped with `-ldflags -X` at release |
| `assets/` | Embedded files: review schema and prompts (incl. the fix-up prompt), applier prompts and rules, claude deny settings, reviewer tool list, pi status extension |
| `skills/` | Agent skills (`agk-*`) telling Claude Code, Codex and pi how to use `agk`; shipped as `share/agk/skills/` |
| `packaging/` | Homebrew formula template rendered into the `shurastik/homebrew-tap` repo |
| `scripts/` | `release.sh`: tag a version and bump the tap formula; `eval-skills.sh`: run the skill evals |
| `evals/` | Eval suite of the four workflow skills (`agk-propose`, `agk-explore`, `agk-archive`, `agk-autopilot`) for `claude plugin eval`: cases, per-case plugins, stand-in `agk` (review rounds, applier rounds, worktree commands)/`revdiff`, stub skills (see `evals/README.md`) |

Run artifacts land in `.agk/reviews/<timestamp>/` and `.agk/applies/<timestamp>/` of the repo, one
`rounds/<k>/` per round (gitignored here; a diff review round also holds `scope.sha256` and `merge-base`). An interactive review run also holds `schema.json`, the
reviewer's only writable directory `out/` (it writes `out/<k>.json`) and, for claude,
`reviewer-settings.json`.

## Conventions

- Every `agtermctl`, harness and `openspec` call goes through an interface or an injected func
  (`agterm.Ctl`, `harness.Driver`, `Env.ApplyState`) so tests assert exact argv against fakes; no
  test touches a real agterm, claude or codex.
- `agtermctl` calls always pass `--target` (its default is the frontmost session, not the caller's)
  and `--socket $AGTERM_SOCKET` (agtermctl ignores the variable). The binary resolves like agterm's
  hooks: `$AGTERMCTL`, the app bundle, then PATH.
- A companion's `$AGTERM_SESSION_ID` is its own id. `--command` runs in the user's login shell
  (fish), so values with `\` or newlines are refused rather than quoted (paths, config values).
- Worker state lives on disk (`worker.json`, `round`, `rounds/<k>/result.json`, `report.json` or the
  reviewer's `out/<k>.json`); agterm status is only the wake-up signal. A run is pinned to the
  configuration it started with.
- A pi applier run holds pi's whole configuration in `<run>/pi/` (`--agent-dir`): `models.json`,
  `settings.json`, agk's status extension `agk-status.ts` and `sessions/`; pi exits 0 in
  `--mode json` even when the model never answered, so a headless round reads the last reply.
- A claude applier's settings carry two agk hooks (hidden `agk apply hook turn|stop <run>`) that record
  `<run>/turn.json` (round, `running`/`stopped`, in-flight counts). The round comes from the kickoff
  line the applier received, never from `<run>/round` (`agk apply send` moves that from outside). The
  hooks print nothing and exit 0 always. `worker.json` `turn_hooks` opts a run into reading it.
  On a usage limit `agk apply hook fail` also records `limit` and `limit_resets_at` there.
- The interactive applier and reviewer keep their `AGTERM_*` variables: their harness hooks are how
  agk learns that a turn ended, and agk never sets a worker companion's agent status itself (it sets
  only info lines). A claude reviewer runs `--restricted`, which drops the user's hooks, so agk
  gives it its own through `--settings`: they run the hidden `agk review hook <state> <run>` (the form
  without the run stays valid for a live reviewer of an older agk). Its `StopFailure` hook
  (`failed`) sets `completed` and, on a usage limit, first writes `<run>/limit-hit.json`; the next
  `active` removes it. A limit record holds times only, never the model's message
  (`internal/limit` parses it, `internal/cli/limit.go` waits it out and keeps `rounds/<k>/limit.json`).
- The reviewer is read-only by its harness, not its prompt: codex in a `workspace-write` sandbox whose
  only writable root is `out/`, claude restricted with `Edit(//<out>/**)` as its one write rule
  (Write rules are not matched). `extra_args` that widen this are refused by `agk review start`, and
  agk's mandatory flags come after the user's tuning.
- Input reaches a live worker only as one typed line (`Read <prompt file> and follow it.` + Enter),
  and only when its turn is over and no permission prompt is open. A pi applier can also receive
  `/agk-fresh <prompt file>` (a fresh round, see `agk apply send --fresh`), which starts a new
  session of the same pi process and sends the kickoff line to it.
- Model output is untrusted: rendered through `termsafe` before it reaches a terminal, never put into
  status markdown beyond fixed strings and counts.
- Outside agterm (`AGTERM_ENABLED` unset) workers run inline in the foreground.
- User-facing changes update `README.md` in the same change: commands, flags, config keys and their
  resolution, install/setup, skills. Internal refactors do not touch it.

## Workflow

Follow `~/.claude/CLAUDE.md`: OpenSpec explore -> propose -> apply (TDD) -> codex review -> `/openspec-verify-change`
(0 CRITICAL) -> archive. Open work lives in `docs/backlog/` (see Task tracking).

## Task tracking

Open work that is not yet an OpenSpec change lives in `docs/backlog/<slug>.md` at the project root, one file per item. It is the only place open work is tracked outside OpenSpec changes; a project with no open work has no `docs/backlog/` directory. Do not use TodoWrite or markdown TODO lists. The slug is lowercase kebab-case ASCII that names the item. Optional frontmatter holds only `worth` (`yes`, `no` or `later`), `where` (`path` or `path:line`), `added` (`YYYY-MM-DD`, never rewritten) and, for an epic's child, `epic` (the epic's slug); then an H1 title and a free body that states the kind and the description. An epic's body ends with a `Children:` list of its child slugs. The `/backlog <slug>` skill briefs an item (workspace copy: `~/Projects/.claude/skills/backlog/SKILL.md`).

- When you turn a backlog item into an OpenSpec change, delete its file in the commit that adds the change; an item fixed directly is deleted in the commit that lands the fix. Deleting a child also removes its slug from the epic's `Children:` list (drop the list once it is empty); deleting an epic deletes the children its change covers and turns each remaining child into a top-level item (remove its `epic:` and add a `Was part of: <epic title>` line to its body).
- When you find a bug or follow-up outside the current change's scope, first check that no existing item describes it (sharpen that item in place if one does), otherwise add a new `docs/backlog/<slug>.md`, instead of doing the work silently. Commit item files with the session's work at session close; never leave them uncommitted.
- Durable knowledge that agents need across sessions goes into a `## Project notes` section of this file, one bullet per note.
