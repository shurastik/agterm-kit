# usage-limit Specification

## Purpose

Keeps an interactive worker that ran into its subscription's usage limit from being mistaken for one that asks a question or has a failing endpoint: agk waits until the limit resets and gets the worker to continue the round.

## Requirements

### Requirement: Usage limit recognized
Inside agterm, `agk review wait` and `agk apply wait` SHALL recognize that the current round's turn was stopped by a usage limit:
- **codex worker:** when its turn is over by an `idle` status confirmed by its screen, or for a reviewer by a settled screen while its status is still `active`, there is no valid output file (reviewer) or no report (applier), and the last message on the screen is codex's usage limit message (a paragraph that starts with `■` and says that the usage limit was hit). A limit message followed by later output or a later submitted line SHALL NOT count;
- **claude worker:** when its hook recorded that the turn ended on a usage limit and no turn has started since.

An API error that is not a usage limit (for example a rejected request or an overloaded server without a usage limit message) SHALL NOT count. The text of a limit message SHALL NOT be printed or stored; only the reset time is kept.

#### Scenario: Codex reviewer hits the limit
- **GIVEN** a codex reviewer with status `idle`, no `out/6.json`, and a still screen whose last message is `■ You’ve hit your usage limit. Upgrade to Pro (…), visit … to purchase more credits or try again at 7:28 PM.`, wrapped over two lines, above the input box and the status footer
- **WHEN** `agk review wait D` looks at round 6
- **THEN** it does not print `no-output` and waits for the reset at 19:28 local time

#### Scenario: Codex applier hits the limit
- **GIVEN** a codex applier with status `idle`, no `report.json`, and the limit message as the last message on a still screen
- **WHEN** `agk apply wait D` looks at the round
- **THEN** it does not print `no-report` and waits for the reset

#### Scenario: Old limit message further up
- **GIVEN** a codex reviewer that hit the limit, continued, and ended its turn with a question, with the old limit message still visible above its answer
- **WHEN** `agk review wait D` looks at the round
- **THEN** it prints `needs-human` with `reason` `no-output`

#### Scenario: Message quoted by the worker
- **GIVEN** a codex reviewer whose last answer quotes the limit message inside its own text
- **WHEN** `agk review wait D` looks at the round
- **THEN** it does not take it for a usage limit

#### Scenario: Limit with an invalid output file
- **GIVEN** a codex reviewer stopped by the limit with a half written, invalid output file
- **WHEN** `agk review wait D` looks at the round
- **THEN** it types no fix-up and waits for the reset

#### Scenario: Limit with an invalid output file before the status turns idle
- **GIVEN** a codex reviewer stopped by the limit with an invalid output file, whose status is still `active` and whose screen does not change
- **WHEN** `agk review wait D` sees the settled screen
- **THEN** it types no fix-up, spends no fix-up attempt and waits for the reset

#### Scenario: Limit after the last fix-up
- **GIVEN** a codex or claude reviewer that got both fix-ups, still has an invalid output file and is stopped by the limit
- **WHEN** `agk review wait D` looks at the round
- **THEN** it writes no `result.json` and waits for the reset

#### Scenario: Claude reviewer stopped before active was seen
- **GIVEN** `agk review send D` started round 2 of a claude reviewer whose turn ended on the limit so fast that no `active` status was observed
- **WHEN** `agk review wait D` runs
- **THEN** it recognizes the limit and prints `running` with `reason` `limit` at its timeout, not a plain `running`

#### Scenario: Claude worker hits the limit
- **GIVEN** a claude applier or reviewer whose turn ended with `You've hit your 5-hour limit · resets 8:40pm (Europe/Riga)`
- **WHEN** the matching wait looks at the round
- **THEN** it waits for the reset at 20:40 in that time zone

#### Scenario: Other API error
- **GIVEN** a claude applier whose turn ended with `API Error: Request rejected (429)` and no usage limit message
- **WHEN** `agk apply wait D` sees it
- **THEN** the turn is retried on the usual schedule

### Requirement: Reset time of a usage limit
agk SHALL read the reset time from the limit message: a time of day alone, or one with a date (with or without a year). It SHALL be read in the time zone the message names, else in the host's. A time of day alone SHALL mean its first occurrence after the turn was stopped; an occurrence up to 30 minutes before that SHALL count as a reset that has just passed. For a codex worker, whose screen may be read long after the stop, that occurrence SHALL be counted from the start of the round, or from the latest limit agk saw or line it typed because of a limit in the round, whichever is later. A reset time once read SHALL be kept for the round: the same message read again SHALL give the same reset, however late it is read. A date without a year SHALL mean its next occurrence.

#### Scenario: Codex message read after the reset
- **GIVEN** a codex reviewer whose round started at 18:26, stopped with `try again at 7:28 PM`, and no wait was running
- **WHEN** `agk review wait D` starts at 21:00 the same day
- **THEN** the reset counts as passed at 19:28, and the worker is asked to continue without waiting for the next day

#### Scenario: Same codex message after a late line
- **GIVEN** a codex reviewer whose limit reset at 19:28, and a line typed at 21:00 that never started, so that the same message is still the last one on the screen
- **WHEN** the wait reads the screen again
- **THEN** the reset is still 19:28 of the same day, the next line is typed at 21:10, and after the third line without effect the wait prints `needs-human` with `reason` `limit`

#### Scenario: Codex weekly limit
- **GIVEN** a codex limit message ending in `try again at Dec 27th, 2026 2:13 AM.`
- **WHEN** a wait reads it on 2026-12-24
- **THEN** the reset is 2026-12-27 02:13 local time

#### Scenario: Claude reset on another day
- **GIVEN** claude limit messages ending in `resets Dec 27 at 6:54pm (Europe/Riga)` and `resets Jan 1, 2027 at 9pm (Europe/Riga)`
- **WHEN** the hook reads them on 2026-12-24
- **THEN** the resets are 2026-12-27 18:54 and 2027-01-01 21:00 in Europe/Riga

### Requirement: Wait for the reset
While a usage limit holds, both waits SHALL keep waiting without typing anything, however far away the reset is, a weekly limit included. They SHALL follow the round as usual as soon as a report or a valid output file appears or the worker starts working again, whether by itself or because the user typed into the companion, also before the reset. A permission prompt SHALL give `needs-human` with `reason` `permission` and a companion that is gone SHALL give `cancelled`. When the timeout passes, the wait SHALL print `running` with `reason` `limit` and `resets_at` (the reset time, RFC 3339 with the offset) and exit 0. A later wait SHALL carry on from the same reset time. When it starts to wait for a reset, a wait SHALL say so on stderr with the reset time.

#### Scenario: Timeout before the reset
- **GIVEN** a reviewer of round 6 stopped by a limit that resets at 19:28
- **WHEN** `agk review wait D --timeout 60` runs at 18:30
- **THEN** it types nothing and prints `{"status":"running","round":6,"reason":"limit","resets_at":"2026-12-24T19:28:00+02:00"}`

#### Scenario: Weekly limit
- **GIVEN** an applier stopped by a limit that resets in three days
- **WHEN** `agk apply wait D` runs with the default timeout
- **THEN** it prints `running` with `reason` `limit` and the reset time, not `needs-human`

#### Scenario: Claude continues by itself
- **GIVEN** a claude applier stopped by a limit
- **WHEN** Claude Code continues the task one minute after the reset and the applier writes a valid `done` report
- **THEN** agk types nothing and the wait prints `status` `done`

#### Scenario: Limit lifted early
- **GIVEN** a codex reviewer stopped by a weekly limit, and the user types "continue" into it two days before the stated reset
- **WHEN** its status turns `active` and it then writes a valid output file
- **THEN** the wait in flight prints `completed`

### Requirement: Worker asked to continue after the reset
When 3 minutes have passed since the reset and the worker has not started working again, the wait SHALL type one line into the companion, followed by Enter, that says that the usage limit has reset and asks to continue the round where it stopped, with the round number and the path of the round's prompt. The line SHALL be typed only when the turn is over, no permission prompt is open and the limit still holds. It SHALL NOT be the round's kickoff line. After it the wait SHALL follow the round as usual. The number of such lines and the time of the last one SHALL be kept in the round's directory, so later waits carry on from them. Every typed line SHALL be noted on stderr with its number.

When the worker is still stopped after the line (it did not start, or the same limit stopped it again), the next line SHALL be typed 10 minutes after the last one, at most 3 lines for one limit. A limit that stopped the worker again with a reset time later than the last line SHALL count as a new limit with 3 lines of its own.

#### Scenario: Codex reviewer continued
- **GIVEN** a codex reviewer of round 6 stopped by a limit that reset at 19:28, still `idle`
- **WHEN** the wait in flight reaches 19:31
- **THEN** the companion receives one line that names round 6 and `D/rounds/6/prompt.md`, stderr notes it, and once the reviewer writes a valid `out/6.json` the wait prints `completed`

#### Scenario: No wait at the reset
- **GIVEN** a limit that reset two hours ago while no wait was running, and a worker that is still stopped
- **WHEN** a wait of the round starts
- **THEN** the line is typed as soon as the wait has recognized the limit

#### Scenario: Next limit in the same round
- **GIVEN** an applier that was asked to continue once, worked for four hours and was stopped by a new limit
- **WHEN** the wait sees the new limit
- **THEN** it waits for the new reset and may type up to 3 lines again

#### Scenario: Worker started in the last moment
- **GIVEN** a claude applier that starts working again right before the line would be typed
- **WHEN** the wait checks the round once more
- **THEN** nothing is typed

### Requirement: Limit that needs the user
A wait SHALL print `needs-human` with `reason` `limit` when the limit message carries no readable reset time, or when the worker is still stopped by the same limit 10 minutes after the third line. It SHALL include `resets_at` when a reset time is known. It SHALL be recorded and repeated like every other `needs-human`.

#### Scenario: No reset time
- **GIVEN** a codex limit message that ends in `or try again later.`
- **WHEN** the wait recognizes it
- **THEN** it prints `{"status":"needs-human","round":1,"reason":"limit"}` and types nothing

#### Scenario: Three lines without effect
- **GIVEN** a worker that was asked to continue three times and is still stopped by the same limit
- **WHEN** 10 minutes have passed since the third line
- **THEN** the wait prints `needs-human` with `reason` `limit` and types nothing more

#### Scenario: Wait again after needs-human
- **GIVEN** a wait printed `needs-human` with `reason` `limit` and nothing changed since
- **WHEN** the same wait runs again
- **THEN** it does not return at once; it waits until the worker works again, a prompt opens, the companion is gone or the timeout passes

#### Scenario: Wait again with an invalid output file
- **GIVEN** `agk review wait D` printed `needs-human` with `reason` `limit` while an invalid output file was on disk, and nothing changed since
- **WHEN** `agk review wait D --timeout 60` runs
- **THEN** it prints the same outcome only after 60 seconds
