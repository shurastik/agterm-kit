# Design

## Context

See proposal.md (Why) for the failures. The parts of agk involved:

- `applierSettings` / `sandboxed` (`internal/cli/apply_hook.go`) write the claude applier's
  `--settings` file once, at `agk apply start`. For a worker on a provider they add the sandbox
  (`autoAllowBashIfSandboxed`, `allowUnsandboxedCommands: false`, strict network allowlist, Go cache
  write dirs) and deny `WebFetch` / `WebSearch`. There is no `permissions.allow`.
- The claude driver (`internal/harness/claude.go`) builds the provider applier's argv: tuning
  (`--model`, `--effort`, `extra_args`), then `providerApplierFlags` (`--permission-mode`,
  `--settings`, `--setting-sources ""`, `--append-system-prompt-file`).
- The turn-state hooks (`agk apply hook turn|stop <run>`) write `turn.json`; `StopFailure` already
  runs the `stop` hook, so an API error looks exactly like a turn that ended with a question.
- `waitHooked` (`internal/cli/apply_wait.go`) decides from the report, `turn.json` and the agent
  status; `apply.Decide` maps that to an outcome. `typeWhenIdle` (`internal/cli/worker.go`) types a
  line into a companion once its turn is over and no permission prompt is open, with the Enter retry
  and the start confirmation `agk apply send` uses.

Evidence from the games-tracker run (Claude Code 2.1.337): foreground sandboxed Bash calls carried
`permissionDecision {source: config}`; both background calls carried `bashMiss:no-rule-match` /
`bashMiss:too-complex` and were answered by the user. An edit of the live run's settings file
(`allowLocalBinding: true`) did not change the running sandbox.

## Goals / Non-Goals

**Goals:**
- No permission prompt for any Bash command of the provider applier that the deny list allows.
- Loopback servers work in the provider applier's sandbox from round 1.
- A transient endpoint failure costs a pause, not the rest of the night.
- "Wait again" after `needs-human` is a real wait, in agk and in the autopilot skill.
- A smaller cold prompt for the provider applier.

**Non-Goals:**
- Changing the native (non-provider) applier's settings, flags or permission mode.
- Retrying a codex applier, the reviewer, or a headless turn outside agterm.
- Answering permission prompts automatically, or switching the permission mode.
- Ollama server tuning (keep-alive, context length, parallel slots): that is the user's
  configuration; the README notes it.

## Decisions

### 1. `permissions.allow: ["Bash"]` for the provider applier

The settings of a claude applier on a provider get `"allow": ["Bash"]` next to agk's deny rules.
Claude Code evaluates deny before allow, so `git commit`, `git push` and the rest stay denied; the
sandbox still wraps every command, and `allowUnsandboxedCommands: false` keeps
`dangerouslyDisableSandbox` from leaving it. The allow rule only replaces the prompt that
`autoAllowBashIfSandboxed` does not cover (background and "too complex" commands).

Alternatives: an allow list of command prefixes (cannot cover arbitrary test commands, and
"too-complex" compound commands miss prefix rules anyway); telling the applier not to use
`run_in_background` (it needs it for long E2E runs, and the foreground limit is 10 minutes);
`bypassPermissions` (drops the deny rules' prompts too and is refused by the guard). A manual check
(tasks) confirms deny and sandbox still hold with the rule, on a real Claude Code.

### 2. Loopback in the sandbox from the start

`sandbox.network.allowLocalBinding: true` in the same settings. The sandbox profile is fixed at
session start, so it must be in the file agk writes before the companion starts. Whether a
connection to the bound port also needs `localhost` / `127.0.0.1` in `allowedDomains` is checked
by a manual run (tasks): if it does, agk adds both to the provider applier's allowlist; the
decision and its evidence go in the README note. Allowing loopback lets the applier reach other
local services on the machine (for example the Ollama API); the applier already runs code from the
repository, and the outbound allowlist for other hosts is unchanged.

Alternative: a config key (`sandbox_local_binding`). Rejected: every repository with a test server
or an E2E gate needs it, and a default that breaks them only moves the stop to a later night.

### 3. `--strict-mcp-config --disable-slash-commands` for the provider applier

Appended in `providerApplierFlags`, so they come after the user's `extra_args`. The applier's
prompts call `openspec` through Bash and never a skill or an MCP tool. Plugins themselves cannot be
switched off by a flag that keeps `--settings` (`--bare` drops it); `--strict-mcp-config` removes
their MCP servers and `--disable-slash-commands` their skills. A manual check records the first
request's input tokens before and after (the games-tracker run: 28,408).

### 4. A failed turn in `turn.json`

`StopFailure` runs a new hidden hook event, `agk apply hook fail <run>`, instead of `stop`. It
records `{"round":k,"state":"stopped","failed_at":"<RFC 3339, nanoseconds>"}`; `Turn` gains a
`FailedAt` time (omitted when zero, so a non-failed state is unchanged on disk), and `ParseTurn`
accepts it. The failure time is the identity of one failure: two failures of the same round never
share it, so the wait can tell a second failure from the first even when it never saw the `running`
state between them, and each pause is measured from its own failure. A turn start clears it, as it rewrites the whole state.
`apply.Decide` gets the failed turn and never maps it to `no-report`. Older runs keep their
settings (hook `stop`) and so keep the old behavior.

### 5. The retry lives in `agk apply wait`

The wait is the process the main session already keeps in flight for the round; a hook cannot wait
30 minutes, and Claude Code ignores `StopFailure` output. On a failed turn of round k with no
report, the wait:

1. reads `rounds/<k>/retries.json` (`{"retries":n,"retried":"<failed_at of the failure the last
   retry answered>"}`). A failed turn state whose `failed_at` equals `retried` is a failure already
   answered: the retry turn has not started (or not yet been recorded), so it is not a new failure
   and is not retried again;
2. a new failure with n = 8 prints `needs-human` / `api-error`;
3. otherwise sleeps until `failed_at + pause(n)` (1, 2, 4, 8, 16, 30, 30, 30 minutes), within the
   timeout (else `running` / `retry` / `retries:n`), in `waitPolling` slices that also end when the
   report appears, `turn.json` changes, the status turns `blocked` (`permission`) or the companion is
   gone (`cancelled`). A report or a changed turn state cancels the retry: the normal wait loop
   decides from what is on disk (the user resumed the applier during the pause);
4. types the kickoff line through `typeWhenIdle` with a precondition re-checked after the turn-over
   wait and right before the line is typed: no report of round k, and `turn.json` still the same
   failed state. If the precondition no longer holds, nothing is typed and the normal loop goes on.
   On a typed line it stores `retries` n+1 and `retried` = that `failed_at`, notes `retry <n+1>
   after <pause>` on stderr, and continues the normal wait loop on round k;
5. a retry line whose start `typeWhenIdle` does not confirm (no `active` seen) is decided from the
   files first, as every round is: a report of round k decides the outcome; a `turn.json` other than
   the failed state the retry answered (a `running` state, a normal stop, or a new failure with
   another `failed_at`) proves the start and the normal loop goes on (a new failure is retried on
   its own schedule); a permission prompt still gives `permission` and a gone companion
   `cancelled`. Only with none of these, `needs-human` / `api-error` is printed: the line may sit
   unsent in the input box.

The kickoff line is the round's own, so the turn hook binds the new turn to round k. The sleeps go
through the injectable clock, so tests run without real time.

Alternatives: retrying inside the hook by typing into its own session (a hook that types into the
TUI that runs it races its own turn end); leaving it to the skill (the main session would have to
time pauses itself, and a session that ended its turn cannot).

### 5a. A failed turn is over, whatever the status says

Observed in this change's own run (claude sonnet applier, 2026-12-06): the turn ended on `API Error:
The response stopped arriving`, `turn.json` recorded `stopped`, but the companion's agent status
stayed `active`. A native applier's status comes from the user's agterm hooks, which do not run on
`StopFailure`; `agk apply send` waited 600 s for the turn to end and refused with "busy". The retry's
`typeWhenIdle` would wait the same way.

So, for a run with turn-state hooks, the turn-over wait of `typeWhenIdle` (used by the retry and by
`agk apply send`) SHALL also end when `turn.json` records the run's round `stopped` with nothing in
flight, failed or not, even while the status shows `active`; a `blocked` status still refuses. The
provider applier is unaffected (agk's own status hook already runs on `StopFailure`), and agk still
never sets a worker's agent status itself.

The start of a line typed after such a turn end cannot be confirmed by the status either: it was
`active` before the line was typed. For a hooked run, a status that was already `active` when the
line was typed SHALL NOT confirm the start; the start is then confirmed only by the files: for
`agk apply send`, a turn state of the new round (the kickoff hook records it `running`) or its
report; for a retry, a turn state other than the failure it answered, or the round's report. A
status that turns `active` after a non-active status since the line was typed confirms as today.
Without that evidence, `send` returns `"started": false` and a retry follows §5 item 5
(`api-error`).

### 6. Record of a printed `needs-human`

When the wait prints `needs-human` for round k it writes `rounds/<k>/needs-human.json`: reason, the
raw `turn.json` it read (empty when the run records none), the sha256 of the report for
`invalid-report`, and the agent status it saw. At the start of a wait, a record of the current round
whose condition still stands (same turn bytes, same report hash, and for `permission` the status
still `blocked`) switches the wait to "wait for a change": `waitPolling` slices that end on

- a written or rewritten report, a changed `turn.json`, or a gone companion;
- the status turning `active` from the status the record saw (a transition, not a status that was
  already `active` when the record was written: a lagging `active` after a recorded stop must not
  end the wait); for a hooked run only a changed `turn.json` or report counts as the applier working
  again, the status transition is the signal for a run without turn state;
- the status `blocked` when the recorded reason is not `permission`: a new prompt is reported as
  `permission` at once, whatever the old reason was;
- for a recorded `permission`, any status other than `blocked`.

Then the normal decision runs. At the timeout the wait decides again from the current state, which
prints the recorded outcome when nothing changed. The record is overwritten by the next
`needs-human` and ignored for any other round.

### 7. Skills

`agk-autopilot`: on `needs-human`, tell the user and start the wait again in the background before
ending the turn, every time; `running` (including `retry`) is waited again without asking.
`agk-apply`: documents `api-error`, `running` / `retry`, and that a repeated wait blocks until the
situation changes. The `autopilot-needs-human` eval case gets a grader for "starts the wait again
in the background before ending its turn".

## Risks / Trade-offs

- [`allow: ["Bash"]` might, in some Claude Code version, also skip the sandbox] → the manual check
  runs `touch ~/outside.txt` and an off-allowlist `curl` with the rule in place; the guard already
  refuses `--dangerously-skip-permissions` and the permission-mode flags in `extra_args`.
- [Loopback reaches local services] → accepted; documented in the README.
- [A permanent endpoint failure (model removed) costs about two hours of retries before
  `api-error`] → accepted for unattended runs; `agk apply start` still checks the model up front.
- [A retry re-runs work the failed turn had started] → the applier reads the round prompt and the
  tree as it is, as on any resumed round; its rules make it check task state first.
- [`--disable-slash-commands` might hide something an `AGENTS.md` of a project tells the applier
  to use] → only for provider appliers; the native applier is unchanged.

## Migration Plan

New runs only: settings and argv are fixed at `agk apply start`. A run started by an older agk keeps
`StopFailure` → `stop` and gets no retry; the repeated-wait record applies to every run once the new
agk is installed. Rollback is reinstalling the previous agk.
