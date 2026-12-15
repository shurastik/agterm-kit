# Design

## Context

agk is a short-lived CLI: `agk apply start` and `agk review start` create an agterm companion
through `agtermctl session new --command <cmd>` and return; the companion's harness process is the
only thing that lives for the run. `<cmd>` is built by `Env.envCommand` (`internal/cli/review.go`):
shell-quoted words for the user's login shell, `env [-u VAR...] [forwarded VAR=...] [worker
VAR=...]` followed by the harness argv. Outside agterm the harness runs in the foreground through
`harness.Runtime.Exec`, whose real implementation is `harness.RunStreaming`
(`internal/harness/exec.go`): its own process group, SIGINT → SIGTERM → SIGKILL on cancel, and a
synchronous group kill after the run. Tests assert companion commands exactly (many start with
`"env "`) and drive drivers through fake `Exec` functions.

## Goals / Non-Goals

**Goals:**
- A running worker keeps the host from idle-sleeping, with nothing to clean up afterwards.
- No new long-lived agk process, daemon, pid file or config key.

**Non-Goals:**
- Preventing forced sleeps (lid close, critically low battery, thermal emergency) and keeping the
  display on. Idle sleep is prevented on battery too (D1).
- Keeping the main agent session or agterm itself awake; they are not agk's workers.
- Holding the assertion only while a turn is running (see D2).

## Decisions

### D1 Wrap the worker process in `caffeinate -i`, do not start a side process

`caffeinate -i <utility> <args>` runs the utility as its child, holds a
`PreventUserIdleSystemSleep` assertion while it runs and exits with its status. Putting it at the
head of the worker's own command ties the assertion to the worker's life by construction: closing
the companion, the harness exiting, a cancelled inline turn (the whole process group is signalled)
all end it. Alternatives: a background `caffeinate -i -w <pid>` started by agk (needs the worker's
pid, which agterm does not give, and leaves a stray process if agk dies between steps), or an IOKit
assertion from Go (cgo, and agk is not alive during the run). `-i` only, because the observed
failure is `Idle Sleep`. The `-i` assertion (`kIOPMAssertionTypePreventUserIdleSystemSleep`) holds
on battery as well; forced sleeps (lid close, critically low battery, thermal emergency) still
happen. `-s` alone would hold only on AC and let a laptop on battery idle-sleep under a running
worker, the very stall this change removes; `-d` (display) is not needed and would keep the screen
on all night.

Companion command: `'/usr/bin/caffeinate' '-i' env ... '<harness>' ...` (or without `env` when the
worker has no variables). `env` stays between caffeinate and the harness, so the environment rules
of the model-provider spec are untouched. Inline: the default `Runtime.Exec` becomes a wrapper that
calls `RunStreaming("/usr/bin/caffeinate", ["-i", name, args...], ...)`; `RunStreaming` already
puts the child in its own group and signals the group, which now holds caffeinate and the harness.

### D2 Lifetime of the assertion = lifetime of the worker process, not of a turn

An interactive worker stays alive between rounds, and the autopilot leaves the applier open until
`/agk-archive`. So a Mac with an open, idle companion does not idle-sleep until the companion is
closed. Holding the assertion only during a turn would need start/stop signals from every harness
(claude hooks, codex hooks, pi's extension) and a process to own the assertion between them; that
is a larger change for a smaller gain (an idle open companion costs a desktop little, and the
sidebar shows it). README says it, so a user who wants sleep closes the companion.

### D3 Fixed path, resolved once, injectable

agk uses `/usr/bin/caffeinate` only (not `PATH`), so a shim earlier on `PATH` cannot replace it and
the word needs no quoting surprises. `Env` gets one field, the caffeinate path or empty: the real
`Env` sets it when the file exists and is executable, tests leave it empty, so every existing exact
command assertion stays valid and new tests set it to check the prefix. The harness side does the
same check in `DefaultRuntime` (wrapped `Exec` only when the file exists); the drivers' own tests
keep their fake `Exec`.

## Risks / Trade-offs

- [An open idle companion keeps the Mac awake, also on battery] → intended (D1, D2); README tells
  the user so and to close companions they no longer need; `agk-archive` and the autopilot close
  what they own.
- [agterm or a harness inspects the companion's foreground process name] → caffeinate is only the
  parent; the harness is still the foreground job of the companion's terminal. The manual check
  (task 3) confirms the agent status glyph and the hooks still work for claude, codex and pi.
- [`caffeinate` ignores SIGINT differently from the harness] → the inline path signals the whole
  group, so the harness gets SIGINT itself as before; caffeinate exits when its child does.
- [Thermal sleeps] → `Dark Wake Thermal Emergency` in the logs is a consequence of working through
  dark wakes; with no idle sleep there are no dark wakes. A real thermal emergency still sleeps the
  Mac; nothing to do about that.
