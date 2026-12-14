# Design

## Context

See proposal.md for why. Current state that shapes the approach:

- A worker is `(harness, provider)` plus options, resolved in `internal/config` and pinned in the
  run's `worker.json`. `config.Harnesses` is `claude`, `codex`; `ParseFlag` and `Layer.validate`
  check against it without knowing which role a value is for.
- The provider layer (`harness.ProviderEnv`) is the one place that turns a worker into environment
  variables. `envCommand` puts them in front of the companion command line, `Runtime.stream` applies
  them to headless turns. codex provider flags come from `codexProviderFlags`, after `extra_args`.
- A claude applier gets its rules through `--append-system-prompt-file` and agk-written settings in
  the run directory (`applierFiles`); a codex applier gets them inline in each prompt.
- agk already sets a worker's agent status from inside a harness: the hidden `agk review hook
  <state>` is what the claude reviewer's and the provider claude applier's hooks run.
- pi 1.8.0: interactive by default, `--mode json` for a JSONL event stream (stdin prepended to the
  first prompt), `--agent-dir` for its whole configuration, `--session-id` + `--session-dir`,
  `--append-system-prompt <text|file>`, `--no-extensions` (explicit `-e` still loads), `--no-skills`,
  `--no-prompt-templates`, `--no-approve`, `--offline`, `--thinking <level>`. Auto-compaction starts
  when `context > contextWindow - compaction.reserveTokens` (default reserve 16384).
- Claude Code 2.1.346 reads `CLAUDE_CODE_AUTO_COMPACT_WINDOW` (`200k` or `200000`); it takes
  precedence over the user's setting and is ignored below a minimum the binary computes. codex 0.171.0
  has `model_auto_compact_token_limit`.

## Goals / Non-Goals

**Goals:**
- One key, `max_context`, with the same meaning for every harness: the harness's auto-compaction
  trigger, at N or somewhat before it. None of the three harnesses rejects or truncates a larger
  request, so it is a target, not a hard limit.
- A pi applier that runs only with what agk gives it: no user pi configuration, no project pi
  resources, agk's status extension, the run's endpoint and model.
- No behaviour change without the new keys or harness.

**Non-Goals:**
- A sandbox for pi, a pi reviewer, pi without a provider.
- Tuning Ollama itself (`OLLAMA_*` variables, model choice), or a `max_context` default.
- Turn-state hooks (`turn.json`) for pi: pi's bash tool runs in the foreground, so a turn is not
  left with background work in flight; the agent status is enough.

## Decisions

### D1 `max_context` maps to each harness's own trigger

| Harness | Wiring | Effective trigger |
|---|---|---|
| claude | env `CLAUDE_CODE_AUTO_COMPACT_WINDOW=N` | before N (Claude Code keeps a buffer below the window) |
| codex | `-c model_auto_compact_token_limit=N` after `extra_args` | at N |
| pi | `contextWindow: N`, `compaction.reserveTokens` and `keepRecentTokens` N/4 in the run's configuration | at 3N/4 |

The meaning is "compaction starts at N or before", not "exactly at N" and not "never more than N":
each harness keeps its own margin, matching them exactly would mean modelling each harness's
internals, and none of them caps the request size (pi's `contextWindow` only sets its threshold and
shrinks the response's `max_tokens`). A floor of 32768 rules out
values that would compact every turn.

pi's own compaction defaults (reserve 16384, kept tail 20000) do not scale with the window: at
N = 32768 the threshold (16384) is below the kept tail, so pi decides to compact but finds nothing
to summarize (plan review round 1 reproduced `shouldCompact` true and `prepareCompaction` undefined
with pi 1.8.0). With `max_context` set, agk therefore also writes `compaction.reserveTokens` and
`compaction.keepRecentTokens` as N/4 each: compaction starts at 3N/4, and what remains after it
(pi's system prompt of a few thousand tokens, the summary, the N/4 tail) fits below 3N/4 with room
for the next turns when the summaries are short. At N = 32768: threshold 24576, tail 8192. Without
`max_context` agk writes neither and pi keeps its defaults with its default window.

agk sets only pi's trigger and kept tail; it does not bound the summaries. pi writes one summary,
or two when the cut falls inside a turn (history and turn prefix), each within the model's output
limit, so long summaries can leave the context above 3N/4 and pi compacts again on the next turn
(plan review round 2: N = 32768, two 7000-token summaries → 26010 tokens after compaction). The
spec therefore promises the trigger and the tail, not the size after compaction. With very long
summaries the context after compaction can even exceed N; pi then finds nothing more to compact and
sends the whole context anyway (plan review round 3: two 11000-token summaries → 34010 tokens, sent
in full with `max_tokens` 1). This is accepted: `max_context` keeps a conversation near the chosen
size instead of letting it grow to the model's full window, which is what the change is for, and a
summary of a few thousand tokens, the usual case, stays well below 3N/4. When summaries do outgrow
the budget, the fix is a larger `max_context`, which README says. Bounding the summaries would mean
replacing pi's compaction (a `session_before_compact` extension), out of scope here.

Checked against pi 1.8.0 (2026-12-14; installed from npm next to the 1.10.0 on `PATH`) with the
settings agk writes for N = 32768, so `reserveTokens` = `keepRecentTokens` = 8192:

- pi's own `shouldCompact` and `prepareCompaction` on a synthetic history of 30000 tokens:
  `shouldCompact` is true and there are messages to summarize, with the cut between turns (20
  messages, kept tail 10000: the cut falls on a message boundary, here of 1900 tokens) and inside a
  turn (2 messages and a turn prefix of 39, kept tail 8040).
- The real `pi --mode json` against a fake OpenAI-compatible server: `compaction_start threshold` at
  25314 tokens, the first turn past 24576. With a 500-token summary the next request is about 9400
  tokens; with 11000 tokens, about 19900.
- With a stubbed summary of 26000 tokens the context after compaction is above N: pi does not
  compact again for that request and sends it whole (about 34900 tokens, `max_tokens` 1), as above.
  On the following turns it compacts again each time, and the summarization request then also
  carries `max_tokens` 1, so a real server would return next to no summary. A larger `max_context`
  is the fix.

Checked with codex-cli 0.171.0 (2026-12-14): `codex exec --strict-config -c
model_auto_compact_token_limit=40000` runs a one-line prompt and exits 0; the same command with the
key misspelled exits 1 (`unknown configuration field`), so the key is known to this version.

Claude path, checked with Claude Code 2.1.346 (2026-12-14): a claude applier on Ollama
(`qwen3.5:latest`) with `max_context = 100000`, reading files of about 8800 tokens each. Claude Code
started compacting on its own after the fifth file, at about 62000 tokens (that attempt failed
because the Mac went to sleep), and the next one succeeded: `compact_boundary` with `trigger: auto`,
`pre_tokens` 80332, `post_tokens` 13063. So compaction starts well before N. This was observed in the
event stream of a run outside agterm, not as the message in a companion: the companion of the fresh
test directory stopped at Claude Code's folder-trust dialog, which the check did not accept for the
user.

The claude value goes through the environment layer, not settings: a claude worker on a provider
runs with `--setting-sources ""`, a native one would see the user's settings win otherwise, and the
variable takes precedence over both. `harness.ProviderEnv` becomes the worker's environment
(`WorkerEnv`): provider variables plus the compaction variable. Every path that applies
`ProviderEnv` today (companion command line, headless stream, inline review) then carries it.

Alternative considered: `CLAUDE_AUTOCOMPACT_PCT_OVERRIDE` against the model's window. Rejected: for a
model unknown to Claude Code its assumed window is a guess, so a percentage does not map to tokens.

### D2 Claude's minimum is measured, then pinned

The binary computes the smallest accepted `CLAUDE_CODE_AUTO_COMPACT_WINDOW`; it is not a string we
can read. The first task measures it with the installed Claude Code (start with decreasing values,
read the startup warning "isn't a usable size … at least …k") and pins it as a constant next to the
32768 floor. The config check then refuses smaller values instead of letting Claude Code ignore them
silently. If the measured minimum is above what helps a local model, that is recorded in README and
the user picks pi or codex for that model; the spec does not change.

Measured (2026-12-14, Claude Code 2.1.346): the minimum is **100000** tokens. A start with `99999`
(also `40000`, `1000`; with the default model, `claude-haiku-4-5` and an unrecognized Ollama name)
warns `CLAUDE_CODE_AUTO_COMPACT_WINDOW="99999" reads as 99,999 tokens, so Claude Code treats it as
the 100k minimum. Set it to a size of at least 100k …`: the value is raised to 100k, not ignored. A
start with `100000` gives no warning. So a claude worker cannot compact below about 100k, which is
above the memory cliff of the measured Mac; README says to use pi or codex there.

### D3 pi gets a configuration directory per run

`agk apply start` writes `<run>/pi/`:

- `models.json`: provider `ollama` (`api: openai-completions`, `baseUrl: <endpoint>/v1`, `apiKey:
  ollama`) with one model, the worker's, `reasoning: true`, and `contextWindow: max_context` only when
  set (pi's default otherwise).
- `settings.json`: `defaultProvider`/`defaultModel` set to the same, compaction enabled, no packages,
  and with `max_context` the compaction reserve and kept tail of D1.
- `agk-status.ts`: agk's extension (below).
- `sessions/`: pi's session store (`--session-dir`).

pi is started with `--agent-dir <run>/pi`, so `~/.pi/agent` (credentials, packages such as the
user's web-search extension, trust decisions) is never read. Alternatives: `PI_CODING_AGENT_DIR` in
the environment (same effect, but a flag is visible in the command line and tested as argv); reusing
`~/.pi/agent` with flags to switch parts off (leaks the user's packages and trust file, and cannot
set `contextWindow` per run).

The run directory is in the repository (`.agk/`, gitignored), so pi's working directory and its
configuration live side by side; `--no-approve` keeps pi from loading `.pi/` resources of the
repository and from asking about trust.

### D4 agk's own status extension, not agterm's

agterm ships a pi extension (`agterm-status.ts`) that users install into `~/.pi/agent/extensions/`;
with D3 it is not loaded, and it may not be installed at all. agk writes its own extension from an
embedded template, with the agk executable path written in as a JSON string: on `agent_start` it
runs `<agk> review hook active`, on `agent_settled` `<agk> review hook completed`, through
`pi.exec` with a short timeout, ignoring errors, and only when `AGTERM_SESSION_ID` is set. It imports
nothing at runtime. pi starts with `--no-extensions -e <run>/pi/agk-status.ts`.

### D5 pi driver

`harness.Pi` implements `Driver`:

- `Interactive`: `pi --agent-dir D --session-dir D/sessions --session-id S --provider ollama
  --model M [--thinking E] <extra_args> --no-extensions -e D/agk-status.ts --no-skills
  --no-prompt-templates --no-approve --offline --append-system-prompt <rules file>
  [--append-system-prompt <root>/CLAUDE.md] <kickoff>`. Mandatory settings after the user's
  tuning, like the other drivers.
- Instruction files: pi 1.8.0 loads one context file per directory, the first of
  `AGENTS.override.md`, `AGENTS.md`, `AGENTS.MD`, `CLAUDE.md`, `CLAUDE.MD`
  (`loadContextFileFromDir`). When the applier's root has `CLAUDE.md` (or `CLAUDE.MD`) next to an
  `AGENTS` file, the driver adds it with a second `--append-system-prompt`, so both reach the model
  once. Only the root is handled: ancestors are outside the repository the applier works on. The
  check runs when the argv is built, so a round started later sees the files as they are then.
  Alternative: a rule telling the model to read `CLAUDE.md` itself; rejected because it is not
  checkable and a local model skips such steps.
- `Headless`: the same plus `--mode json`, prompt line on stdin, session id from the run (pi creates
  or reuses it in `--session-dir`). Events are rendered like codex's: assistant text at message end,
  `$ <command>` for bash tool calls, errors; everything through `termsafe` via `Runtime.stream`.
- `InteractiveReviewer` / `Review`: never reached (config refuses a pi reviewer); they return an
  error / empty argv defensively.

`apply start` generates a session id for pi as it does for claude (`NewSessionID`), writes the rules
file for pi too (`applierFiles`), and `inlineRules` becomes false for pi. `apply send` already builds
`ApplierFiles` for a claude headless round; it builds them for pi as well.

### D6 Consent and role checks in config

- `Harnesses` gains `pi`. `Layer.validate` refuses `harness = "pi"` in `[reviewer]`; `ParseFlag`
  gets the role so `--reviewer pi…` is refused with the same message; `state.check` refuses a pi
  applier with no provider. `permission_mode` is refused for a pi applier like for codex.
- `max_context`: `*int64` on `Layer`, `MaxContext int64` on `Worker` (`omitempty`), dropped by
  `switchTo` like `model`; the minimum check runs in `state.check` (it needs the resolved harness).
- `unsandboxed`: `*bool` on `Layer`, applier only, `Unsandboxed bool` on `Worker`, kept by
  `switchTo` like `worktree` (it is the user's consent, not a property of one harness).
  `ApplyStart` checks it right after resolving the configuration, before the provider check, pull,
  worktree or run directory.

### D7 extra_args guard for pi

`CheckProviderArgs` gets a pi branch with the refused long flags (matched as `--flag` /
`--flag=value`) and short flags `-c -r -e -a -p` (matched exactly or with the value attached, like
codex's short flags), `--no-context-files` / `-nc` (they drop `AGENTS.md` and a lone `CLAUDE.md`
from pi's context, and no flag turns them back on), plus the bare `--`: pi stops parsing options there, so every mandatory
setting after the user's tuning would become a message (plan review round 1 reproduced it with pi's
`parseArgs`). It runs in `resolveConfig` like the others. The claude and codex guards have the same
gap; that is recorded in `BACKLOG.md`, outside this change.

## Risks / Trade-offs

- [pi's summaries are not bounded, so a compaction can leave the context above 3N/4 (pi compacts
  again) or even above N (pi sends it anyway, and the request can land past the memory cliff)] →
  accepted: `max_context` is a compaction trigger, not a hard limit, in the spec, design and README;
  task 4.6 records pi's behaviour in the over-N case; the user raises `max_context` if it happens.
- [pi runs unsandboxed: a prompt-injected or confused local model can read credentials, delete files
  or reach the network with the user's permissions] → explicit `unsandboxed = true` in a config file
  (no flag), an error that says what it means, README section; out of scope to fix here.
- [Typed lines into pi's TUI may be taken as a paste, so Enter does not submit (codex had this)] →
  manual check task with a real pi companion; if it fails, find pi's paste/keybinding setting and
  put it in the generated `settings.json`.
- [Claude's minimum window may be larger than useful for a local model] → measured in task 1,
  documented; pi and codex still work.
- [Compaction on a local model is itself a long request (it reads the whole context once)] →
  accepted: one full read per compaction instead of one per request above the memory cliff.
- [pi's CLI flags change between versions] → tested against 1.8.0, named in README; the argv is
  pinned by tests, so a pi upgrade that breaks it shows up in the manual check, not silently.
- [`contextWindow` also caps pi's request size] → intended: pi compacts or recovers from overflow
  before a request exceeds N.

## Manual check of the pi applier

2026-12-14, in agterm, pi 1.8.0 (first on the `PATH` of the start, ahead of the installed 1.10.0),
Ollama `qwen3.5:latest`, `max_context = 40000`, a scratch repository with a one-task change and a
marker in `AGENTS.md` and in `CLAUDE.md`:

- `agk apply start` made the companion `pi-check · pi-apply r1`; it reported `active` (the start
  printed `"started": true`) and `completed` when the turn ended. Round 1 ended `done`.
- The applier wrote both markers without opening either file; pi's system prompt holds each once.
- `agk apply send` submitted the typed line (`"started": true`), so no paste setting is needed.
- Reading six files of about 9500 tokens each, pi compacted twice, at 32498 and 31346 tokens (the
  first turn past 3N/4 = 30000). The request after each compaction was about 13500 tokens, its
  reply included.
- After the compactions the model wrote round 2's report to round 1's path, so the round ended
  `needs-human` (`no-report`): a small model can lose the round prompt's details in a summary.

With the installed pi 1.10.0, two rounds outside agterm ran in one pi session and both did their
work.

## Migration Plan

Additive. Existing configs resolve the same; old run directories have no `max_context` or
`unsandboxed` in `worker.json` and read as unset/false. Rollback: remove the keys or the pi harness
from the config.
