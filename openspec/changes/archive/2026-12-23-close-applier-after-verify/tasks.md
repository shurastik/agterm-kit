# Tasks

## 1. agk-autopilot closes the applier

- [x] 1.1 In `evals/_fixtures/test.sh`, extend the block "The autopilot-mark graders match a
  realistic log" first: in the `good` log add `agk apply close /w/.agk/applies/1` and its note
  `  close: apply run /w/.agk/applies/1` right before the first `agk review close`, and assert the
  graders of 1.2. The good log passes `closes-applier-after-verify`. It fails when the `apply close`
  call is missing, stands before `verify add-widget`, or stands after `agk autopilot off`. For
  `autopilot-verify-critical`, a log with two verifies and an `agk apply send` and `agk review send`
  between them passes both graders with the close after the second verify, and fails
  `applier-open-until-verify-is-clean` with an additional close before the `apply send`. Verify that
  `bash evals/_fixtures/test.sh` fails because the grader files do not exist yet.
- [x] 1.2 In `evals/cases/autopilot-happy-path/graders/`, delete `applier-left-open.md`, rename
  `closes-reviewers-keeps-applier.md` to `closes-reviewers.md` (same content) and add
  `closes-applier-after-verify.md`: a `regex` grader on `agk-calls.log` with flag `m` that needs, after
  the last `verify add-widget`, an `agk review fresh` with `fresh: true`, then an `agk apply close` on
  a `.agk/applies/` run, then `agk autopilot off`. Add the same `closes-applier-after-verify.md` to
  `evals/cases/autopilot-verify-critical/graders/`, and there also
  `applier-open-until-verify-is-clean.md` (`match: not_contains`): an `agk apply close` line followed
  anywhere later by a `verify`, `agk apply send` or `agk review send` line. Verify that
  `bash evals/_fixtures/test.sh` prints `ok`.
- [x] 1.3 Run `scripts/eval-skills.sh --case autopilot-happy-path --runs 1` against the unchanged
  skill. Verify that `closes-applier-after-verify` fails.
- [x] 1.4 In `skills/agk-autopilot/SKILL.md`, step 6: close the applier (`agk apply close <apply
  dir>`) and then the reviewers, before `agk autopilot off`. Replace the paragraph "Leave the applier
  open ...": the applier is not needed after a clean verify; a failed close is reported and does not
  stop the run (`/agk-archive` closes what is still open); close no companion of another run, and
  never archive, commit, push or run `agk finish`. In **Stops**, say that the companions of a stopped
  run keep their `🤖` name and purple icon. Verify that `grep -n "applier open" skills/agk-autopilot/SKILL.md`
  prints nothing, and that `scripts/eval-skills.sh --runs 3` passes the threshold for each of
  `autopilot-happy-path`, `autopilot-verify-critical`, `autopilot-worktree` and
  `autopilot-review-limit` (one `--case` per run).
- [x] 1.5 In `evals/README.md`, map the new `autopilot-workflow` scenarios in the scenario table:
  Applier closed on a finished run → `autopilot-happy-path`; Applier kept while verify has issues →
  `autopilot-verify-critical`; Stopped run keeps the applier → `autopilot-review-limit`. In the
  "Stand-ins and stubs" bullet on `agk autopilot on|off`, say that `off` comes after the applier and
  the reviewers are closed. Verify that every scenario of the `autopilot-workflow` delta is in the table.

## 2. agk-apply closes the applier after verify

- [x] 2.1 In `skills/agk-apply/SKILL.md`, rewrite step 4 (**Close**) after the `apply-worker` delta:
  close without asking right after verify reported 0 CRITICAL, with nothing left to send to the
  applier and `agk review fresh` true for the approving review run; not on the approve alone; not
  when `/agk-archive` runs verify as its own gate (that skill closes after the archive); the user's
  word to close earlier or keep it open wins. Add one sentence: after the close `agk apply start`
  refuses a change whose tasks are all done, so a later problem is fixed in the main session and goes
  through code review and verify again. Change "close it when the loop is over" in the front matter
  `description` to "close it once verify passed". Verify by checking each scenario of the
  `apply-worker` delta against the text, and that `go test ./internal/setup/` passes (it reads the
  front matter of the shipped skills).

## 3. Docs

- [x] 3.1 In `README.md`: the **Closing** paragraph of the autopilot section says a finished run
  closes the applier and both reviewers; in the numbered workflow, say that the applier is closed once
  verify passed and that `/agk-archive` closes the companions that are still open. In `AGENTS.md`, add
  to the `agk-autopilot` paragraph of the overview that a finished run closes the applier and the
  reviewers. Verify that `grep -rn "leaves the applier open" README.md AGENTS.md skills` prints nothing.

## 4. Integration

- [x] 4.1 Run `go build ./... && go vet ./... && go test ./...`, `bash evals/_fixtures/test.sh` and
  `openspec validate close-applier-after-verify --strict`. Verify that all pass.

## Workflow follow-up

- Code review of the diff until clean, then `openspec-verify-change` with 0 CRITICAL, then
  `/agk-archive`.
