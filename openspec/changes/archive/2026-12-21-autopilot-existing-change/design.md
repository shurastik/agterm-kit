# Design

## Context

`skills/agk-autopilot/SKILL.md` has one entry: an idea. Step 1 writes a change with
`openspec-propose`, creates `decisions.md` and settles the worktree mode; step 2 runs the plan review
loop of `agk-propose` (checksum manifest before every start and send, `approved.sha` on a passing
round); step 3 starts the applier. A change already written and reviewed by `/agk-propose` has the
same evidence on disk that the autopilot's own plan review leaves:

- `.agk/reviews/<run>/worker.json` of a plan run holds `"change": "<change>"` (a diff run holds
  `"base"` and `"for"` instead);
- `<run>/approved.sha` is the manifest of the change's files (`find openspec/changes/<change> -type
  f -print0 | sort -z | xargs -0 shasum`, run from the repository root) taken right before the round
  that approved them, copied there only when the files still matched at the approve.

Run directories are named `YYYYMMDD-HHMMSS` with a `-<n>` suffix on a collision
(`internal/rundir`); the eval stand-in numbers them `1`, `2`, ... Both order correctly under
`sort -V`.

## Goals / Non-Goals

**Goals:**

- `/agk-autopilot <change>` on an active change runs that change, without `openspec-propose`.
- A plan whose approve covers its current files goes straight to the applier.
- Every other path keeps today's guarantee: a planning edit reaches the applier only after a plan
  review round approved it.

**Non-Goals:**

- Resuming a run past the plan: an earlier applier or code review run of the change is not picked
  up; the autopilot starts the applier as for a new change.
- Changing `agk` itself: the plan-round fingerprint inside `agk` is a backlog item (see Decisions).
- Changing `agk-propose`'s handoff (it still names only `/agk-apply <change>`).

## Decisions

### Active change detected by the first word of the argument

The skill runs `openspec list --json` and compares the argument's first word with the names of the
active changes. A match makes the run an existing-change run; the rest of the argument is the
user's notes (rule 1 of **Worktree mode** reads them, as it reads an idea today). No match: the
argument is an idea, and the existing rule for a taken name stays as it is.

Alternative: an explicit form (`--change <name>`). Rejected: a change name is a kebab-case slug and
an idea is a sentence, so a first word that equals an active change's name is the user naming it;
the flag would add syntax to every invocation for a collision that does not occur in practice.

### The plan-review check lives in the skill

The manifest and `approved.sha` are a convention of the skills (`agk-propose` step 2), not of
`agk`, so the check that reads them lives in the skill, run from the repository root. `agk-propose`
takes `pending.sha` right before every start and send and copies it to `approved.sha` only when a
round approved and the files still matched, but it never removes an older `approved.sha`. An
`approved.sha` alone therefore says that some round approved those files, not that the last round
did. The check asks for all of:

1. The latest plan run of the change:
   ```bash
   latest=$(for d in .agk/reviews/*/; do grep -qE '"change": *"<change>"' "$d/worker.json" 2>/dev/null && echo "${d%/}"; done | sort -V | tail -n 1)
   ```
2. Its last round (`k=$(cat "$latest/round")`) is completed: `$latest/rounds/$k/review.json`
   exists, with verdict `approve` and an empty `findings` list (the skill reads the JSON itself).
3. The approve belongs to that round: `cmp -s "$latest/approved.sha" "$latest/pending.sha"`
   (`pending.sha` is the manifest of the last round sent).
4. The files are still those: the manifest command (next section), piped to `diff -q
   "$latest/approved.sha" -`, prints no difference.

All four hold: skip step 2. Anything else (no run, a round running, findings, an approve recorded
for other files, a difference): run step 2 from round 1. Only the latest plan run counts: a newer run
that has not approved means the plan was not passed as it stands, even if an older run approved the
same files. An approve whose findings the user set aside in `agk-propose` fails item 2 and is
reviewed again: the safe side.

Alternative: `agk review fresh` for plan runs. It would need `agk` to record a fingerprint per plan
round, Go code and tests, and would then replace the manifest in `agk-propose` too. Out of scope
here; a backlog item records it.

### The manifest covers the main specs too

A plan review covers the change's files and the current main spec of each capability the change has a
delta for (`CollectPlan`, `internal/review/plan.go`). A manifest of the change's files alone misses a
main spec that changed after the approve, for example through the pull before the check: the plan may
no longer fit it. So the manifest of `agk-propose` step 2, which the autopilot's check reads, lists
those main specs as well:

```bash
{ find openspec/changes/<change> -type f; find openspec/changes/<change>/specs -name spec.md -type f 2>/dev/null | sed 's|^openspec/changes/<change>/|openspec/|'; } | sort | while read -r f; do if [ -f "$f" ]; then shasum "$f"; else echo "absent  $f"; fi; done
```

A main spec that does not exist gets an `absent` line, so one that appears later is a difference, and
an `approved.sha` taken by the older command, which has neither kind of line, never matches for a
change with delta specs: such an approve does not show which main specs it saw, so the plan is
reviewed once more, the safe side. The command also makes `agk-propose` itself notice a main spec that
changed while a round ran or before the close.

The scaffolds take the manifest with `evals/_fixtures/plan-manifest.sh`; the fixture self-test checks
that it and both skills hold the same command, and that an edited, removed or new main spec and an
older manifest all differ.

Alternative: leave the gap to the backlog item (`agk` records the fingerprint). Rejected by the user:
until then the autopilot could run a plan that no longer fits the main spec.

### The check reads the copy the applier will read

In worktree mode a start from the main checkout reuses an existing `.worktrees/<change>` as it is
(`internal/cli/worktree.go`: no copy from main, no pull, no commit), so the applier reads the
worktree's copy of the change, which may differ from the main checkout's. On an existing-change run
the skill therefore settles **Worktree mode** first (its rules read only the argument, the config and
the checkout's status, not the review runs), and when the mode is worktree, the session is not in a
linked worktree and `git worktree list --porcelain` holds `.worktrees/<change>` on branch `<change>`,
it `cd`s into that worktree before the check. The check, a plan review loop the check does not skip,
`agk apply start` (which then takes the linked-worktree path and reuses it) and every later step run
there. Its `.agk/reviews/` holds only the runs started there, so an approve recorded in the main
checkout never stands for the worktree's files.

Alternative: refuse the start when the two copies differ. Rejected: the worktree is where the run
continues anyway, and reviewing its copy needs no new stop.

### The base is pulled before the check

A worktree start from the main checkout pulls the base first (`internal/cli/worktree.go`,
`worktreeRoot`) and after the pull checks only that the change is still ready to apply. A plan
already committed on the base could therefore be approved, skipped by the check and then replaced by
an upstream commit before the applier reads it. So on an existing-change run, when the mode is
worktree, the session is not in a linked worktree, `.worktrees/<change>` does not exist and the base
has an upstream (`git rev-parse --abbrev-ref '@{upstream}'` succeeds), the skill runs `git pull
--ff-only` itself before the check. The check, and a plan review it does not skip, then read the
pulled files. `agk apply start` gets `--no-pull` in this case (with or without an upstream), so
nothing moves the plan after that. It also gets `--worktree`, even when the mode came from
`applier.worktree = true`: the pull can change a tracked `.agk.toml`, and `agk apply start` reads the config again, so
without the flag the applier could start in the main checkout (D19). A failed pull stops the run with git's error, as the same pull
inside `agk apply start` would. An idea is not affected: its change does not exist upstream.

Alternative: only pass `--no-pull`, without pulling. Rejected: the plan commit would land on a stale
base, which then diverges from its upstream, and `agk sync` pulls with `--ff-only`.

Alternative: compare the manifest again after the start. Rejected: the applier is already reading.

### `decisions.md` after a skipped review is written after `agk apply start`

`agk-propose` writes no `decisions.md`, so its `approved.sha` cannot list one; the check runs
before the skill writes anything. When the check skips the plan review, the decisions step 1 takes
(the worktree-mode `[impl]` entry) are not seen by a plan reviewer, so they must reach the code
review. They would not if `decisions.md` were written before `agk apply start`: in worktree mode agk
commits `openspec/changes/<change>/` on the base branch first (`internal/cli/worktree.go`), the code
review diffs against the merge base with that branch, and an unchanged `decisions.md` is then in the
base, outside the diff; `--for` only labels the run.

So on a skipped review the skill keeps step 1's decisions in mind, runs `agk apply start`, and only
then creates `decisions.md` (when missing) and writes them, in the checkout the applier works in (the
worktree when there is one). There the file is new or changed against the base, so the code review's
diff holds it. In the main checkout it is uncommitted, which the diff holds as well. A change that
came from a stopped autopilot run already holds `decisions.md` with its earlier entries, which its
plan review saw; the new entries are appended after `agk apply start` the same way.

When the plan review is not skipped, `decisions.md` is created before its first round as today.

### A start without a plan commit

A change written by `/agk-propose` may already be committed when the autopilot starts on it, and on
a skipped review the skill writes nothing into it before `agk apply start`. agk's plan commit is
then empty, and `CommitPaths` makes none (`internal/worktree/start.go`): the start succeeds without
a new commit. Step 3 today reads `git log -1 <base>` as the plan commit, which would then name
whatever commit is on top of the base, and the final report would suggest reverting it.

Uncommitted files alone do not mean a plan commit: when `agk apply start` reuses a worktree (the
session already runs in the change's linked worktree, or `.worktrees/<change>` exists), it returns
before the pull and `CommitPaths` (`internal/cli/worktree.go`), so dirty plan files stay dirty. The
skill therefore runs `git status --porcelain -- openspec/changes/<change>` in the checkout the start
runs in, right before and right after `agk apply start`: non-empty before and empty after means agk
committed them, and only then step 3 reads `git log -1 <base>` as the plan commit. Every other
outcome (clean before, or still dirty after) means no plan commit: the report says `agk apply
start` made no plan commit, without claiming why, and names no commit to revert. The pull of a new
worktree start cannot fake the two signs: an existing change is pulled before the check and started
with `--no-pull` ("The base is pulled before the check"), and the files of a change written in this
run are untracked, which a fast-forward never overwrites. A backlog item records the real fix: `agk
apply start` saying whether it committed.

Alternative: match the subject of `git log -1 <base>` against agk's plan commit message. Rejected:
it ties the skill to the message text (the eval stand-in's already differs, see the backlog), and a
pulled commit of the same change would match too.

The eval stand-in's worktree branch commits unconditionally and fails on an empty commit; it is
changed to skip the commit, as `CommitPaths` does, and to note `plan commit: none`. It also has no
reuse branch: started in worktree mode from the change's linked worktree, it asks for the hidden
`.eval/worktree` instead of returning the current one. It gains that branch (no pull, no commit,
the current worktree's path as `worktree`), so an eval reproduces a start that leaves dirty plan
files uncommitted, the case where a status taken only before the start would claim a plan commit.

### Plan reviewer started on demand

**Applier blocked** in the main checkout says to send planning edits to "the plan reviewer still
open from step 2". After a skipped review there is none. The rule becomes the one worktree mode
already has: the first planning edit with no plan reviewer open starts `agk review start --change
<change> --autopilot` (manifest first), the later ones `agk review send` on it; it has its own round
limit of 5. Step 6 closes it like any plan reviewer still open.

### Eval stand-in writes `worker.json` for plan runs

The real `agk review start --change` writes `worker.json` with `"change"`; the stand-in writes only
a `change` file. The skill's lookup reads `worker.json`, so the stand-in writes it as well (compact
JSON `{"worker":{"harness":"codex"},"change":"<change>","interactive":true}`, the same shape
`scaffold-archive.sh --run` already writes). The check's pattern accepts both the compact and the
indented form (`"change": *"<change>"`). The stand-in's run validators (`any_dir`, `apply_run`)
keep telling plan runs by their `change` file, so nothing else changes.

New cases scaffold the change with `scaffold-archive.sh --change` and a pre-created plan run
(`--run reviews:1:add-widget`) whose last round approved: `round`, `rounds/<k>/review.json` with
verdict `approve` and no findings, and `pending.sha` and `approved.sha` taken by the scaffold from
the committed files.

## Risks / Trade-offs

- [A plan approved by a reviewer the user never saw] The skip trusts any recorded approve of the
  current files, also one from a stopped autopilot run. That is the same trust `agk-propose` and the
  autopilot already give `approved.sha`. → Accepted.
- [`.agk/` cleaned up] Without run directories there is no evidence, and the plan is reviewed again.
  → Safe side; costs only the rounds this change wants to save.
- [Plan run made in a change worktree] Its run directory is under `.worktrees/<change>/.agk/`, not
  the main checkout's `.agk/`, so the lookup from the main checkout misses it and the plan is
  reviewed again. → Safe side; accepted.
- [Decisions written after the skip] They skip the plan reviewer and reach only the code reviewer,
  which sees them because they are written after the plan commit. → Only step 1's worktree entry
  arises there, an `[impl]` choice.
