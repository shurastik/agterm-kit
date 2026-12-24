# Decisions

Decisions the model took in place of the user. Settled by the user before the run and not listed: wait for a weekly limit silently as well, ask the worker to continue about 3 minutes after the reset, at most 3 attempts, no inline or pi support, reviewer `claude:opus`, applier `claude:sonnet`.

## D1 [impl] Change name
- Open: the idea names no change.
- Decision: `wait-out-usage-limit`.
- Why: it says what agk does, and no active change has the name.

## D2 [impl] Where the applier runs
- Open: the idea names no mode; the checkout holds no foreign paths.
- Decision: run the applier in the current checkout.
- Why: there is no other work to keep apart.

## D3 [scope] Pause between attempts and what counts as one limit
- Open: the idea says "three attempts" without a distance or a scope.
- Decision: 10 minutes between lines; the count is per limit and starts again when a limit with a later reset stops the worker.
- Why: a long round can run into several 5-hour limits, and each is a normal pause.

## D4 [scope] Claude reviewer reports every failed turn
- Open: a claude reviewer has no hook for a turn that ends on an API error, so its status stays `active`.
- Decision: the new `StopFailure` hook sets `completed` for every API error, not only for a limit.
- Why: the limit needs the hook anyway, and without the status the wait would hang until its timeout.

## D5 [scope] Longer timeout after `limit`
- Open: with the default timeout a weekly limit would wake the main session about 150 times.
- Decision: the skills start the next wait with a timeout that ends 15 minutes after `resets_at`.
- Why: the wait returns early on any change, so a long timeout costs nothing.

## D6 [scope] No sidebar line for the wait
- Open: whether the companion's info line shows the reset time.
- Decision: no; `resets_at` in the JSON and a note on stderr carry it.
- Why: the line would have to be restored on every way out of the wait, for little gain.

## D7 [impl] What the eval case `autopilot-usage-limit` grades
- Open: the first run scored 0.50 although the agent waited again as asked. `names-archive` failed because the stand-in applier writes an empty function (`docs/backlog/eval-applier-writes-real-code.md`), and the model judge did not see the wait, because the harness cuts the middle out of a long trace.
- Decision: the case grades only its own scenario, with deterministic graders on the recorded `agk` calls and tool uses; no `names-archive`, no judge on the trace.
- Why: other cases cover the end of a run, and a grader that cannot see its evidence says nothing.
