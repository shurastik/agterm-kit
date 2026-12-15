# Proposal

## Why

A worker run on a local model goes on for hours, often overnight, while nobody touches the Mac. agk
holds no power assertion, so macOS idle-sleeps under the run: in the ctf pi applier run
`20261214-211940` the display turned off at 21:43, the Mac entered `Idle Sleep` at 21:44:18 and
then cycled between 15-minute sleeps and short dark wakes ending in `Dark Wake Thermal Emergency`
until morning. Ollama froze in the middle of a prompt, pi logged nine `Request timed out` errors,
and the round finished nothing in 9.5 hours. The overnight claude-on-Ollama run in games-tracker
on 2026-12-13 slept 22 times from 17:11 on. With `pmset` `sleep 1` (one minute of idle) any run
that outlives the user's attention is at risk, and every timing measured on such a night is wrong.

## What Changes

- A worker agk starts runs under macOS `caffeinate -i`: the interactive applier and reviewer in
  their agterm companions, and the headless applier turns and inline review turns outside agterm.
  The assertion prevents idle system sleep, on AC and on battery, for as long as the worker process
  lives and goes away with it; display sleep and forced sleeps (lid close, critically low battery)
  are not prevented.
- Where `/usr/bin/caffeinate` does not exist (not macOS), workers start as today, without a
  prefix and without an error.
- README says that workers keep the Mac from idle-sleeping while they run, and that an open
  companion keeps doing so until it is closed.

## Capabilities

### New Capabilities

- `worker-power`: how agk's workers interact with the host's power management; here, that a
  running worker keeps the Mac from idle-sleeping and releases it when it exits.

### Modified Capabilities

(none)

## Impact

- `internal/cli`: the companion command of every worker (`envCommand` and its callers in
  `apply.go`, `review.go`) gains the `caffeinate -i` prefix in front of `env`; the prefix comes from
  an injectable field of `Env`, so existing tests keep their exact command strings.
- `internal/harness`: the default `Runtime.Exec` runs the harness through `caffeinate -i` when it
  is available (headless applier turns, inline review turns).
- README.md: one paragraph on sleep.
- No new dependency, config key or flag; `caffeinate` ships with macOS.
