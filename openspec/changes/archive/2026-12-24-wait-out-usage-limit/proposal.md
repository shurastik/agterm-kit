# Proposal

## Why

A worker on a subscription stops when its usage limit is reached, and agk misreads that stop:

- **codex** ends the turn with `■ You’ve hit your usage limit. … or try again at 7:28 PM.` and never
  continues by itself. `agk review wait` prints `needs-human` / `no-output`, as if the reviewer had
  asked a question. On 2026-12-24 this happened in five review sessions; one autopilot run stood
  still from 01:16 to 09:27 until the user typed "continue".
- **claude** usually continues by itself 1 to 1.5 minutes after the reset, but not when the reset is
  more than 24 hours away, and not after its wait was cancelled. For the applier, agk takes the limit
  for a failing endpoint and types the kickoff line into it on the retry schedule (5 useless retries
  on 2026-12-21). The schedule lasts about two hours, so a later reset ends in a false `api-error`.
  A claude reviewer has no hook for a failed turn at all: its status stays `active`.

## What Changes

- agk recognizes a usage limit: for a codex worker from the limit message at the end of the
  companion's screen, for a claude worker from the `StopFailure` hook, whose input carries the
  message with the reset time (checked against Claude Code 2.1.358, also with `--restricted`).
- `agk review wait` and `agk apply wait` wait until the reset, however far away it is (a weekly limit
  too). While they wait nothing is typed and the retry schedule of a claude applier does not run.
  A timeout prints `running` with `reason` `limit` and `resets_at`; the next wait carries on.
- Three minutes after the reset, a worker that did not continue by itself gets one typed line asking
  it to continue the round. The line does not make it start the round over.
- `needs-human` with `reason` `limit` is printed only when the message has no readable reset time, or
  when the worker is still stopped by the same limit after three such lines.
- A claude reviewer gets a `StopFailure` hook: its status becomes `completed` when a turn ends on an
  API error, so the wait sees the end of that turn.
- The `agk-apply`, `agk-review` and `agk-autopilot` skills treat `running` / `limit` as a pause that
  needs no user, and start the next wait with a timeout that reaches past `resets_at`.

Out of scope: inline workers outside agterm (their process has exited), pi and other Ollama workers
(no usage limit), codex messages about credits or spend caps without a usage limit.

## Capabilities

### New Capabilities

- `usage-limit`: how agk recognizes that a worker stopped on a usage limit, waits for the reset and
  gets the worker going again.

### Modified Capabilities

- `apply-worker`: the claude applier's turn state records a usage limit; the wait and the retry
  schedule leave such a failure to `usage-limit`.
- `review-companion`: a turn stopped by a usage limit is not `no-output`; the claude reviewer's hooks
  report a turn that ended on an API error.
- `autopilot-workflow`: `running` with `reason` `limit` is waited again without the user.

## Impact

- Code: new `internal/limit` (parsing), `internal/apply/turn.go`, `internal/apply/report.go`,
  `internal/cli/apply_hook.go`, `internal/cli/review_hook.go`, `internal/cli/apply_wait.go`,
  `internal/cli/apply.go`, `internal/cli/wait.go`, a new `internal/cli/limit.go` shared by both waits.
- Skills: `skills/agk-apply`, `skills/agk-review`, `skills/agk-autopilot`.
- Docs: `README.md`, the hook convention in `AGENTS.md`.
- No new dependency, flag or config key. Runs started by an older agk keep working: codex runs get
  the new behavior, claude runs keep the hooks they were started with.
