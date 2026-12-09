# Design

## Context

`agk apply start` already supports both modes. The resolved `[applier] worktree` setting chooses one,
and `--worktree` / `--no-worktree` override it for a single run. A dirty main checkout does not
block worktree mode: the plan commit goes through a pathspec, so it commits only
`openspec/changes/<change>/`, and the pull is `--ff-only`. What is missing is a moment where someone
chooses the mode. The skills call `agk apply start <change>` bare, so the default always wins. See
proposal.md, Why.

## Goals / Non-Goals

**Goals:**
- The mode is a deliberate choice whenever the config does not make it: the user's in the
  interactive flow, the model's (logged) in the autopilot.
- Concurrent autopilot runs in one repository end up isolated without any setup.

**Non-Goals:**
- No CLI change: `agk apply start` does not refuse a second applier, and `agk` gets no
  "live runs" query. The skills decide.
- No change to the default of `[applier] worktree`.
- No question in `agk-propose`, `agk-review` or `agk-archive`: only the start of the applier picks
  the mode.

## Decisions

1. **The question lives in the skill, not in the CLI.** `agk apply start` runs non-interactively,
   from agents and inline, and its contract is JSON on stdout. A prompt there would break that.
   The skill already reads `agk config` style output and talks to the user. Alternative: a refusal
   in the CLI when another applier run is live in the checkout. That would need a liveness query
   over agterm, and it would still leave the single-run case defaulting silently.

2. **"Dirty outside the change" is the signal, for both the recommendation and the autopilot.**
   Command: `git status --porcelain --untracked-files=all`, ignoring paths under
   `openspec/changes/<change>/` (gitignored `.agk/` and `.worktrees/` never show up). Any other path
   means someone else's work is in the tree, and the review diff and verify would read it. This
   catches the `../ctf` case: the second run sees the first run's untracked change directory, and
   once the first applier has started, its edits too. It also catches the user's own uncommitted
   work. Alternative: detect live applier runs from `.agk/applies/*/` plus `agtermctl`. No
   "closed" marker exists on disk, so that would need agterm calls from the skill. It would also
   miss the user's own edits and other changes still in planning.

3. **The autopilot decides in step 1, before the first plan review round.** The decision log rule
   says a decision is written before the round that acts on it and is reviewed with the plan. A
   decision taken at step 3 would change `decisions.md` after the plan approved and cost another plan
   round. In step 1 the run's own change directory already exists, so the exclusion is exact. The
   state can change between step 1 and step 3 (another run starts in between). The step-1 decision
   still holds: a run started later sees this run's untracked change directory and goes to a
   worktree itself.

4. **Precedence: named mode, then config, then question or heuristic.** A mode the user named, in
   the request to `/agk-apply` or in the autopilot's idea, wins over everything. The skill passes
   its flag, asks nothing and logs no decision. This keeps the existing per-run override
   (`--no-worktree` with the setting true, `--worktree` with it false) reachable from the skills.
   With no named mode, a true setting decides, and the start stays bare as today. Only with no named
   mode and a false setting does the question (interactive) or the heuristic (autopilot) apply.
   After a question or a decision the skill passes `--worktree` or `--no-worktree`, never a bare
   start, so a config edit between the choice and the start cannot flip it.

5. **How the session finds out its situation.** Setting: `agk config` →
   `applier.worktree`. Linked worktree: `git rev-parse --git-dir` differs from
   `git rev-parse --git-common-dir`. In a linked worktree the CLI creates nothing and runs there
   anyway, so there is nothing to ask.

6. **Codex.** The skills are shared with Codex, which has no `AskUserQuestion`. The skill names the
   tool for Claude Code and says: otherwise ask in chat with the same two answers and the
   recommendation, end the turn, and start after the answer.

7. **Evals.** The stand-in `agk` gets `config`, printing the applier's `worktree` as true when the
   case holds the `worktree` marker (that marker now means "configured"), else false. `apply start`
   plays worktree mode on `--worktree`, or on the marker without `--no-worktree`. Both need the
   scaffold's pending worktree. New cases:
   - `autopilot-dirty-checkout` replays the `../ctf` incident. Scaffold: `--pending-worktree` plus
     an untracked `openspec/changes/other-change/proposal.md` and nothing else, no marker. A filter
     that wrongly drops all of `openspec/changes/` instead of the run's own change directory fails
     here. Graders: the decision before the first plan round names `openspec/changes/other-change/`,
     the start carries `--worktree`, and the report names the worktree path.
   - `autopilot-mode-in-idea`: clean checkout, no marker, `--pending-worktree`, and an idea that
     says to implement in a worktree. Expects `--worktree` and no mode decision.
   - `autopilot-checkout-in-idea`: the `worktree` marker (setting true) and an idea that says to
     implement in the current checkout. Expects `--no-worktree`, no mode decision and no plan
     commit.

   `autopilot-happy-path` gains graders for the clean checkout (a `--no-worktree` start and its
   `[impl]` entry). `autopilot-worktree` gains graders for the configured mode (no flag, no mode
   decision). The `agk-apply` question has no eval: the suite covers only the four workflow skills,
   and `agk-apply` has no case plugin today.

## Risks / Trade-offs

- [Two autopilot runs reach step 1 within seconds, before either wrote its change directory] →
  Both see a clean checkout and pick it. The window is the time `openspec-propose` takes to write
  the first file. The user's own uncommitted edits, common in practice, already push both runs to
  worktrees. Accepted.
- [An autopilot run picks a worktree for a trivial foreign edit (a stray `backlog.md` change)] →
  The cost is a plan commit and a later merge through `/agk-archive`. That is cheaper than a review
  and verify over mixed diffs. The decision names the paths, so the user sees why.
- [A user answering "current checkout" with foreign edits present] → It is their call. The question
  names the paths, so the choice is informed.
- [Existing autopilot evals record one more `[impl]` decision] → Graders that count or order
  decisions are checked in the tasks. `[scope]` entries still come first in the report.
