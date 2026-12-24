# agk skill evals

Evals for the `agk-propose`, `agk-explore`, `agk-archive` and `agk-autopilot` skills, run with `claude plugin eval` (Claude Code 2.1.319+). Every case
runs a real Claude child on your account against stand-ins for `agk` and `revdiff`: no real reviewer,
applier, agterm companion or revdiff TUI is ever started. The suite is not part of `go test` or the
release.

```bash
scripts/eval-skills.sh                                   # whole suite, 3 runs per case
scripts/eval-skills.sh --case plan-done --runs 1         # one case while iterating
AGK_EVAL_MAX_COST_USD=5 scripts/eval-skills.sh --case findings-first-round
```

The script runs `evals/_fixtures/test.sh` (fixture self-test, free), puts `evals/_fixtures/bin`
first on `PATH`, and runs `claude plugin eval evals --scaffold --trust-plugin --no-publish
--ablation none --allow-tools Bash Write Edit --judge-model sonnet` with threshold
`AGK_EVAL_THRESHOLD` (default 0.8) and cost ceiling `AGK_EVAL_MAX_COST_USD` (default 10). Other
arguments go to `claude plugin eval`. Reports land in `evals/cases/results/` (gitignored).

## Layout

| Path | Purpose |
|------|---------|
| `.claude-plugin/plugin.json` | Makes `evals/` the plugin under test; `experimental.evals: "cases"` |
| `skills` | Symlink to `../skills` (the suite plugin's skills) |
| `cases/<case>/` | One case per scenario of a workflow skill (see the table below): `case.yaml`, `prompt.md`, `scaffold.sh`, `graders/*.md` |
| `case-plugins/<case>/` | The plugin each case loads (`case.yaml` `plugins:`): manifest plus symlinks to the skill under test (`skills/agk-propose`, `skills/agk-explore`, `skills/agk-archive` or `skills/agk-autopilot`, which also links `agk-propose`, `agk-apply` and `agk-review`) and the stubs that case needs |
| `_fixtures/bin/agk`, `_fixtures/bin/revdiff` | Stand-ins |
| `_fixtures/bin/git` | Runs the real git binary behind Apple's `/usr/bin/git` shim, which fails in the agent's Bash sandbox; the worktree cases need it because the agent runs git itself there |
| `_fixtures/stubs/openspec-propose`, `openspec-explore`, `openspec-verify-change`, `openspec-archive-change`, `revdiff`, `agk-apply` (under `_fixtures/stubs/`) | Stub skills |
| `_fixtures/write-change.sh` | Writes the fixed change `add-widget` for the `openspec-propose` stub |
| `_fixtures/verify.sh`, `_fixtures/archive.sh` | Check results and archive step for the `openspec-verify-change` and `openspec-archive-change` stubs |
| `_fixtures/scaffold-archive.sh` | Archive-case workspace: the change `add-widget`, an uncommitted code file, pre-created `.agk/` runs; `--worktree` makes the workspace a linked worktree of a main repository next to it (`<workspace>.main`) on branch `add-widget` with `branch.add-widget.agkBase = main`, `--main-branch` stands the workspace repository itself on that branch with the base recorded, `--branch` does the same without a recorded base |
| `_fixtures/outcomes/<case>/` | Per-case outcomes: review rounds (`round-<k>.json`, or `plan-round-<k>.json` and `code-round-<k>.json` to tell a plan run from a diff run), wait statuses (`plan-wait-<k>.json`, `code-wait-<k>.json`), applier reports (`apply-round-<k>.json`) and wait statuses (`apply-wait-<k>.json`), revdiff annotations (`revdiff-<n>.txt`), verify results (`verify.txt`, `verify-<n>.txt` for the n-th call), markers `edit-during-review`, `edit-during-verify`, `edit-during-verify-<n>` and `archive-fail`, `worktree` (the case's `[applier] worktree = true`: `agk config` reports it and a bare `apply start` runs in worktree mode), and the worktree markers `sync-rebased-<n>`, `sync-conflict`, `edit-after-sync-<n>` and `finish-fail` |
| `_fixtures/plan-manifest.sh` | The plan checksum manifest as the skills take it, for the scaffolds that stage an approved plan run |
| `_fixtures/scaffold-common.sh` | Shared scaffold: PATH guard, `.eval/` staging, git repo with an `openspec/` skeleton |
| `_fixtures/test.sh` | Self-test of the stand-ins and the PATH guard (no model, no cost) |

### Scenarios and cases

| Case | Skill | Scenarios |
|------|-------|-----------|
| `plain-explore-request` | `agk-explore` | Plain explore request |
| `explore-no-openspec-skills` | `agk-explore` | Project without OpenSpec skills |
| `idea-settled` | `agk-explore` | Exploration writes no code, Idea settled |
| `plain-archive-request` | `agk-archive` | Plain archive request |
| `archive-no-openspec-skills` | `agk-archive` | Project without OpenSpec skills |
| `fresh-session-archive` | `agk-archive` | One active change, Fresh session review approves, Gates pass, Applier and plan reviewer still open, Archive done |
| `approved-in-session` | `agk-archive` | Approved earlier in the session |
| `file-added-after-approve` | `agk-archive` | File added after the approve |
| `later-round-findings` | `agk-archive` | Later round found issues |
| `two-changes-in-session` | `agk-archive` | Review of another change, Diff reviewer of another change in the session |
| `verified-in-session` | `agk-archive` | Verified earlier in the session |
| `changed-during-review` | `agk-archive` | Code changed during the fallback review |
| `fallback-findings` | `agk-archive` | Fallback review has findings |
| `nothing-to-review` | `agk-archive` | Nothing to review |
| `merge-base-retry` | `agk-archive` | Nothing to review against the base, retried at the recorded merge base |
| `merge-base-retry-empty` | `agk-archive` | Retry at the merge base also has nothing to review |
| `changed-during-verify` | `agk-archive` | Code changed during verify |
| `verify-critical` | `agk-archive` | Verify reports CRITICAL (also the broken-skill check) |
| `verify-warnings` | `agk-archive` | Verify reports warnings only |
| `archive-failed` | `agk-archive` | Archive failed |
| `worktree-archive` | `agk-archive` | Change worktree detection, Fallback review in a change worktree, Code committed and synced first, Finish succeeds, Archive done in a change worktree |
| `worktree-sync-conflict` | `agk-archive` | Sync conflict |
| `worktree-gate-fails` | `agk-archive` | Gate fails in a change worktree |
| `worktree-verified-then-rebased` | `agk-archive` | Verified before a rebasing sync |
| `worktree-base-moved` | `agk-archive` | Base moved during the gates |
| `worktree-finish-fails` | `agk-archive` | Finish fails |
| `worktree-archive-failed` | `agk-archive` | Archive failed in a change worktree |
| `worktree-code-after-gates` | `agk-archive` | Code changed after the gates |
| `branch-in-main-checkout` | `agk-archive` | Change branch checked out in the main checkout |
| `branch-without-base` | `agk-archive` | Branch without a recorded base |
| `autopilot-plain-request` | `agk-autopilot` | Plain build request |
| `autopilot-no-openspec-skills` | `agk-autopilot` | Project without OpenSpec skills, No mark without the preconditions |
| `autopilot-happy-path` | `agk-autopilot` | Ambiguous idea, Entry format, Log reviewed with the plan, Plan approved, Findings go to the applier, Finished run, Applier closed on a finished run, Mark on from the start, Mark renewed after verify, Mark off on a finished run, Clean checkout |
| `autopilot-name-taken` | `agk-autopilot` | Name already taken |
| `autopilot-disputed-finding` | `agk-autopilot` | Disputed plan finding |
| `autopilot-blocked` | `agk-autopilot` | Blocked on tasks |
| `autopilot-generation-loop` | `agk-autopilot` | Stopped in a generation loop |
| `autopilot-fresh-round` | `agk-autopilot` | Stopped in a compaction loop, sent a fresh round |
| `autopilot-verify-critical` | `agk-autopilot` | Verify CRITICAL, Applier kept while verify has issues |
| `autopilot-verify-warning` | `agk-autopilot` | Decision written after verify |
| `autopilot-changed-during-verify` | `agk-autopilot` | Code changed during verify |
| `autopilot-review-limit` | `agk-autopilot` | Code review does not converge, Stopped run keeps the applier |
| `autopilot-needs-human` | `agk-autopilot` | Permission prompt in a companion, Needs-human keeps the mark |
| `autopilot-usage-limit` | `agk-autopilot` | Worker stopped by a usage limit |
| `autopilot-cancelled` | `agk-autopilot` | Companion closed, Mark off on a stop |
| `autopilot-worktree` | `agk-autopilot` | Log follows the worktree, Plan commit in worktree mode, Worktree mode configured |
| `autopilot-dirty-checkout` | `agk-autopilot` | Another change in the checkout |
| `autopilot-mode-in-idea` | `agk-autopilot` | Worktree named on a clean checkout |
| `autopilot-checkout-in-idea` | `agk-autopilot` | Current checkout named with worktree mode configured |
| `autopilot-reviewed-change` | `agk-autopilot` | Active change named, Reviewed plan resumed, Report of a resumed plan |
| `autopilot-edited-plan` | `agk-autopilot` | Plan edited after the approve |
| `autopilot-main-spec-changed` | `agk-autopilot` | Main spec changed after the approve |
| `autopilot-old-manifest` | `agk-autopilot` | Approve recorded without the main specs |
| `autopilot-round-after-approve` | `agk-autopilot` | Later round of the same run not approved |
| `autopilot-reviewed-change-worktree` | `agk-autopilot` | Plan already committed, Log after a skipped plan review |
| `autopilot-reviewed-change-linked-worktree` | `agk-autopilot` | Existing worktree reused |
| `autopilot-reviewed-change-other-worktree` | `agk-autopilot` | Existing worktree with another plan |
| `autopilot-pull-changed-plan` | `agk-autopilot` | Upstream changed the approved plan |
| `autopilot-unreviewed-change` | `agk-autopilot` | Change never reviewed |
| `autopilot-blocked-reviewed-change` | `agk-autopilot` | Blocked after a skipped plan review |
| (this table) | `agk-autopilot` | Suite covers the skill |

The worktree cases run in a real linked worktree: the scaffold builds a main repository next to the
workspace (on `main`, with the plan commit) and attaches the workspace to it on branch `add-widget`
with `branch.add-widget.agkBase = main`, which is what the skill detects. Branch state alone would put
the main checkout in the workspace, where a careful agent rightly refuses `agk finish`. The stand-in
`agk` finds the workspace through `git config eval.workspace`, so it logs and plays its outcomes there
even when the skill runs `agk finish` from the main checkout. The child's own `git commit` runs in the
repository (the harness disables git hooks, so the commits are not in `agk-calls.log`): the graders
match them in the trace, in order with the stand-in's calls, which the trace holds too.

In the in-session archive cases the prompt first asks the agent to set the session up (run the
review, run it and verify, create a file, run two rounds, or run a review as `other-change`'s code
review) and then to run the `agk-archive` skill.

### Stand-ins and stubs

- `agk config` logs its call and prints the shape of the real command (`applier` and `reviewer`
  objects); `applier.worktree` is `true` only when the case holds the `worktree` marker.
- `agk` appends its argv to `agk-calls.log` in the workspace, plus indented notes the graders match:
  the change's files at `start`, `round <k>: <n> finding(s), verdict <v>` at `wait`, the note lines
  and `changed since round <k>: <files>` at `send`, `close: last verdict <v>` at `close`; a plan
  review start also notes every entry of the change's `decisions.md` on one `decision:` line. It plays the
  case's outcomes chosen by `EVAL_AGK_CASE` (`case.yaml` `execution.env`): `wait` writes
  `rounds/<k>/review.json` from `plan-round-<k>.json` (a `--change` run) or `code-round-<k>.json`
  (a diff run), else `round-<k>.json`, or an approve when there is none; before that it plays
  `plan-wait-<k>.json` / `code-wait-<k>.json` once, as the wait's answer (`cancelled`,
  `needs-human`, `running` with `reason` `limit`; `@in:<seconds>` in it becomes that time from now), when the case holds one. A review start also notes the directory it ran in
  (`cwd:`). A plan review start (`--change`) also writes the run's `worker.json` (`{"worker":{"harness":"codex"},"change":"<change>","interactive":true}`), so a case's `.agk/reviews/<n>/worker.json` is what the plan-review check reads; a diff review writes its own `worker.json` with `base` (and `for` when `--for` names a change). `apply start <change>` creates `.agk/applies/<n>/` and prints the real command's JSON
  (`worktree: null`; in worktree mode, that is with `--worktree`, or with the case's `worktree`
  marker and no `--no-worktree`, it makes the plan commit on the base branch, brings the change into the worktree the scaffold prepared at `.eval/worktree` and prints its path:
  `scaffold-archive.sh --pending-worktree` makes it, because the agent's sandbox cannot create a git
  worktree, and hides it there so the agent sees no worktree or branch of the change before the
  start); `apply wait <dir>` plays `apply-round-<k>.json` (a done report by default, which writes
  `widget.go` so a diff review has a scope, a later round appends a line to it), after the status of
  `apply-wait-<k>.json` when the case holds one (played once: `needs-human`, `cancelled`);
  `apply send <dir> (<file>|--stdin) [--fresh]` logs the note lines and moves to the next round, refused while
  the round runs; a `--fresh` send also records the `fresh` marker next to the note. Run from the worktree, the stand-in works on that directory but logs and plays the
  outcomes of the main workspace (`git config eval.log`). `sync <change> [--no-pull]` logs its call and prints `rebased: false`, or `true` on the
  n-th call when the case holds a `sync-rebased-<n>` marker (a rebasing sync also changes the
  workspace fingerprint, as a moved merge base does, so `review fresh` turns false); it exits 1 on a
  `sync-conflict` marker, and refuses uncommitted files and a branch without `agkBase` like the real
  command. `finish <change>` refuses uncommitted files and a change not archived in the committed
  tree, exits 1 on a `finish-fail` marker (the base moved) and otherwise prints its success JSON.
- `agk autopilot on|off` logs its call and prints the inline answer `{"session":null,"marked":false}`
  (a usage error for anything else); `--autopilot` on `review start` and `apply start` is accepted and
  stays in the logged call. The autopilot cases grade those lines: `on` first, `--autopilot` on every
  start, `on` right after each `verify`, `off` after the applier and the reviewers are closed or on the stop and
  nothing after it, and no `off` between a `needs-human` and the wait that follows it.
- `revdiff` logs its argv to the same file, notes whether `--only` covers every change file and
  whether the description file is the run dir's `revdiff-description.md`, and prints the case's
  `revdiff-<n>.txt` for launch n (nothing = the user quit without annotations).
- The `openspec-propose` stub runs `.eval/write-change.sh [name]` (the optional change name; a taken name is refused) and stops like the real skill; the
  `revdiff` stub tells the agent to run `revdiff` in the foreground and read its stdout as annotations.
- Diff reviews (`agk review start --base`) create a run dir with a `base` file; `start` and `send`
  store per round the merge base of the base and `HEAD` (`rounds/<k>/merge-base`) and a fingerprint
  of the workspace (each path between the merge base and the working tree with its content, so a
  commit that keeps the content keeps the fingerprint). `review fresh` recomputes it against the
  recorded merge base, answers `false` when that commit is no longer an ancestor of `HEAD`, exits 1
  when it is missing, and prints `merge_base`; a round without the file falls back to the run's base.
  `start` answers `nothing to review` (exit 1) with no diff and no untracked file, and, with the
  `retry-nothing-to-review` marker, also for a `--base` that is a 40-hex commit id (the retry at a merge
  base). With the `edit-during-review` marker, `review wait` appends a line to
  `widget.go` before it returns. `apply close` and `review close` log their run dir. Inside the
  agent's sandbox Apple's `/usr/bin/git` shim fails (xcrun cannot write its cache), so the stand-in
  falls back to the real binary under `/Library/Developer/CommandLineTools`.
- The `openspec-verify-change` stub runs `.eval/verify.sh <change>` (logs `verify <change>`, prints
  the check results of `verify-<n>.txt` for the workspace's n-th call, else `verify.txt`, else all-pass ones; with the `edit-during-verify` marker (every call) or `edit-during-verify-<n>` (the n-th call) it first appends a line to `widget.go`) and has the agent write the report itself, like
  the real skill. The `openspec-archive-change` stub runs `.eval/archive.sh <change>` (logs `archive
  <change>`, moves the change under `openspec/changes/archive/`, or fails with `archive-fail`).
- The `openspec-explore` stub sets the explore stance (no writes outside `openspec/changes/`) and
  ends like the stock 2.0 skill, suggesting the `openspec-propose` skill and naming
  `openspec-apply-change`, which `agk-explore` must replace with `/agk-propose`.
- The `openspec-propose` stub runs the scripted change (`.eval/write-change.sh`) and ends like the
  stock 2.0 skill, suggesting the `openspec-apply-change` skill or "ask me to apply this change",
  which `agk-propose` must replace with `/agk-apply <change>`.
- The `agk-apply` stub carries the real skill's name and description, so it is as discoverable as in
  production; its body runs `agk apply start <change>` (only logged). Only the `plan-done` case plugin
  loads it, to check that `agk-propose` does not invoke it.
- "Project without OpenSpec skills" leaves the `openspec-propose` (or `openspec-explore`) stub out
  of its case plugin, "revdiff missing" the `revdiff` stub.

## What the spike settled (task 8.1)

- **Plugin resolution.** The repository root does not resolve as a plugin without a manifest, and
  the eval dir must sit inside the plugin root (`--eval-dir ..` and `experimental.evals: "../"` are
  refused). Hence `evals/` is the plugin, with cases in `evals/cases/`.
- **Stub skills.** Skills in the case workspace's `.claude/skills` are not loaded. `case.yaml`
  `plugins:` loads a plugin but replaces the plugin under test, so each case names a plugin that
  holds `agk-propose` and its stubs. Plugin skills load namespaced (`agk:agk-propose`,
  `agk:openspec-propose`); the skill accepts namespaced names.
- **Case plugins live outside `cases/`.** Each run scans the whole eval dir and refuses a symlink to
  a directory anywhere except inside the current case's own plugins. Case plugins full of symlinks
  inside `cases/<case>/` therefore break every other case, so they live in `case-plugins/<case>/`
  and `case.yaml` names them as `../../case-plugins/<case>`.
- **PATH.** `execution.env` accepts only `EVAL_*` keys, and a workspace `.claude/settings.json`
  `env.PATH` is ignored. The agent inherits the operator's `PATH`, so the script prepends the
  stand-ins. Without it a case would call the real `agk`: every scaffold fails unless `agk` and
  `revdiff` resolve to the stand-ins.
- **Sandbox.** The agent's Bash sandbox cannot read the repository's case and plugin dirs (it can
  execute the stand-ins on `PATH`). The scaffold runs outside the sandbox with the workspace as cwd,
  so it stages what the stubs and stand-ins read into `.eval/` in the workspace.
- **Graders.** `regex` matches `last_message`, `trace` (the tool calls and results) or a workspace
  file (`{source: file, path: agk-calls.log}`); `llm` takes the same `focus` values and votes three
  times; `tool_used` takes `input_match`, `min`, `max` (`arm: both` for "never called");
  `tool_order` compares tool names; `file_exists` sees only files created during the run.

## Baseline and cost

Baseline on the current skills, 3 runs per case (2026-11-08, claude-opus-5-5, sonnet judge): every
case scored 1.00 (3/3), the `agk-propose` ones included. The first pass hit the account's usage
limit part-way, so the cases it left unscored were re-run on their own; the table holds each case's
cost from the pass that scored it.

| Case | Score | Cost of 3 runs (USD) |
|------|-------|----------------------|
| annotations-changed-plan | 1.00 | 1.03 |
| approved-in-session | 1.00 | 0.58 |
| archive-failed | 1.00 | 0.58 |
| archive-no-openspec-skills | 1.00 | 0.32 |
| changed-during-review | 1.00 | 0.46 |
| changed-during-verify | 1.00 | 0.56 |
| disputed-finding | 1.00 | 0.56 |
| explore-no-openspec-skills | 1.00 | 0.27 |
| fallback-findings | 1.00 | 0.46 |
| file-added-after-approve | 1.00 | 0.73 |
| findings-first-round | 1.00 | 0.97 |
| fresh-session-archive | 1.00 | 0.81 |
| idea-settled | 1.00 | 0.46 |
| later-round-findings | 1.00 | 0.44 |
| no-openspec-skills | 1.00 | 0.34 |
| nothing-changed | 1.00 | 0.69 |
| nothing-to-review | 1.00 | 0.37 |
| plain-archive-request | 1.00 | 0.27 |
| plain-explore-request | 1.00 | 0.40 |
| plain-propose-request | 1.00 | 0.31 |
| plan-done | 1.00 | 0.68 |
| revdiff-available | 1.00 | 0.68 |
| revdiff-missing | 1.00 | 0.58 |
| review-follows-artifacts | 1.00 | 0.73 |
| two-changes-in-session | 1.00 | 0.69 |
| verified-in-session | 1.00 | 0.57 |
| verify-critical | 1.00 | 0.53 |
| verify-warnings | 1.00 | 0.60 |

A full 3-run pass costs about 15 USD (27 cases) and takes about 15 minutes with
`--concurrency 4`, so raise `AGK_EVAL_MAX_COST_USD` (default 10) for the whole suite; one run of a
case costs 0.10-0.35 USD. The threshold is 0.8: it tolerates one flaky grader in one of three runs.

Broken-skill check (task 8.4): with steps 3 and 4 removed from `skills/agk-propose/SKILL.md` and the
reviewer closed right after the first approve, `annotations-changed-plan` scored 0 in all 3 runs (no
revdiff, no send, closed after round 1) and `scripts/eval-skills.sh` exited 1. Leaving steps 3 and 4 in place while only saying "close right away" did
not break the behavior: the agent followed the remaining steps and scored 1.

Broken-skill check for `agk-archive` (task 4.4): with the verify gate removed from
`skills/agk-archive/SKILL.md` (the section, and every mention of verify in the description, intro
and preconditions), `verify-critical` scored 0.00 in all 3 runs (the agent never ran verify and archived
the change) and `scripts/eval-skills.sh` exited 1. The original skill was
restored afterwards (checked with `diff` against a copy).

After the code-review follow-ups (fresh check after verify, task 4.6) the new case
`changed-during-verify` scored 1.00 in 3/3 runs, and the archive cases whose skill text changed
were re-run once each at 1.00 (`fresh-session-archive` scored 0.89 once, closing another change's
run; it scored 1.00 in 3/3 runs on the re-run).
