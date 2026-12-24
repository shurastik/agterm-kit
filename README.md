# agk

Applier and reviewer companions for coding agents in the agterm terminal

`agk` runs two workers next to your coding-agent session, each in its own visible terminal
companion in [agterm](https://agterm.app) (a native macOS terminal):

- the **applier** implements an [OpenSpec](https://github.com/Fission-AI/OpenSpec) change on its
  own, test first, and reports every round in a file;
- the **reviewer** reviews the diff (or the plan of a change) read-only and returns structured
  findings, and stays alive between rounds so a re-review remembers the earlier ones. In agterm it
  is a live Claude Code or Codex session you can watch and talk to; its harness sandbox lets it
  write only its findings file.

Both can be Claude Code or Codex; the applier can also be
[pi](#the-pi-applier) on a local model. You keep working in your main session; `agk` is the glue that
starts the workers, waits for their results and hands findings back. Outside agterm the workers run
inline in the foreground instead.

## How it works

```
  you
   |
   v
+--------------------+   agk apply start / wait / send   +--------------------+
|    main session    | --------------------------------> |  applier companion |
| (Claude Code/Codex)|   implements the change, test     | claude, codex, pi  |
|                    | <-------------------------------- | writes a report    |
|                    |   round report: done | blocked    +--------------------+
|                    |
|                    |   agk review start / wait / send  +--------------------+
|                    | --------------------------------> | reviewer companion |
|                    |   reviews the diff or the plan,   | codex or claude    |
|                    | <-------------------------------- | read-only          |
+--------------------+   findings (review.json)          +--------------------+
          |                                                        |
          +---------> .agk/applies/<run>/rounds/<k>/ <-------------+
                      .agk/reviews/<run>/rounds/<k>/
                      (what each round was asked and what it answered)
```

The loop, with the agent skills driving it:

0. `/agk-explore` thinks an idea through with the project's OpenSpec explore workflow and, when it
   is settled, hands it to `/agk-propose` instead of the `openspec-propose` skill's handoff.
1. `/agk-propose` writes an OpenSpec change (proposal, specs, design, tasks), has the reviewer check
   the plan until it approves, lets you annotate it in revdiff, and stops.
2. `/agk-apply <change>` runs the applier loop: `agk apply start` launches the applier, which works
   through the tasks and writes a report; `agk apply wait` returns it, `agk apply send` hands it
   findings for the next round.
3. `agk review start` reviews the diff in the reviewer companion; `agk review wait` returns the
   findings.
4. Findings go to the applier with `agk apply send` for the next round, then `agk review send`
   re-reviews in the same reviewer session. Repeat until the review approves, then verify. The
   applier is closed once verify passed.
5. `/agk-archive` archives the change once the last review approved the code as it is now
   (`agk review fresh` says whether it still is) and verify passed after it, then closes the
   change's companions that are still open. In worktree mode (see below) it first commits the code
   and runs `agk sync` so the gates check the rebased code, syncs again before archiving, commits the
   archive and runs `agk finish`; in the main checkout it never commits. Without the skill,
   `agk apply close` and `agk review close` end the workers.

`/agk-autopilot <idea>` runs steps 1 to 4 and the verify step unattended; `/agk-autopilot <change>`
runs an active change as it is; see [Autopilot](#autopilot).

The applier reports every round in a file. A `blocked` report means it stopped instead of guessing:
the design, the tasks or the rules contradict something existing (code, a test, a gate), a gate
fails for a reason outside the change, or it goes back and forth on one question. It names the
competing readings and the files that carry them, and it never works around the contradiction or
widens the change to resolve it.

Every round is a directory under `.agk/` in the repository (gitignored once `agk setup` has added
`.agk/` to your global git ignore), so the state survives a restart of any of the sessions.

**agterm** is a macOS terminal with a control CLI, `agtermctl`. A *companion* is a terminal session
opened under another one; `agk` starts each worker in one and learns that a turn is over from the
session status. **OpenSpec** keeps a feature as a *change*: a folder of artifacts (`proposal.md`,
spec deltas, `design.md`, `tasks.md`) that is written, reviewed and implemented before it is
archived into the project's specs.

On macOS every worker runs under `caffeinate -i`, so the Mac does not idle-sleep while a worker
runs — on battery too. Display sleep, lid close and a critically low battery still sleep it. An
open companion keeps the Mac awake until it is closed: close the companions you no longer need to
let it sleep. On hosts without `/usr/bin/caffeinate` nothing changes: workers run exactly as
before.

## Requirements

- macOS and [agterm](https://agterm.app), which provides `agtermctl`. Without it `agk` still works,
  with the workers running inline in the foreground.
- `git`.
- [`openspec`](https://github.com/Fission-AI/OpenSpec), the CLI the applier and `/agk-propose` use.
- [`claude`](https://claude.com/claude-code) (Claude Code) and [`codex`](https://github.com/openai/codex)
  (Codex CLI), codex 0.156.0 or newer: the reviewer and applier companions start it with
  `--no-daemon`, which that release introduced, and an older codex exits on the unknown flag.
- [`revdiff`](https://github.com/umputun/revdiff), optional: `/agk-propose` uses it for your pass
  over the plan and skips that step without it.
- [`pi`](https://pi.dev) (the pi coding agent, `@earendil-works/pi-coding-agent`), optional: for a
  [pi applier](#the-pi-applier) on a local model and for linking the `agk-*` skills for a pi main
  session into `~/.agents/skills`. agk was built and checked against pi 1.8.0.

`agk setup` checks these. `git`, `codex`, `claude` and `openspec` are required: when one is missing
`agk setup` exits 1, after it has already linked the skills. `agtermctl`, `revdiff` and `pi` are
reported as optional. That check is stricter than what a run needs: a run only starts the harnesses its
workers are configured with (the applier is `claude` and the reviewer `codex` by default, see
[Configuration](#configuration)), so the other CLI is needed to make `agk setup` pass, not to run a
worker. Codex 0.156.0 is the only minimum version the README names; no other version is verified.

## Installation

```bash
brew install shurastik/tap/agk
agk setup
```

`agk setup` is machine-level and idempotent; it never touches the repository you run it in. It:

- links every `agk-*` skill into `~/.claude/skills` (`$CLAUDE_CONFIG_DIR/skills`),
  `~/.codex/skills` (`$CODEX_HOME/skills`) and `~/.agents/skills` (pi, when
  `$PI_CODING_AGENT_DIR` or `~/.pi/agent` exists); an agent whose config directory does not exist is
  skipped, and a real file or directory in the way is reported as a conflict (exit 1), never
  replaced;
- removes `agk-*` links whose skill is no longer shipped, and the legacy `agterm-codex-review` link;
- adds `.agk/` to your global git ignore file (`core.excludesFile`, else
  `$XDG_CONFIG_HOME/git/ignore`, else `~/.config/git/ignore`), keeping its other lines;
- reports which dependencies it found.

In pi a skill runs as `/skill:agk-review`; the skill texts are written for Claude Code and Codex
main sessions.

`agk setup --dry-run` prints those actions and changes nothing. Rerun `agk setup` after every
`brew upgrade agk`, because the skills ship with the release. `agk version` prints the installed
version (`dev` for a local build).

The skills come from `--skills-dir`, else `$AGK_SKILLS_DIR`, else the Homebrew install
(`$(brew --prefix)/opt/agk/share/agk/skills`).

From a checkout:

```bash
go build -o .bin/agk ./cmd/agk
.bin/agk setup --skills-dir ./skills
```

Put `.bin/agk` on your `PATH` (or call it by path) so the skills find it.

## Quick start

`agk setup` does not prepare your projects. In the repository you want to work on, set up OpenSpec
first, so the project gets its `openspec-propose`, `openspec-explore`, `openspec-verify-change` and
`openspec-archive-change` skills (`/agk-propose`, `/agk-explore`, `/agk-autopilot` and `/agk-archive`
stop without doing anything when theirs is missing):

```bash
openspec init --tools claude    # a repository without openspec/; --tools codex for Codex
openspec update                 # a repository that already has openspec/
```

### Through the agent

Open Claude Code (or Codex) in an agterm session in that repository and describe the work:

```
/agk-propose add a --json flag to the export command
```

The agent writes the change, has the reviewer approve it and then opens it for you in revdiff;
annotate what you want changed and quit. When you are happy with the plan, ask for the applier
("implement the change with the applier") and, once it reports, for a review of the diff
("review the diff"). The `agk-apply` and `agk-review` skills run the loops below for you, send the
review findings to the applier and re-review until the review approves.

For a well-understood idea you can leave the whole run to the agent instead:

```
/agk-autopilot add a --json flag to the export command
```

See [Autopilot](#autopilot) for what it decides on your behalf and where it stops.

### With the CLI

The commands print JSON; keep the `dir` they return.

```bash
agk apply start add-json-export          # {"companion":"<id>","dir":"<run dir>","started":true,"worktree":null,"pulled":false}
agk apply wait <run dir>                 # {"status":"done|blocked|needs-human|cancelled|running","round":1,...}

agk review start --base main --for add-json-export   # {"companion":"<id>","dir":"<run dir>","started":true}
agk review wait <run dir>                # {"status":"completed|blocked|needs-human|cancelled|running","round":1,...}
```

`"started": false` means the worker did not report within a minute, usually a folder-trust or login
prompt in its companion: answer it there, then wait. `needs-human` means the worker needs you in its
companion: a question, a permission prompt (`reason` `permission`), a turn that ended without its
report or findings file (`no-report` / `no-output`), an invalid report (`invalid-report`), an API
error (`api-error`), a usage limit that agk cannot wait out (`limit`, see below) or a pi applier that
looped in a round that already holds a fresh marker
(`compaction-loop` or `generation-loop`, see the pi applier below): the fresh session did not help
either. Wait again once it is done: `agk apply wait` and `agk review wait`
record the `needs-human` they printed (`rounds/<k>/needs-human.json`), and a repeated wait on the same
situation blocks until something changes (the prompt is answered, the worker starts working again, the
report or findings file is written, the companion is closed) or the timeout passes, then decides as
usual; a new permission prompt is reported at once.

A codex worker's agent status can drop to `idle` for a while in the middle of its turn. With no report
or valid findings file yet, both waits therefore confirm a codex `idle` on the companion's screen: the
turn is over only when two reads 5 seconds apart are identical and show neither a codex dialog nor the
working indicator (`esc to interrupt`). Until then the wait goes on. A screen that cannot be read
counts as confirmed. A repeated wait whose timeout passed on a codex `idle` may take about 10 seconds
more for this check.

A claude applier often starts long work (a test suite, an eval run) as a background shell and ends
its turn, then resumes by itself when the work finishes. `agk apply wait` does not read that as a
question: the applier's hooks record in `<run dir>/turn.json` whether its turn ended with background
tasks or scheduled wakeups in flight, and while they are, the wait goes on until the report appears.
When the timeout passes during such a pause it prints `{"status":"running","round":1,"reason":"background","background":2}`,
where `background` counts the tasks and wakeups in flight; wait again. A turn that ended with nothing
in flight and no report is still `needs-human` / `no-report`. Codex appliers and runs started by an
older agk have no such hooks and decide from the agent status (for codex, with an `idle` confirmed by
the screen as above).

A claude applier whose turn ends on an API error (the model endpoint is down, "There's an issue
with the selected model") is retried by `agk apply wait`: the hook records the failure in `turn.json`,
and after a pause the wait types the round's kickoff line again, up to 8 times per round. The pauses
are 1, 2, 4, 8, 16, 30, 30 and 30 minutes, each measured from its own failure, and `rounds/<k>/retries.json`
keeps the count so a later wait continues the schedule. Each retry is noted on stderr. When the timeout
passes during a pause it prints `{"status":"running","round":3,"reason":"retry","retries":2}`; wait
again. When the retries are used up, or the retry line never starts, it prints `needs-human` with
`reason` `api-error`. A report, a permission prompt or a turn you started yourself in the companion
cancels the retry. Only runs started by this agk version have the hook. A usage limit is not retried
on this schedule: the wait handles it as described next.

A codex or claude worker inside agterm that hits its subscription's usage limit writes no report or
findings and asks nothing, so both waits wait it out. agk recognizes the limit from codex's `■ …
You’ve hit your usage limit …` message when it is the last message on the companion's screen, and for
claude from the `StopFailure` hook (`rate_limit` with a `You've hit your … limit` message; the claude
applier records it in `turn.json`, the claude reviewer in `<run dir>/limit-hit.json`). Only the reset
time is kept, never the message. The wait types nothing until the reset, however far away it is, a
weekly limit included, and follows the round as usual as soon as the worker moves by itself or
because you typed into its companion. When the timeout passes first it prints
`{"status":"running","round":6,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`; wait again,
best with a `--timeout` that ends after `resets_at`. 3 minutes after the reset, if the worker is still
stopped, the wait types one line into the companion that asks it to continue the round (not the
round's kickoff line), at most 3 lines, 10 minutes apart, counted in `rounds/<k>/limit.json` and noted
on stderr. It prints `needs-human` with `reason` `limit` when the message has no readable reset time,
or when the worker is still stopped 10 minutes after the third line: look at the companion, then wait
again, or close the worker and start another. With no wait running nothing is typed; the next wait
does it. A claude reviewer whose turn ends on another API error counts as ended rather than busy. Pi workers and inline runs outside agterm have no such handling, and a
claude reviewer started by an older agk is not recognized.

A native claude applier's agent status can stay `active` after its turn ended (your own status hooks
do not run on an API error). For a run with turn hooks, `turn.json` recording the latest round as
stopped with nothing in flight therefore counts as the turn being over for `agk apply send` and for
the retry, whatever the status says (a permission prompt still refuses). A line typed into such a
run is confirmed as started only by a turn state of the new round or its report, so `send` prints
`"started": false` and a retry `api-error` when the line sits unsent. For the same reason a repeated
`agk apply wait` does not take the status staying `active` as the applier working again.

A completed review has its findings in `<run dir>/rounds/<round>/review.json`. Send them on and
re-review:

```bash
agk apply send <apply run dir> findings.md    # {"round":2,"started":true}; or --stdin
agk apply wait <apply run dir>
agk review send <review run dir> --note fixed.md   # {"companion":...,"dir":...,"round":2,"started":true}
agk review wait <review run dir>
```

`agk apply send --fresh <apply run dir> (<file> | --stdin) [--timeout SECONDS]` sends the next round of a pi applier in a new session of it: the companion and the run stay, the earlier session is set aside, and the round runs in a new session of the pi process. The work so far is recorded in the tasks file's checkboxes, in the notes file and as uncommitted changes in the working tree. It refuses, before recording anything, a run whose applier is not pi and a run started by an older agk (whose `worker.json` has no `fresh_sessions`). Otherwise it writes `rounds/<k+1>/prompt.md` from the built-in fresh template and a `rounds/<k+1>/fresh` marker, then types `/agk-fresh <run dir>/rounds/<k+1>/prompt.md` into the companion (outside agterm it runs the round headless, in a new session). It is for the `blocked` loop outcomes of the pi applier (see the pi applier below): the applier looped and the streak of looping rounds holds no fresh round yet. A `needs-human` with `reason` `compaction-loop` or `generation-loop` after a fresh round means the fresh session did not help either; do not send `--fresh` again.

Inside agterm, `send` reports `started` as `start` does. `"started": false` means the line was typed
but the worker never reported the round as started (the round stays recorded and the exit code stays
0). Look at the companion; the stderr warning names the case. If the line sits unsent in the input
box, press Enter there; if a permission prompt is open, answer it deliberately. Then wait as usual.
Before giving up, agk types one Enter of its own when the line is visible on the screen and the
worker is idle. Outside agterm the output has no `started` field.

`agk review start --change add-json-export` reviews the plan of a change instead of a diff.
`--for <change>` only names the change a diff review implements (kebab-case, not together with
`--change`): the review is the same, and the run records the name.

The sidebar names of the companions carry the change, so several changes in flight stay apart:
`<change> · <harness>-apply r<k>` for the applier, `<change> · <harness>-plan r<k>` for a plan review
(`--change`), `<change> · <harness>-review r<k>` for a diff review started with `--for`, and
`<harness>-review r<k>` for one without. `<k>` is the round the worker is on: a companion starts as
`r1` and `agk review send` / `agk apply send` rename it to the new round once the line is typed (a
failed rename is only a warning on stderr). agk names only the companions it creates; your own session
keeps its name.

`agk review fresh <review run dir>` is read-only: it prints `{"fresh":true|false,"round":K,"merge_base":"<sha>"}`,
whether the current diff still matches what the run's current round reviewed. Each diff round records
the merge base it was built from, and `fresh` compares against that one, so committing the reviewed
work, on the base branch too, keeps the round fresh, while an edit, a rebase onto a moved base or
history that no longer contains the recorded merge base makes it stale. A round from an older agk
without a recorded merge base is compared against the merge base of the run's base and `HEAD`. A plan
review, a round without a fingerprint or a recorded merge base missing from the repository exits 1.
When the loop is over:

```bash
agk apply close <apply run dir>
agk review close <review run dir>
```

`agk --help`, `agk apply --help` and `agk review --help` list the commands and their flags; the
timeouts (`--timeout SECONDS`) default to 3600 s for `apply wait`, 600 s for `apply send` and
`review send` (how long they wait for the worker's turn to end before typing the next round) and
1800 s for `review wait`. Exit codes: 0 ok, 1 error.

`send` types the next round once agterm reports the worker's turn as over. A codex worker's status
comes from codex's own hooks and can stay `active` for good, so for codex workers `send` has a
fallback behind that rule: the status always wins first (`completed` or `idle` types at once,
`blocked` refuses), and when it never shows a turn end, agk treats the turn as over once the
round's outcome is on disk (the reviewer's `result.json`, the applier's `report.json`), the
companion's screen has not changed for 5 s and it shows no codex dialog asking to confirm, answer
or allow a command. It then types the line and warns on stderr. The same fallback lets
`review wait` type its fix-up for an invalid output file into a codex reviewer whose status is
stuck. A claude worker keeps the status rule alone, and so does a codex worker whose round is not
on disk yet or whose screen keeps changing: they time out as busy.

## Autopilot

`/agk-autopilot <idea>` runs the workflow unattended, from the idea to a verified change, in one
session of your main agent (Claude Code or Codex). `/agk-autopilot <change>` runs an active change
as it is: the change is not written again, and the plan review is skipped when its latest plan
review run approved the current files, otherwise it runs as for an idea. It follows the other skills' loops
(`agk-propose` steps 0 to 2, `agk-apply`, `agk-review` and the project's `openspec-verify-change`)
and replaces every point where they would ask you:

1. It writes the change with the project's `openspec-propose` workflow, without asking you anything.
2. The reviewer checks the plan (`agk review start --change`) until a round approves. There is no
   revdiff pass.
3. The applier implements the change (`agk apply start`).
4. The reviewer checks the diff (`agk review start --base`); the findings the agent accepts go to
   the applier, and the diff is re-reviewed in the same reviewer session until a round approves.
5. `openspec-verify-change` runs until it reports 0 CRITICAL; after each approve and after each
   verify, `agk review fresh` checks that the approved code is still the current code.
6. The applier is closed once verify passed, together with the reviewers; `/agk-archive` closes
   the companions that are still open.

It stops there, with a report in chat, and names `/agk-archive <change>` as the only next step. It
never archives, commits, pushes or runs `agk finish`. In worktree mode (see below) the plan commit
that `agk apply start` makes on the base branch is the only commit of the run, and the report names
it.

**Where the applier runs.** The agent settles it before the first plan review round. A mode you
name in the idea (a worktree, or the current checkout) wins. Otherwise `[applier] worktree = true`,
or a session already inside a linked worktree, starts the applier as it is. Otherwise it picks a
worktree when the checkout has uncommitted or untracked files outside the new change's directory
(your own edits, another run's change) and the current checkout when it has none, passes
`--worktree` or `--no-worktree` and logs the choice as an `[impl]` decision.

**Decisions.** Where the other skills would ask you (a question of `openspec-propose`, the change
name, a review finding the agent disagrees with, a `needs-attention` verdict, an applier `blocked`
report, a verify CRITICAL or a WARNING it rejects), the agent decides and appends an entry to
`openspec/changes/<change>/decisions.md`, tagged `[scope]` (what users or callers of the change
would see) or `[impl]`:

```markdown
## D1 [scope] Output format of the list
- Open: the idea leaves the output format open (plain lines or JSON).
- Decision: one widget name per line, sorted.
- Why: the existing commands print plain lines.
```

The file exists from the first plan review round on, so the reviewer reads the decisions with the
plan, and it is archived with the change. The final report lists the `[scope]` decisions first, then
the `[impl]` ones, with the review round counts, the verify result and the worktree path when there
is one. Read it before `/agk-archive`: the code reviewer saw the decisions, you did not.

**Where it stops for you.** Only when a worker needs a human (`needs-human`: a permission or trust
prompt or a question in a companion; the agent tells you and waits again, it never answers for
you), when you closed a companion (`cancelled`), when an `agk` command fails, or when a review loop
runs past its limit: at most 5 rounds in one plan reviewer and 5 in one code reviewer. A stopped run
closes nothing, so you continue from the open companions.

**Closing.** A finished run closes the applier and both reviewers.

Invoke it by name only; a plain request to build something never starts it.

### Autopilot marks in the sidebar

An autopilot run marks its rows in agterm, so you see at a glance which session is under it and
which companions it started. Inside agterm only; everywhere else the commands below do nothing.

```bash
agk autopilot on     # {"session":"<id>","marked":true}
agk autopilot off    # {"session":"<id>","marked":false}
agk apply start add-json-export --autopilot
agk review start --base main --for add-json-export --autopilot
```

- **The main session.** `agk autopilot on` sets an info line `🤖 autopilot` on the session you run it
  in (`$AGTERM_SESSION_ID`); `agk autopilot off` clears it. The skill runs `on` before it writes
  anything, again right after every verify run, and `off` before its final report on every exit,
  finished or stopped. A `needs-human` it waits through keeps the mark.
- **It expires by itself.** The line hides itself after 20 minutes, so a crashed run does not leave
  it behind. While the autopilot is on, `agk apply wait`, `agk review wait` and the two `send`
  commands of a `--autopilot` run set it again (once when they start and then about once a minute
  while they wait), so a worker that runs for hours keeps it up. After `off`, or once the 20 minutes
  ran out, they set nothing; the live state is a small file per session under
  `$XDG_STATE_HOME/agk/autopilot/` (default `~/.local/state/agk/autopilot/`), outside the repository.
- **The companions.** A run started with `--autopilot` names its companion with a `🤖 ` prefix
  (`🤖 add-json-export · claude-apply r1`) and tints its sidebar icon purple. `agk apply send` and
  `agk review send` keep the prefix when they rename the companion for the next round, and the
  companion keeps both marks until it is closed; `agk autopilot off` leaves them alone. The run
  records the flag and your session in its `worker.json`.
- **Best effort.** A mark that agterm refuses is a warning on stderr; stdout and the exit code stay
  those of the command, and `agk autopilot on` then prints `"marked": false`. Outside agterm
  (`AGTERM_ENABLED` unset) `agk autopilot on|off` calls nothing and prints
  `{"session":null,"marked":false}`.

Two limits. A gap of more than 20 minutes without an `agk` command of the run (a very long verify
that the skill does not renew from the inside) drops the line and the live state for the rest of
the run. And a background `agk apply wait` / `agk review wait` that outlives a crashed agent keeps
the line up until it ends, at most its `--timeout` plus 20 minutes: it cannot tell a crashed caller
from one that is still waiting.

## Worktree mode

By default the applier works in the checkout you start it from. With worktree mode it gets a git
worktree and a branch of its own, so one change's code is isolated from your edits and from other
changes in flight. It is off by default: set `[applier] worktree = true` (in
`~/.config/agk/config.toml` to have it in every repository), or pass `--worktree` /
`--no-worktree` to one `agk apply start` (both at once is an error).

With the setting off, `agk apply start` itself asks nothing, but the skills do not take the default
silently. Before the start, `/agk-apply` asks where the applier runs, a worktree or the current
checkout, unless your request already says it or the session is inside a linked worktree. It
recommends a worktree, naming the paths, when the checkout holds uncommitted work outside
`openspec/changes/<change>/`, and the current checkout otherwise. `/agk-autopilot` decides by the
same rule without asking (see [Autopilot](#autopilot)).

`agk apply start <change>` in worktree mode, run from the main checkout:

1. refuses, before anything changes, a detached HEAD (the checked-out branch is the *base*), an
   existing branch `<change>` that has no worktree, and a `.worktrees/<change>` that is not a
   worktree of branch `<change>`;
2. checks that the change is ready to apply;
3. updates the base with `git pull --ff-only`. The pull is skipped when the base has no upstream or
   `--no-pull` is given (offline work), and a failed pull (a diverged base, an unreachable remote,
   local edits in the way) stops the start with git's message. After a pull the change is checked
   again, since the pull may have finished or removed it;
4. commits the change's artifacts, `openspec/changes/<change>/`, on the base with the message
   `docs(openspec): plan <change>`. The commit holds only those paths: your other staged or
   unstaged edits stay as they are, hooks run normally, and nothing is committed when the artifacts
   are committed already. Parallel sessions then see the change on the base branch;
5. creates the worktree `.worktrees/<change>` on a new branch `<change>` at the base tip, records
   the base in `git config branch.<change>.agkBase` and hides `.worktrees/` through the
   repository's `info/exclude`;
6. runs the applier, its run directory (`.agk/applies/<run>/` under the worktree) and its companion
   there.

stdout gains `"worktree"` (the worktree's absolute path, or `null` when the mode is off or the
start runs in some other linked worktree) and `"pulled"` (whether a pull ran). A second
`agk apply start` for the same change reuses the existing worktree: no pull, no plan commit, a new
run directory under it. Started from inside a linked worktree, the command creates nothing and runs
the applier right there. agk commits to your base branch only in this mode (the plan commit), and
never pushes.

### agk sync and agk finish

Both take the change name and work from the main checkout or from any worktree of the repository.
They refuse, changing nothing, unless `.worktrees/<change>` is a worktree of branch `<change>`,
`branch.<change>.agkBase` is set and the main checkout has that base branch checked out. (`agk
finish` makes one exception, for a rerun after the merge, below.)

`agk sync <change> [--no-pull]` brings the branch up to date with its base. It needs a clean
worktree (files under the ignored `.agk/` do not count), pulls the base with `git pull --ff-only`
under the same rules as `apply start`, then rebases branch `<change>` onto the base in the worktree.
It prints `{"change","base","pulled","rebased","head"}`; `rebased` says whether the branch tip
moved. A failed pull stops it before the rebase. A rebase conflict aborts the rebase, leaves the
branch exactly as it was, names the conflicting files and exits 1; resolving it is up to you.

The rebase is its own command, and runs *before* the review and verify gates, because a rebase
without a textual conflict can still break the build (a call to a function whose signature changed
upstream). `/agk-archive` therefore syncs first, runs the gates on the rebased code, and syncs again
before archiving: only a tree the gates saw gets merged.

`agk finish <change>` merges a finished change and removes its worktree. It refuses unless the
worktree is clean, the change is archived on its branch (`openspec/changes/<change>/` gone,
`openspec/changes/archive/<date>-<change>/` committed) and the base has no commits the branch lacks
(it names `agk sync`). Then:

1. it fast-forwards the base in the main checkout with `git merge --ff-only`. It never pulls or
   rebases, so the merged tree is exactly the one the gates checked, and the history stays linear;
2. it closes the companion of every run under the worktree's `.agk/applies/` and `.agk/reviews/`
   (a companion that is already gone counts as closed);
3. it removes the worktree, without forcing, and deletes branch `<change>` with `git branch -d`
   (which also drops `agkBase`);
4. it prints `{"change","base","head","closed"}`: the base branch, its new tip and the run
   directories it closed.

A refusal or a failed fast-forward (for example an uncommitted edit of yours to a file the branch
changes) changes nothing. When a cleanup step fails, the merge stays, the remaining steps are
skipped and the error names what is left. Fix the cause and run `agk finish <change>` again: when
the branch is already contained in the base it skips the merge (and the sync check, since the base
may have moved on), does only the cleanup still due, and treats a worktree that is already gone as
removed. The run logs under the removed worktree's `.agk/` go with it; the code and the archive are
in git history. agk never pushes: pushing the base is yours.

## Configuration

Which harness, model and options each worker runs with comes from, strongest first:

1. the flags `--applier` and `--reviewer` (`agk apply start`, `agk review start`, `agk config`),
   `HARNESS[@PROVIDER][:MODEL]`;
2. `.agk.toml` in the repository root;
3. `~/.config/agk/config.toml` (`$XDG_CONFIG_HOME/agk/config.toml` when `XDG_CONFIG_HOME` is an
   absolute path);
4. the defaults: applier `claude` with `permission_mode = "auto"`, reviewer `codex`.

```toml
[applier]
harness = "claude"             # claude | codex | pi (pi: applier only, on Ollama)
provider = "ollama"            # optional; unset: the harness's own service (see "Local models")
model = "claude-sonnet-5-5"    # optional; the harness default otherwise (required with a provider)
effort = "high"                # optional
permission_mode = "auto"       # claude applier only; default auto (acceptEdits on Ollama)
extra_args = ["--add-dir", "../shared"]
worktree = false               # applier only; default false: implement in a git worktree
sandbox_domains = []           # claude applier on Ollama only; extra hosts its sandbox may reach
max_context = 200000           # optional; tokens at which the harness starts compacting
unsandboxed = false            # applier only; default false: allow a harness with no sandbox (pi)
generation_timeout = 900       # applier only; default 900: seconds a pi turn may run before the watchdog stops it

[reviewer]
harness = "codex"              # claude | codex
model = "gpt-5.5"
max_context = 100000
```

Only the tables `[applier]` and `[reviewer]` and the keys above are accepted; anything else is an
error. Values must not contain a backslash or a line break. `permission_mode` exists only on a
`claude` applier. `worktree` exists only in `[applier]`, for either harness: `true` turns on
[worktree mode](#worktree-mode) for `agk apply start` (the flags `--worktree` and `--no-worktree`
override it for one run). It defaults to `false`, so nothing changes until you set it; put
`worktree = true` in `~/.config/agk/config.toml` to have it in every repository.

`max_context` (both tables), `unsandboxed` and `generation_timeout` (`[applier]` only) are set in
config files only; no flag sets them.

- **`max_context`** is a whole number of tokens, unset by default: the context size at which the
  worker's harness starts compacting the conversation. It is a compaction trigger, **not a hard
  limit**: no harness rejects or cuts a larger request. agk passes it to each harness's own setting,
  and each keeps its own margin:

  | Harness | How agk passes it | Compaction starts |
  |---|---|---|
  | `claude` | `CLAUDE_CODE_AUTO_COMPACT_WINDOW=N` in the worker's environment, over your own value | before N |
  | `codex` | `-c model_auto_compact_token_limit=N`, after `extra_args` | at N |
  | `pi` | the context window and compaction settings of the run's pi configuration | at 3N/4 |

  The smallest value is 32768, and 100000 for a `claude` worker: Claude Code raises anything below
  100k to 100k, so agk refuses it instead of letting it be changed silently. Without `max_context`
  agk sets nothing and each harness keeps its defaults.
- **`unsandboxed`** is a boolean, default `false`: your consent to run an applier harness that has no
  sandbox and no permission prompts, which today means [`pi`](#local-models-ollama). It has no effect
  on a `claude` or `codex` applier.
- **`generation_timeout`** is a whole number of seconds, default 900: the watchdog timeout of a pi
  applier's turn (see the pi applier below). It is a config file only and applies to the applier only;
  it has no effect on a `claude` or `codex` applier.

`agk config` prints the resolved settings of both workers as JSON, with the source of every value
(`flag`, a file path or `default`), so you can see which layer won:

```bash
agk config
agk config --reviewer claude:claude-opus-5-5
agk config --applier claude@ollama:inkling-2-mini:26b-a5b-nvfp4
```

The last one prints (with nothing configured in files):

```json
{
  "applier": {
    "harness": "claude",
    "provider": "ollama",
    "model": "inkling-2-mini:26b-a5b-nvfp4",
    "effort": "",
    "extra_args": [],
    "permission_mode": "acceptEdits",
    "worktree": false,
    "sandbox_domains": [],
    "unsandboxed": false,
    "generation_timeout": 900,
    "sources": {
      "effort": "default",
      "extra_args": "default",
      "generation_timeout": "default",
      "harness": "flag",
      "max_context": "default",
      "model": "flag",
      "permission_mode": "default",
      "provider": "flag",
      "sandbox_domains": "default",
      "unsandboxed": "default",
      "worktree": "default"
    }
  },
  "reviewer": {
    "harness": "codex",
    "provider": "",
    "model": "",
    "effort": "",
    "extra_args": [],
    "sources": {
      "effort": "default",
      "extra_args": "default",
      "harness": "default",
      "max_context": "default",
      "model": "default",
      "provider": "default"
    }
  }
}
```

`max_context` is printed with the other keys only when it is set.

Two things to know:

- **Switching the harness or the provider drops the options of the other one.** A layer that sets
  `harness` or `provider` to a different value than the one below it discards `model`, `effort`,
  `extra_args`, `max_context` and `sandbox_domains` set by the lower layers (and `permission_mode` when the new
  worker is not a `claude` applier, or when it changes between Ollama and the harness's own
  service, whose defaults differ). Set `harness` and `provider` together with the options they
  should keep in the same layer. `worktree` and `unsandboxed` are not tied to a worker and survive
  the switch.
- **`--applier` and `--reviewer` take `harness[@provider][:model]` and nothing else.** `--reviewer
  codex:gpt-5.5` sets the harness and the model; effort, `extra_args` and `permission_mode` come
  from a config file. The model is everything after the first `:`, so tags keep theirs:
  `--applier claude@ollama:inkling-2-mini:26b-a5b-nvfp4`. A flag without `@provider` means the
  harness's own service, so `--applier claude:sonnet` leaves a provider set in a file.
- **The reviewer's `extra_args` cannot widen what it may do.** `agk review start` refuses ones that
  change its sandbox, approvals, permission mode, allowed tools, extra directories or settings
  (for example `--sandbox`, `-c sandbox_mode=…`, `--dangerously-skip-permissions`, `--add-dir`).

`agk` warns on stderr when the applier and the reviewer are the same harness, provider and model, or
the same model on the same provider behind two harnesses: such a review is not independent.

### Local models (Ollama)

`provider = "ollama"` (or `@ollama` in a role flag) runs a worker on a model served by
[Ollama](https://ollama.com), for either role and either of `claude` and `codex` (and for
[a pi applier](#the-pi-applier)), without wiring any variable by hand:

```toml
[applier]
harness = "claude"
provider = "ollama"
model = "inkling-2-mini:26b-a5b-nvfp4"   # required: Ollama has no default model
```

```bash
agk apply start add-auth --applier claude@ollama:inkling-2-mini:26b-a5b-nvfp4
agk review start --reviewer codex@ollama:qwen3.8:27b-mlx
```

- **Endpoint.** The caller's `OLLAMA_HOST` (a value without a scheme gets `http://`, one without a
  port `:11434`, a trailing `/` is dropped), else `http://localhost:11434`. The run records it, so
  every later round (`agk apply send`, `agk review send`) uses the same server whatever
  `OLLAMA_HOST` is by then. A claude worker gets the Anthropic endpoint variables pointed at it
  with every model alias mapped to `model`, and `--model`; a codex worker gets `--oss
  --local-provider ollama` and `CODEX_OSS_BASE_URL`. No API key is set: cloud models run through
  the local server after `ollama signin`. A claude worker on Ollama also runs without the variables
  that select another Claude backend (`CLAUDE_CODE_USE_BEDROCK`, `…_VERTEX`, `…_FOUNDRY`,
  `…_ANTHROPIC_AWS`, `…_ANTHROPIC_GOOGLE_CLOUD`, `…_MANTLE`, `…_GATEWAY` and
  `CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST`) and without `ANTHROPIC_UNIX_SOCKET`, which would send its
  requests over a unix socket instead of the endpoint, whatever your shell exports.
- **Provider check.** Before it creates a run directory, worktree or companion, `agk apply start`
  and `agk review start` ask the server for its models and exit 1 when it does not answer (naming
  the endpoint) or does not have the model (naming `ollama pull <model>`). A model without a tag
  counts as `:latest`. Later rounds do not check again.
- **The claude applier is sandboxed, not in `auto` mode.** `auto` sends its safety classifier to
  the same endpoint, which a local model cannot answer in time, so `permission_mode = "auto"` with
  `provider = "ollama"` is an error. The default is `acceptEdits`, with Claude Code's Bash sandbox
  switched on and no way out of it (the applier fails to start when the sandbox is unavailable),
  agk's deny rules (no commit, push or history rewrite) and `WebFetch` and `WebSearch` denied. A
  command can write only where the sandbox allows (the working directory, temporary files, and the
  Go build and module caches `~/Library/Caches/go-build`, `~/.cache/go-build` and `~/go/pkg/mod`;
  other tools' caches such as npm's are not writable) and reach only an allowlist of hosts;
  anything else is denied without a permission prompt. The default hosts are
  the package registries and source hosts in [`assets/sandbox-domains.txt`](assets/sandbox-domains.txt)
  (Go, GitHub, npm and yarn, PyPI, crates.io); the applier's `sandbox_domains` adds to them, and
  only applies to a claude applier on Ollama.
- **Every Bash command runs without a permission prompt, inside the sandbox.** The applier's
  settings carry the allow rule `Bash`, so background commands (`run_in_background`) and compound
  ones no longer stop an unattended run on a prompt; agk's deny rules still win and the sandbox
  still wraps every command. Loopback ports may be bound from the start (`allowLocalBinding`), so a
  test server or an E2E gate runs. That also means a sandboxed command can reach other local
  services on loopback (for example the Ollama API itself); other hosts stay limited to the
  allowlist above.
- **The applier starts without MCP servers, skills and custom commands.** Its argv ends with
  `--strict-mcp-config` and `--disable-slash-commands` (after your `extra_args`), so their
  definitions do not fill a local model's first prompt; an MCP server named by `--mcp-config` in
  `extra_args` still runs. The applier calls `openspec` through Bash and never needs them.
- **Your Claude settings files are not loaded.** A claude worker on Ollama runs with
  `--setting-sources ""`: the `env`, permissions, hooks and sandbox entries of your user, project
  and local Claude settings cannot reroute it or widen its sandbox (only managed settings and
  agk's own settings apply). The agterm status still works, because agk's settings carry the
  status hooks.
- **`extra_args` that reroute a provider worker are refused**, with an error naming the argument
  and its key. For claude: `--model`, `--settings`, `--setting-sources`, `--bare` and, for the
  applier, `--permission-mode`, `--dangerously-skip-permissions`,
  `--allow-dangerously-skip-permissions` and `--add-dir`. For codex: `-m`, `--model`, `--oss`,
  `--local-provider`, `-p`, `--profile` and `-c` keys starting with `model_provider`. A worker with
  no provider keeps all of them.

#### The pi applier

`claude` spends tens of thousands of tokens on its own system prompt and tools before it reads
anything; [pi](https://pi.dev)'s is a few thousand, so under the same `max_context` an applier on pi
compacts less often. pi runs as an applier only, and only on Ollama:

```toml
[applier]
harness = "pi"
provider = "ollama"
model = "inkling-2-mini:26b-a5b-nvfp4"
unsandboxed = true      # required, in a config file: see the warning below
max_context = 60000     # optional
```

```bash
agk apply start add-auth
```

`--applier pi@ollama:<model>` picks pi for one run. From another harness or provider that is a
switch, which drops a `max_context` set for them (see [Configuration](#configuration)), so set
`harness` and `provider` next to `max_context` to keep it.

> **Warning: a pi applier has no sandbox.** pi has no sandbox and asks no permission: every command
> the model runs, runs with your permissions. A confused or prompt-injected model can read your
> credentials, delete your files or reach the network, and agk's deny rules (no commit, push or
> history rewrite) do not apply to it either; only the applier's written rules ask it not to. agk
> therefore starts it only with `unsandboxed = true` in the `[applier]` table of a config file (there
> is no flag), and otherwise `agk apply start` exits 1 before it creates anything.

- **What agk passes.** pi runs with `--agent-dir <run>/pi`, a configuration agk writes into the run
  directory: the Ollama provider with the run's endpoint (`<endpoint>/v1`) and your model, the
  settings, and agk's own extension, which sets the companion's agent status. agk also passes a
  session kept in `<run>/pi/sessions/`, the applier rules (appended to pi's system prompt), `effort`
  as `--thinking`, and your `extra_args` before its own mandatory flags.
- **What it does not load.** Your `~/.pi/agent` is not used at all (credentials, settings, models,
  packages, extensions, skills, prompt templates, trust decisions), and neither are the repository's
  `.pi/` resources. pi starts with `--no-extensions`, `--no-skills`, `--no-prompt-templates`,
  `--no-approve` and `--offline`.
- **Instruction files.** pi reads one instruction file per directory, `AGENTS.md` before
  `CLAUDE.md`, so when the root has both, agk adds `CLAUDE.md` to the system prompt.
- **Context.** With `max_context` N, the model's context window is N, pi's compaction reserve is
  N/4, so pi starts compacting at 3N/4 (45000 for 60000), and the recent tail pi keeps verbatim
  after a compaction is the smaller of N/4 and 8192 tokens (pi keeps a tool result with its call, so
  one large result can keep more). `max_context` is a compaction trigger, not a hard limit: agk does
  not bound the summaries pi writes, so long summaries can make pi compact again on the next turn,
  or even leave the context above N, in which case pi sends it whole. Without `max_context` pi keeps
  its own window and compaction defaults.
- **Notes and reading order.** A small window cannot hold a whole change, so a pi applier's rules
  and round prompts differ from claude's and codex's. It reads the proposal and design once, then
  per task only that task's entry in `tasks.md`, the spec scenarios it names and the code it
  touches. It keeps working notes in `<run>/notes.md` (decisions, signatures and locations, the
  task in hand), reads them at the start of every later round and after a compaction, and finds
  the open tasks with a `grep` of `tasks.md` instead of reading the plan again. agk neither
  creates nor reads the notes file; the run records its path as `notes` in `worker.json`, and a pi
  run started by an older agk has none and keeps its old fix prompts.
- **Output cap.** agk passes the model a `maxTokens` of max_context/4 (or 32768 with no
  `max_context`), and the Ollama provider a `compat` entry so Ollama reads it as `max_tokens`. A
  response that runs out of budget is cut off by the provider instead of growing until the context
  is full.
- **Generation loop.** agk's pi extension watches each response and stops the turn when one of three
  rules fires, each at most once per response: `timeout` — no `message_update` for
  `generation_timeout` seconds (the clock starts at the first update of the response and stops at
  the first tool call, so a long prefill does not count); `repeat` — a paragraph of at least 80
  characters (thinking and text deltas, whitespace-collapsed) repeats three times; `length` — the
  response ends with `stopReason` `length`. On a fire the extension runs a hidden
  `agk apply hook generation` (`rounds/<k>/generation-loop` records the rule and the tail of the
  response, the last 2000 characters) and stops pi's turn when the hook says `stop`; a hook that
  cannot run still ends the response through the output cap. `agk apply wait` then prints
  `blocked` with `reason` `generation-loop` (a report the applier wrote still wins), naming no
  artifact: `problem` quotes the end of the response, so the reason is visible in the report.
  The outcome carries `fresh: true` when the streak of looping rounds holds no fresh round yet
  (a second generation loop in a row): send the note with `agk apply send --fresh` and the round
  runs in a new session of the pi applier. A `needs-human` with `reason` `generation-loop` means a
  round of the streak already held a fresh marker, so the fresh session did not help either. The
  companion stays open.
- **Compaction loop.** agk's pi extension reports every compaction to agk (a hidden
  `agk apply hook compaction`), which records it in `rounds/<k>/compactions.jsonl` of the round pi
  is working on, with a fingerprint of the working tree (`HEAD` plus every tracked and untracked
  change, `.agk/` excluded). When the last 3 compactions of a round each came at most 3 turns after
  the one before and their summaries did not shrink, or a summary has at least `max_context`
  characters, or 3 compactions in a row carry the same fingerprint (`no-progress`: pi read for two
  full windows and changed no file; writing only its notes does not count), agk writes
  `rounds/<k>/compaction-loop` and the extension stops pi's turn: `agk apply wait` prints
  `blocked` with `reason` `compaction-loop` and `fresh: true` (a report the applier wrote still
  wins): send the note with `agk apply send --fresh` and the round runs in a new session of the pi
  applier. A `needs-human` with `reason` `compaction-loop` means a round of the streak already
  held a fresh marker, so the fresh session did not help either: look at the session, then close
  it and restart the change in smaller rounds, or raise `max_context`. Outside agterm `agk apply
  start` / `send` end as after any round. The companion stays open. The next round starts without
  loop history.
- **Aborted responses.** The extension drops every assistant message whose `stopReason` is
  `aborted` from the messages pi sends to the model on each request, through pi's `context` hook,
  keeping every other message in order and never changing the session file. A request without an
  aborted assistant message goes out unchanged.
- **Fresh session.** A `blocked` loop outcome with `fresh: true` sends its note with
  `agk apply send --fresh`: the extension command `/agk-fresh <run dir>/rounds/<k>/prompt.md`
  starts a new pi session (the current session file is the parent), sends the new session the
  kickoff line `Read <run dir>/rounds/<k>/prompt.md and follow it.` as a user message and takes
  that line as its last kickoff line, so the compaction and generation hooks of the new session
  report to round k. Any other argument starts no session and sends nothing. A `session_start`
  with reason `new` runs a hidden `agk apply hook session <run dir> <id>`, which records the new
  session id in `worker.json`.
- **`extra_args` that reroute it are refused**: `--model`, `--provider`, `--api-key`, `--models`,
  `--agent-dir`, `--session`, `--session-id`, `--session-dir`, `--continue`, `-c`, `--resume`, `-r`,
  `--fork`, `--no-session`, `--extension`, `-e`, `--approve`, `-a`, `--skill`, `--prompt-template`,
  `--system-prompt`, `--append-system-prompt`, `--no-context-files`, `-nc`, `--mode`, `--print`,
  `-p` and the bare `--`. Others, such as `--tools`, pass through.
- **Rounds.** Inside agterm it runs interactively in a companion `<change> · pi-apply r<k>`, and
  `agk apply send` types into the same session. `agk apply send --fresh` types the `/agk-fresh`
  command, and the round runs in a new session of the same companion. It is never reported as
  waiting for a permission. Outside agterm each round runs in the foreground in the same session,
  and a `--fresh` round in a new one.
- **No pi reviewer**: agk cannot make pi read-only, so `[reviewer] harness = "pi"` and
  `--reviewer pi…` are errors.

Things to know about local models:

- Set `OLLAMA_CONTEXT_LENGTH` to 64k (`65536`) or more on the server: Ollama's default context is
  too small for an agent session.
- Local models are slower (a trivial turn can take a few minutes) and small ones may not follow the
  round-report protocol; a round without a valid report ends as `needs-human`. `agk apply wait` and
  `agk review wait` keep their timeouts.
- `effort` is passed through unchanged; a non-Anthropic model may ignore it.

**Keep the context below your machine's memory cliff.** A harness sends a prompt that only grows,
and Ollama answers fast as long as it can reuse the cached prefix of the previous request. When the
context outgrows the memory left for those caches, Ollama drops them and every request reads the
whole context again. On a 36 GiB Mac with `inkling-2-mini:26b-a5b-dflash2-nvfp4` the cliff was at
about 67k tokens: below it almost every request took 5-40 s, above it each one took 4-6 minutes.

To see whether you are past it, look at `~/.ollama/logs/server.log` while a worker runs: a line like
`cache miss … matched=129024 cached=0`, repeated on request after request, means the prefix matched
but nothing was cached, so the whole context is read every time. The size at which those lines start
is your cliff. Set `max_context` below it, so the harness compacts first:

```toml
[applier]
harness = "codex"
provider = "ollama"
model = "inkling-2-mini:26b-a5b-nvfp4"
max_context = 60000
```

A `claude` worker cannot go below 100000, so where the cliff is lower than that, use `codex` or `pi`.

## Development

```bash
go build -o .bin/agk ./cmd/agk   # build
go test ./...                    # unit tests
go vet ./...                     # vet
scripts/eval-skills.sh           # skill evals
```

The unit tests never start agterm, claude or codex: every external call goes through an interface
with a fake. The skill evals run `claude plugin eval` (Claude Code 2.1.319 or newer) with real
Claude children on your account, so **they spend API usage**; they are not part of `go test`. See
`evals/README.md`.

Releases: `scripts/release.sh X.Y.Z` tags the version and updates the Homebrew formula in the
`shurastik/homebrew-tap` checkout (`$AGK_TAP_DIR`, default `~/Projects/homebrew-tap`).
`AGENTS.md` describes the repository layout and conventions for coding agents; changes are planned
and tracked with OpenSpec under `openspec/`.

## License

MIT, see [LICENSE](LICENSE).
