# Decisions

These are the decisions the model took in place of the user during the unattended (autopilot) run of
this change.

## D1 [impl] Change name
- Open: the idea names no change name.
- Decision: `ollama-applier-overnight`.
- Why: it names the goal (an Ollama applier that survives an unattended night) and no active change
  uses it.

## D2 [scope] Loopback binding always on, no config key
- Open: the idea leaves open whether `allowLocalBinding` is a default or a new config key.
- Decision: always on for a claude applier on a provider; no key.
- Why: every repository with a test server or E2E gate needs it, and an off default only moves the
  stop to a later night. Connecting to loopback is decided by the manual check of task 1.3.

## D3 [scope] Retry schedule for an API-error turn
- Open: the idea asks for a retry "after a pause" without numbers.
- Decision: up to 8 retries per round, pauses 1, 2, 4, 8, 16, 30, 30, 30 minutes from the failure,
  then `needs-human` with reason `api-error`; the retry is done by `agk apply wait`, which types the
  round's kickoff line again.
- Why: about two hours covers an Ollama restart or a model reload overnight; the wait is the process
  already in flight, a hook cannot wait that long.

## D4 [scope] "Wait again" blocks until something changes
- Open: the autopilot's spec already says "wait again", yet a repeated wait on the same open prompt
  or unanswered question returns at once, which made the main session give up waiting.
- Decision: `agk apply wait` records a printed `needs-human`; a repeated wait on the same unchanged
  outcome waits for a change and prints the same outcome again only at its timeout. The skill always
  starts the next wait before ending its turn.
- Why: fixes the loop on the agk side, so the skill's rule cannot turn into a busy loop.

## D5 [impl] Plugins not switched off
- Open: the idea asks to start without MCP servers and plugins.
- Decision: `--strict-mcp-config` and `--disable-slash-commands` only; plugins themselves stay.
- Why: the only flag that drops plugins (`--bare`) also drops `--settings`, which carries the
  sandbox, deny rules and turn hooks. The two flags remove what plugins add to the prompt (MCP
  servers, skills).

## D6 [impl] Manual checks on a native model
- Open: verifying the permission and sandbox behavior needs a real Claude Code, and the run's
  applier is claude sonnet, not Ollama.
- Decision: the manual checks run `claude -p` with agk's provider settings file on the user's normal
  model.
- Why: permission rules and the sandbox are enforced by Claude Code on the client, whatever the
  backend; a local model would only make the checks slower.

## D7 [impl] Applier model
- Open: the configured applier is claude on Ollama.
- Decision: this run's applier is `claude:sonnet` (`--applier claude:sonnet`), as the user asked.
- Why: the user's instruction for this run; the Ollama applier is what this change fixes.

## D8 [impl] Plan review round 1 findings
- Open: round 1 of the plan review found three gaps: one failure could not be told from the next by
  the turn state, a pending retry was not cancelled when the round resumed, and a repeated wait in a
  run without turn state could hide a new permission prompt.
- Decision: acted on all three. The failed turn state carries the failure time (`failed_at`) as its
  identity and `retries.json` records the failure last retried; a report or a changed turn state
  cancels a pending retry, re-checked after the pause and right before the line is typed; an
  unconfirmed retry start gives `api-error`; the repeated wait ends on `active` and turns a new
  `blocked` into `permission` at once, for runs with and without turn state, and decides from the
  current state at its timeout.
- Why: each finding names a concrete sequence where the plan as written would retry the wrong thing
  or hide a prompt.

## D9 [impl] Plan review round 2 finding "Пропущенный active ошибочно превращает состоявшийся retry в needs-human"
- Open: an unconfirmed retry start printed `api-error` even when the files proved the retry ran
  (a new failure or a report written before `active` was seen).
- Decision: acted on it. Files decide first after an unconfirmed start: a report gives its
  outcome, a turn state other than the retried failure proves the start; `api-error` only without
  such evidence, after permission and gone.
- Why: it keeps the existing rule that the round's files, not the status, decide its outcome.

## D10 [impl] Applier round 1 ended on an API error
- Open: `agk apply wait` returned `needs-human` / `no-report`; the applier's screen shows `API Error:
  The response stopped arriving` mid-task (16 RED tests of 4.1/4.2 written), no question.
- Decision: no question to answer, so the run continues with a note telling the applier to resume
  where it stopped, instead of waiting for the user.
- Why: the stop is the transient API error this change makes agk retry; there is nothing for a
  human to decide.

## D11 [scope] A recorded turn end counts as the turn being over
- Open: in this run the sonnet applier's turn ended on an API error; `turn.json` recorded `stopped`
  but the agent status stayed `active` (the user's status hooks do not run on `StopFailure`), and
  `agk apply send` refused after 600 s as "busy". The planned retry types through the same
  turn-over wait, so it would never fire for a native claude applier.
- Decision: for a run with turn-state hooks, the turn-over wait before typing also ends on a
  recorded `stopped` turn with nothing in flight; `blocked` still refuses. New requirement in the
  apply-worker delta, design §5a, task 4.4.
- Why: the files are the source of truth for a hooked run; agk still never sets a worker's status.

## D12 [impl] Plan review round 4 findings on the lagging `active`
- Open: round 4 found that a lagging `active` would also confirm the start of an unsent line
  ("Зависший active ложно подтвердит запуск отправленной строки") and end a repeated wait at once
  ("Повторный wait всё ещё принимает старый active за возобновление").
- Decision: acted on both. For a hooked run, a status already `active` when the line was typed does
  not confirm its start; the turn state of the new turn or the report does, else `started: false` /
  `api-error`. A repeated wait ends on a status transition only for runs without turn state; a
  status already `active` when the record was written never ends it.
- Why: both are the same stale-status case D11 admitted; the files stay the source of truth.
