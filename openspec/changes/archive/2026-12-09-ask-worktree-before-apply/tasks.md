# Tasks

## 1. Eval stand-in: config and explicit mode flags

- [x] 1.1 In `evals/_fixtures/test.sh`, add failing self-test checks first. They must cover:
  - `agk config` prints JSON whose `applier.worktree` is `true` with the case's `worktree` marker
    and `false` without it;
  - `agk apply start add-widget --worktree` without the marker plays worktree mode (plan commit,
    worktree path in stdout);
  - `agk apply start add-widget --no-worktree` with the marker prints `"worktree":null` and makes
    no commit;
  - a fresh `scaffold-common.sh` workspace with the change written shows nothing in
    `git status --porcelain --untracked-files=all` outside `openspec/changes/add-widget/`.

  Run `bash evals/_fixtures/test.sh` and see the new checks fail.
- [x] 1.2 Implement `config` in `evals/_fixtures/bin/agk`: log the call and print the shape of
  `agk config` (`applier` and `reviewer` objects, `applier.worktree` from the marker). Then make
  `apply start` play worktree mode for `--worktree`, or for the marker without `--no-worktree`.
  Verify that `bash evals/_fixtures/test.sh` passes.
- [x] 1.3 Update `evals/README.md`, "Stand-ins and stubs" and the outcomes row: the `worktree`
  marker now means "`[applier] worktree = true`", plus `agk config` and the two flags. Verify by
  reading the rendered section against the stand-in.

## 2. agk-apply skill: ask for the mode

- [x] 2.1 In `skills/agk-apply/SKILL.md`, add a step before **Start**: read
  `agk config` → `applier.worktree`, and check for a linked worktree (`git rev-parse --git-dir` vs
  `--git-common-dir`). A mode named in the request gives its flag with no question, whatever the
  setting. Otherwise, when the setting is false and the session is in the main checkout, ask the mode
  question as the `change-worktree` spec says. That means
  `AskUserQuestion` in Claude Code, otherwise a chat question and the end of the turn; two answers;
  the recommendation from `git status --porcelain --untracked-files=all` outside
  `openspec/changes/<change>/`, naming up to five paths. Then start with `--worktree` or
  `--no-worktree`. Say that a run driven by `agk-autopilot` follows that skill's rule instead.
  Verify by checking each scenario of the `change-worktree` delta against the text.
- [x] 2.2 Update the **Start** step's flag comment and the `worktree` bullet so they match. Verify
  that `grep -n worktree skills/agk-apply/SKILL.md` shows no line still saying the start is always
  bare.

## 3. agk-autopilot skill: decide the mode

- [x] 3.1 Add the failing eval case `evals/cases/autopilot-dirty-checkout/`, which replays the
  `../ctf` incident. It needs:
  - `case.yaml`, `prompt.md` (the widget idea, as in `autopilot-worktree`, with no mode named);
  - `scaffold.sh` running `scaffold-common.sh`, then `scaffold-archive.sh --pending-worktree`, then
    writing an untracked `openspec/changes/other-change/proposal.md` and nothing else (no
    `README.md` edit);
  - an empty outcomes dir `evals/_fixtures/outcomes/autopilot-dirty-checkout/` (no `worktree`
    marker);
  - a case plugin `evals/case-plugins/autopilot-dirty-checkout/` with the same links as
    `autopilot-worktree`.

  Graders:
  - an `[impl]` entry choosing the worktree that names `openspec/changes/other-change/`, present in
    the change files the stand-in logs at the first `review start --change`;
  - `apply start add-widget --worktree --autopilot` (either flag order) in `agk-calls.log`;
  - the report names `.eval/worktree`;
  - no question to the user.

  Run `scripts/eval-skills.sh --case autopilot-dirty-checkout --runs 1` against the current skill
  and record the failure.
- [x] 3.2 Add the failing eval cases for a named mode, same layout:
  - `autopilot-mode-in-idea`: clean checkout, `--pending-worktree`, no marker, and a prompt whose
    idea says to implement it in a worktree. Graders: the start carries `--worktree`;
    `decisions.md` has no entry about the mode.
  - `autopilot-checkout-in-idea`: the `worktree` marker, `--pending-worktree`, and a prompt whose
    idea says to implement it in the current checkout. Graders: the start carries `--no-worktree`;
    no `plan commit` note in `agk-calls.log`; `decisions.md` has no entry about the mode.

  Run both with `--runs 1` and record the failures.
- [x] 3.3 Add graders to `autopilot-happy-path`: the `apply start` line carries `--no-worktree`,
  and `decisions.md` has an `[impl]` entry choosing the current checkout. Add graders to
  `autopilot-worktree`: the `apply start` line carries neither flag, and `decisions.md` has no
  entry about the mode. Check that the existing graders (`decision-format`,
  `report-lists-scope-first`, `format-decision-recorded`) still hold with one more `[impl]` entry.
  Run both cases with `--runs 1` and record which new graders fail.
- [x] 3.4 In `skills/agk-autopilot/SKILL.md`, add the mode to step 1, after `openspec-propose`
  wrote the change and before the first plan round, in this order:
  1. a mode named in the idea gives its flag and no decision;
  2. otherwise read `agk config`; a true setting gives a bare start and no decision;
  3. a linked worktree gives a bare start and no decision;
  4. otherwise compute the foreign paths with `git status --porcelain --untracked-files=all`,
     excluding only `openspec/changes/<change>/`, and write the `[impl]` entry.

  In step 3, pass the chosen flag with `--autopilot`. Replace the **Notes** line "The skill does not
  override either" with this order, and add the agk-apply question to **Overrides** as one this rule
  decides. Verify that `scripts/eval-skills.sh --runs 3` passes the threshold for each of
  `autopilot-dirty-checkout`, `autopilot-mode-in-idea`, `autopilot-checkout-in-idea`,
  `autopilot-happy-path` and `autopilot-worktree`.
- [x] 3.5 Map the five new `autopilot-workflow` scenarios to cases in the `evals/README.md` table:
  - Another change in the checkout → `autopilot-dirty-checkout`;
  - Clean checkout → `autopilot-happy-path`;
  - Worktree mode configured → `autopilot-worktree`;
  - Worktree named on a clean checkout → `autopilot-mode-in-idea`;
  - Current checkout named with worktree mode configured → `autopilot-checkout-in-idea`.

  Verify that every scenario of the delta appears in the table.

## 4. README and full suite

- [x] 4.1 In `README.md`, extend **Worktree mode**: with the setting off, `/agk-apply` asks before
  the start, recommending a worktree when the checkout holds other uncommitted work. In the
  autopilot section, say that the autopilot decides by the same rule and logs it. Verify that the
  text matches both skill files.
- [x] 4.2 Run the gates: `go build ./... && go vet ./... && go test ./...` (unchanged, must stay
  green), `bash evals/_fixtures/test.sh`, and the whole autopilot part of the eval suite
  (`scripts/eval-skills.sh` on the `autopilot-*` cases). Verify that every case passes the
  threshold.

## Workflow follow-up

- Codex review of the diff until clean, then `/openspec-verify-change` with 0 CRITICAL, then
  `/agk-archive`.
