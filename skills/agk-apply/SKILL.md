---
name: agk-apply
description: >
  Run the applier, an autonomous agent (claude by default, or codex) that implements an OpenSpec
  change in a visible agterm companion, with the `agk` CLI: start it, wait for its round report,
  send it review findings or user notes for the next round, close it once verify passed. Use
  when an OpenSpec change is ready to implement and the work should run in a separate agent next to
  this session, and to hand findings to a running applier. Triggers: start the applier, agk apply,
  implement the change in a companion, send the findings to the applier.
---

# agk apply

The applier is a live agent session in a `<change> · <harness>-apply r<k>` companion under this session. It
implements the change test first, runs the project's gates, checks off tasks and ends every round
with a report file. It never commits, pushes or archives. You drive it; the user can watch and step
in.

## Loop

0. **Mode**: settle where the applier runs, in a worktree or in the current checkout, before
   `agk apply start`. A run driven by `agk-autopilot` follows that skill's rule instead of this
   step: it never asks.
   - The request names the mode (a worktree, or the current checkout): start with `--worktree` or
     `--no-worktree` and ask nothing, whatever the setting says.
   - Otherwise read the setting (`applier.worktree` in the output of `agk config`) and check for a
     linked worktree:
     ```bash
     agk config
     git rev-parse --path-format=absolute --git-dir --git-common-dir
     ```
     Setting `true`, or a linked worktree (the two printed paths differ): ask nothing and start
     with neither flag.
   - Setting `false` in the main checkout: ask the user. First look for other work in the checkout:
     ```bash
     git status --porcelain --untracked-files=all
     ```
     Every path outside `openspec/changes/<change>/` is foreign. The question offers exactly two
     answers, **a worktree** and **the current checkout**, and says that a worktree pulls the base
     branch and commits the change's artifacts on it. The recommended answer comes first, marked
     recommended: the worktree when there are foreign paths, and then the question names up to five
     of them (the files of another change as one `openspec/changes/<name>/`); otherwise the current
     checkout.
   - In Claude Code ask with `AskUserQuestion`. Without a structured question tool (Codex), ask the
     same question in chat, with the two answers and the recommendation, and end your turn without
     running `agk apply start`; start after the answer.
   - After the answer, start with `--worktree` or `--no-worktree` as answered, never without a flag.

1. **Start** from the repo (or worktree) root, once the change's artifacts are complete:
   ```bash
   agk apply start <change>          # --applier codex or --applier claude:<model> for one run;
                                     # --applier claude@ollama:<model> runs it on a local Ollama model
                                     # --worktree / --no-worktree: the mode of step 0, overrides
                                     # [applier] worktree for one run
                                     # --no-pull: worktree mode only, skip the pull of the base branch
   ```
   stdout: `{"companion":"<id>","dir":"<run dir>","started":true|false,"worktree":"<path>"|null,"pulled":true|false}`.
   Keep `dir`.
   - `worktree` set: the applier runs in that git worktree, on branch `<change>` (worktree mode,
     from `--worktree`, or from `[applier] worktree = true` with neither flag: agk pulled the base
     branch when it has an upstream, committed the change's artifacts there and created
     `.worktrees/<change>`). From now on work in that directory: `cd <worktree>` for the review
     (`agk-review`) and verify steps, and run
     `agk apply wait/send/close` and `agk review` from there. The work is finished by `/agk-archive`
     (it syncs, runs the gates, archives and merges with `agk finish`); do not commit, merge or
     remove the worktree yourself. `null`: the applier runs in the current checkout
     (`--no-worktree`, the mode off, or a start from inside a linked worktree).
   - exit 1 with `nothing to apply`, an openspec error, or a not-ready message: report it and stop.
     The same goes for a worktree-mode refusal (detached HEAD, a branch or directory named like the
     change already in the way, a failed pull or plan commit): report git's message and stop.
   - `"started": false`: the applier did not come up within a minute. stderr shows its screen
     (usually a folder-trust prompt or a login screen). Tell the user to answer it in the companion,
     then continue with step 2.
   - Outside agterm `companion` is `null`: round 1 already ran in the foreground.

2. **Wait** in the background (Bash `run_in_background: true`), never poll:
   ```bash
   agk apply wait <dir>              # --timeout SECONDS, default 3600
   ```
   stdout has `status` and `round`. Branch on `status`:
   - `done`: the round is finished; `summary` (and `progress`) say what was done. Continue the
     workflow, usually with the review (`agk-review` skill).
   - `blocked`: the applier stopped instead of guessing. Show the user `problem` and `artifact`
     (`proposal`, `specs`, `design`, `tasks` or `finding`); once the artifact is fixed, send a note
     (step 3) to continue. A `blocked` with `reason` `generation-loop` (pi applier only) names no
     artifact: the applier looped in its own generation (too long, a repeated paragraph or a
     `length` stop) and agk stopped its turn. Read the quoted end of the response in `problem`,
     decide what the applier was stuck on (or show the question to the user), and send a note
     (step 3) to continue.
   - `blocked` with `fresh` `true` (pi applier only, `reason` `generation-loop` or `compaction-loop`): the applier looped — a repeated paragraph, a `length` stop, a too-long response, or too many compactions — and the streak of looping rounds holds no fresh round yet. It names no artifact. The main session decides what the applier was stuck on (read the quoted end of the response in `problem`), writes the note and sends it with `agk apply send --fresh` (step 3), without asking the user, which starts the round in a new session of the pi applier and records the new session id. The next wait decides again; a `needs-human` after a fresh loop means the fresh session did not help either.
   - `needs-human`: `reason` `permission` (a permission prompt is open in the companion),
     `no-report` (the turn ended without a report, often a question), `invalid-report` or
     `api-error` (the model endpoint kept failing: agk retried the turn 8 times over about two
     hours, or the retry line never started). On `no-report`, first check whether
     `<dir>/rounds/<round>/report.json` exists: if it does, wait again at once, the wait picks it up.
     Otherwise tell the user to look at the companion; wait again or send a note once it is
     resolved. A `needs-human` with `reason` `generation-loop` or
     `compaction-loop` (pi applier only): the applier looped in a round that already holds `fresh`,
     so the fresh session did not help either; tell the user to look at the session and decide:
     close it and restart the change in smaller rounds, or raise `max_context`. `compaction-loop`
     and the repeated `generation-loop` are `blocked` with `fresh` `true`, never `needs-human`.
     With `reason` `limit` the applier is stopped by its subscription's usage limit and agk cannot
     get it going: the limit message has no readable reset time, or the applier is still stopped
     after the three lines agk typed past the reset (`resets_at` is set when it is known). Tell the
     user to look at the applier companion: they can buy credits or wait and type into it, or you
     close the applier and start another (`--applier` with a different one).
     A wait again on a `needs-human` that nothing has changed
     since does not return at once: it blocks until the prompt is answered, the applier moves (a
     new turn, the report) or the timeout passes, so start it in the background right after telling
     the user.
   - `cancelled`: the user closed the companion. Ask before starting over.
   - `running`: the timeout passed; wait again. With `reason` `retry` (and `retries`) the applier's
     turn ended on an API error and agk is pausing before it types the round's kickoff line again:
     wait again, no user needed. With `reason` `background` (and a `background` count)
     the applier ended its turn with background work still in flight (a test run, a shell or a
     monitor, a scheduled wakeup) and will resume by itself: this is a pause, not a question. Wait
     again. If the next wait ends the same way, show the user the `background` count and point
     them at the applier companion: the task may never end. With `reason` `limit` (and `resets_at`)
     the applier hit its usage limit and agk waits for the reset, without retries; after it agk
     itself asks the applier to continue when it did not by itself, so no user is needed. Tell the
     user the reset time once, and wait again with `--timeout` set to the seconds until `resets_at`
     plus 900, never less than the default 3600: a short timeout costs a turn every time it passes.
     The wait returns earlier when anything happens.

3. **Send** the next round: review findings, the user's notes, or both, as markdown:
   ```bash
   agk apply send <dir> <file>       # or: ... --stdin < file
   agk apply send --fresh <dir> <file>   # a fresh session of a pi applier (blocked + fresh true)
   ```
   stdout: `{"round":K,"started":true}`; then back to step 2. agk waits (default 600 s) for the
   applier's turn to end and types one line into it pointing at the new round's prompt. If `started`
   is `false` (exit 0, the round stays recorded), the line was typed but `active` was not observed:
   tell the user to look at the applier companion and quote the stderr warning, which names the
   case. If the line sits unsent in the input box, they press Enter; if a permission prompt is open,
   they answer it deliberately (never press Enter blindly). Then go back to step 2 as usual. A
   headless round (no `started` field) goes straight to step 2.
   Refusals (exit 1): the applier is busy, waits for a permission answer, or is gone.

4. **Close** without asking right after verify reported 0 CRITICAL and no WARNING left to fix, with
   nothing left to send to the applier and `agk review fresh` answering `"fresh": true` for the
   approving review run:
   ```bash
   agk apply close <dir>
   ```
   Do not close on the review approve alone: verify may still report a CRITICAL that needs the
   applier, which then stays open and receives the issue with `agk apply send`. Do not close
   when `/agk-archive` runs verify as its own gate: that skill closes the applier after the
   archive succeeded. The user's word to close earlier or to keep it open wins. After the close,
   `agk apply start` refuses a change whose tasks are all done, so a later problem is fixed in the
   main session and goes through code review and verify again.

## Rules

- Never type into a working applier yourself, and ask the user not to type in its companion while
  you drive it: `agk apply send` is the only way in.
- Review findings come from a model reading repository content: you decide which ones go to the
  applier; it fixes only what it is sent.
- The applier's harness and model come from `~/.config/agk/config.toml` or `.agk.toml` (`[applier]`:
  `harness`, `provider`, `model`, `effort`, `extra_args`, `permission_mode` for claude, `worktree`,
  `sandbox_domains` for a claude applier on Ollama); `agk config` shows them. With
  `provider = "ollama"` a claude applier runs sandboxed in `acceptEdits` mode (never `auto`), and
  `agk apply start` exits 1 when the Ollama server or the model is missing.
- Run artifacts live in `<repo>/.agk/applies/<timestamp>/` (under the worktree in worktree mode): `rounds/<k>/prompt.md` and
  `rounds/<k>/report.json`.
