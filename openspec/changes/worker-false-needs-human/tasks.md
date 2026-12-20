# Tasks

## 1. Screen confirmation of a codex `idle`

- [ ] 1.1 In `internal/cli/worker.go`, add `codexWorkingMarkers` (`esc to interrupt`) next to `codexDialogMarkers`, and a shared screen-read helper that `settler` and a new `idleConfirmer` both use. `idleConfirmer` needs no evidence: it is confirmed when two reads one slice apart are identical and the last `dialogLines` lines carry no dialog or working marker, and also when the screen read fails. It is nil for every harness but codex. Verify with unit tests in `internal/cli/worker_test.go`: changing screen gives not confirmed, a still screen with `esc to interrupt` gives not confirmed, a still screen with a dialog gives not confirmed, a still clean screen gives confirmed on the second check, a read error gives confirmed. The existing settler tests stay green (`go test ./internal/cli/ -run Settl`).

## 2. Review wait: codex `idle` needs a confirmed screen

- [ ] 2.1 Write failing tests first in `internal/cli/review_wait_test.go` for the scenarios of the review-companion requirement "Codex reviewer idle confirmed by its screen": mid-turn idle with a changing screen then a valid `out/1.json` gives `completed`; idle with `esc to interrupt` on a still screen gives `running` at the timeout; a still clean screen gives `no-output` within about two slices; `completed` decides without a screen read; an unreadable screen gives `no-output`; a claude reviewer with `idle` gives `no-output` without a screen read; an invalid `out/1.json` with `idle` and a still clean screen gets a fix-up; an invalid `out/1.json` with `idle` and a changing screen gets no fix-up and completes once the file turns valid. Confirm that they fail (`go test ./internal/cli/ -run ReviewWait`).
- [ ] 2.2 Add an `idleConfirmed` input to `review.Decide`: `idle` counts as a turn end only when it is true. Update `internal/review/decide_test.go`. In `waitInteractive`/`waitStep`, for a codex reviewer with status `idle` and no valid output file (none or invalid), wait with `waitPolling` for `[active, completed, blocked]`, with `done` = a valid output file exists or `idleConfirmer` confirms; a confirmed `idle` with an invalid file then goes to the usual fix-up (the existing `invalid after the turn (idle)` case of `decide_test.go` keeps passing with `idleConfirmed` true). On `active`, reset the confirmer and go back to the normal step. Pass `idleConfirmed` true for claude. The 2.1 tests and every existing review test pass (`go test ./internal/review/ ./internal/cli/`).

## 3. Repeated review wait on an unchanged `needs-human`

- [ ] 3.1 Write failing tests in `internal/cli/review_wait_test.go` for the scenarios of "Repeated review wait on an unchanged needs-human": an unanswered question waits until the timeout and prints the same outcome; resumed (`active`) then a valid output gives `completed`; output written before the repeated wait gives `completed` at once; `blocked` while waiting gives `permission` at once; no record decides at once. Also: the first `needs-human` writes `rounds/<k>/needs-human.json` with `reason` and `status`. Confirm that they fail.
- [ ] 3.2 Implement the record and the repeated wait, following `internal/cli/apply_wait_again.go`: write the record where `waitInteractive` prints `needs-human`. At the start of a wait of round k with a record and no output file, wait with `waitPolling` for `[active, blocked]` (ignoring an `active` that is the recorded status, waiting for `blocked` to clear for a recorded `permission`), with `done` = output file exists, then decide as usual. The 3.1 tests and all review tests pass (`go test ./internal/cli/`).

## 4. Apply wait: codex `idle` needs a confirmed screen

- [ ] 4.1 Write failing tests in `internal/cli/apply_test.go` (next to the codex no-report cases) for "Codex applier idle confirmed by its screen": mid-turn idle with a changing screen then a valid `done` report gives `done`; a still clean screen gives `no-report` within about two slices; an unreadable screen gives `no-report`; a claude run without hooks and a pi run keep deciding from the status alone. Confirm that they fail.
- [ ] 4.2 In the non-hooked path of `ApplyWait` (`internal/cli/apply.go`), when the harness is codex, the status is `idle` and there is no report, wait with `waitPolling` for `[active, completed, blocked]`, with `done` = report exists or `idleConfirmer` confirms. Loop back on `active`. Only then call `apply.Decide`. Make sure that the repeated-wait path of `apply_wait_again.go` still holds. The 4.1 tests and all apply tests pass (`go test ./internal/cli/ ./internal/apply/`).

## 5. Report path in the applier rules

- [ ] 5.1 In `assets/applier-rules.md` ("The round report"), state that the report is `report.json` in the directory of the round prompt named by the latest kickoff line (`<run>/rounds/<k>/prompt.md` gives `<run>/rounds/<k>/report.json`), never another name, extension or round number. In `assets/applier-rules-pi.md`, tell pi to write the current round's report path into the notes file at the start of every round. Add assertions in `assets/assets_test.go` (or `internal/apply/prompt_test.go`) that `apply.Rules()` carries the rule and `apply.PiRules(notes)` carries the notes line. `go test ./assets/ ./internal/apply/ ./internal/cli/` passes, including the tests that compare the rules file to `apply.Rules()`.

## 6. Skills and docs

- [ ] 6.1 In `skills/agk-review/SKILL.md` (`no-output`) and `skills/agk-apply/SKILL.md` (`no-report`), add: before telling the user, check whether `<dir>/out/<round>.json` (review) or `<dir>/rounds/<round>/report.json` (apply) exists, and if it does, wait again at once. Also say that a repeated review wait now blocks until something changes. Verify by reading the diff. `scripts/eval-skills.sh` is not needed: no eval covers these skills.
- [ ] 6.2 Update `README.md`, the wait / `needs-human` section around line 189: a codex worker's `idle` is confirmed by its screen, and `agk review wait` records its `needs-human` and blocks on a repeat like `agk apply wait`. Verify by reading the diff.

## 7. Gates

- [ ] 7.1 `go build ./... && go vet ./... && go test ./...` all pass; `openspec validate worker-false-needs-human` is valid.
