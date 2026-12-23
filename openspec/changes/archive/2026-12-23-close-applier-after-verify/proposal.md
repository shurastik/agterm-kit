# Proposal

## Why

After a successful verify the applier companion has nothing left to do, but it stays open until
`/agk-archive`: `agk-autopilot` leaves it open on purpose, and `agk-apply` only says "close once the
work is accepted" without naming verify. The user does not use the applier after verify, so an idle
session clutters the sidebar and, under `caffeinate -i`, keeps the Mac awake. The main session runs
verify, so it knows when to close the applier.

## What Changes

- `agk-apply`: the main session closes the applier, without asking, once verify passed (0 CRITICAL),
  nothing is left to send to the applier and the last code review still covers the code. It no
  longer closes it on the review approve alone, because a verify CRITICAL still needs the applier.
- `agk-autopilot`: a finished run closes the applier together with the reviewers. A stopped run
  still closes nothing.
- `agk-archive` is unchanged: its closes are idempotent and cover a companion that is still open.
- Evals, `evals/README.md`, `README.md` and `AGENTS.md` follow the new behavior.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-worker`: adds when the session that drives the applier closes it.
- `autopilot-workflow`: adds that a finished run closes the applier and the reviewers.

## Impact

- `skills/agk-apply/SKILL.md`, `skills/agk-autopilot/SKILL.md`.
- `evals/cases/autopilot-happy-path/graders/`, `evals/cases/autopilot-verify-critical/graders/`,
  `evals/_fixtures/test.sh`, `evals/README.md`.
- `README.md`, `AGENTS.md`.
- No Go code, flag or config key changes: `agk apply close` already does what is needed.
