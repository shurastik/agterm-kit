# Decisions

These are the decisions the model took in place of the user during the autopilot run of this change.

## D1 [scope] Which sleep the workers prevent
- Open: the idea asks for "a power assertion (`caffeinate -i -w <pid>` or an equivalent)" without saying which kinds of sleep; `caffeinate` can also hold system sleep on AC (`-s`) and display sleep (`-d`).
- Decision: idle system sleep only (`caffeinate -i`), on AC and on battery alike; the display still sleeps, and forced sleeps (lid close, critically low battery, thermal emergency) still happen.
- Why: the observed failure is `Idle Sleep` (ctf run 20261214-211940, games-tracker 2026-12-13); keeping the display on all night is waste. `-s` (system sleep on AC only) would leave a laptop on battery free to idle-sleep under a running worker, which is the stall this change removes; a run on battery costs battery, which README says.

## D2 [scope] How long the assertion lasts
- Open: the idea says "for as long as the applier/reviewer run lives"; a worker companion lives between rounds and the applier stays open until `/agk-archive`.
- Decision: the assertion lives exactly as long as the worker process (the companion, or the inline turn), not only while a turn runs.
- Why: per-turn holding needs start/stop signals from every harness and a process owning the assertion between them; the lifetime of the worker process gets it with no new moving parts. README tells users to close companions they no longer need.

## D3 [scope] No opt-out key
- Open: whether users get a config key to turn the behavior off.
- Decision: no config key or flag in this change.
- Why: there is no known case where a running worker should let the Mac idle-sleep; a key can be added later if one appears.

## D4 [impl] How agk finds caffeinate
- Open: `PATH` lookup or a fixed path, and what happens without it.
- Decision: `/usr/bin/caffeinate` only; when it is missing or not executable, workers start unchanged, silently.
- Why: a fixed system path cannot be shadowed by a shim on `PATH`; agk builds on non-macOS hosts for inline runs, where there is nothing to prevent.

## D5 [impl] Where the applier runs
- Open: the main checkout has one foreign path, `BACKLOG.md` (modified, not part of this change).
- Decision: run the applier in a worktree.
- Why: the autopilot rule picks a worktree when the checkout holds work that is not this change's.
