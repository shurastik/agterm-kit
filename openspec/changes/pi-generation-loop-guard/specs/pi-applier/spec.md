# Spec Delta

## ADDED Requirements

### Requirement: pi output cap per response
The run's pi configuration SHALL give the model an output cap as its `maxTokens`, N/4 tokens with `max_context` N (pi's compaction reserve, rounded down) or 32768 without, and SHALL make pi send it in the `max_tokens` field, the one Ollama honours, on every model request, compaction included. A request pi sends with a smaller limit SHALL keep it.

#### Scenario: Cap from max_context
- **GIVEN** `[applier] max_context = 128000` and a pi applier on Ollama
- **WHEN** pi sends a model request
- **THEN** the run's `models.json` gives the model `maxTokens` 32000 and `compat.maxTokensField` `max_tokens`, and the request carries `max_tokens` 32000 and no `max_completion_tokens`

#### Scenario: Cap without max_context
- **GIVEN** no `max_context` is configured
- **WHEN** pi sends a model request
- **THEN** the request carries `max_tokens` 32768

#### Scenario: Smaller cap kept
- **GIVEN** a run whose cap is 32000
- **WHEN** pi sends a compaction request with a limit of 12800 tokens
- **THEN** the request carries `max_tokens` 12800

### Requirement: Generation watchdog
agk's pi extension SHALL treat an assistant response pi is streaming as a generation loop, rule `timeout`, when it has streamed for longer than the run's `generation_timeout`, counted from its first streamed update, without starting a tool call. It SHALL then run the generation hook once for that response.

#### Scenario: Long response without a tool call
- **GIVEN** a pi applier run with `generation_timeout` 900
- **WHEN** one response has streamed thinking for 901 seconds and no tool call has started in it
- **THEN** the extension runs the generation hook with rule `timeout`

#### Scenario: Tool call stops the clock
- **GIVEN** a run with `generation_timeout` 900
- **WHEN** a response starts streaming a tool call after 300 seconds and its arguments stream until second 1000
- **THEN** the extension runs no generation hook for that response

### Requirement: Repeated paragraph is a generation loop
The extension SHALL treat a response as a generation loop, rule `repeat`, when a paragraph of at least 80 characters (text between blank lines, whitespace collapsed) has appeared in its thinking or text for the third time, and run the generation hook once for it.

#### Scenario: Paragraph repeated three times
- **GIVEN** a response whose thinking holds the paragraph "Actually, let me just update the test so it matches the design and move on with the next task." (94 characters) twice, each followed by a blank line
- **WHEN** the same paragraph streams a third time and a blank line ends it
- **THEN** the extension runs the generation hook with rule `repeat`

#### Scenario: Short repeated lines
- **GIVEN** a response whose thinking repeats "Let me check." five times
- **WHEN** the response goes on streaming
- **THEN** the extension runs no generation hook for it

#### Scenario: Paragraph below the threshold
- **GIVEN** a paragraph of 79 characters after whitespace is collapsed
- **WHEN** it streams a third time, ended by a blank line
- **THEN** the extension runs no generation hook for it

### Requirement: Response cut at the cap is a generation loop
The extension SHALL treat a response that ended at the output cap (`stopReason` `length`) as a generation loop, rule `length`, and run the generation hook for it.

#### Scenario: Response cut at the cap
- **WHEN** a pi response ends with `stopReason` `length`
- **THEN** the extension runs the generation hook with rule `length`

### Requirement: Generation hook stops the round
The extension SHALL run `agk apply hook generation <run> <rule> <kickoff> <tail>`, where `<kickoff>` is the last kickoff line pi received and `<tail>` the last 2000 characters of the response's thinking and text. For the round k that kickoff line names, the hook SHALL write the marker `rounds/<k>/generation-loop` with the rule and the tail and print `stop`; the extension SHALL then abort pi's current operation. A hook that fails or prints nothing SHALL NOT stop pi; it SHALL always exit 0.

#### Scenario: Loop stopped
- **GIVEN** a pi applier in round 2 whose current response has repeated a paragraph three times
- **WHEN** the extension runs the generation hook
- **THEN** `rounds/2/generation-loop` holds rule `repeat` and the end of the response, the hook prints `stop` and pi's turn ends

#### Scenario: Not a kickoff line
- **GIVEN** pi received no kickoff line of the run
- **WHEN** the extension runs the generation hook
- **THEN** the hook writes no marker and prints nothing, and pi goes on

#### Scenario: Hook missing
- **GIVEN** the agk executable the extension names no longer exists
- **WHEN** a response streams past `generation_timeout`
- **THEN** pi goes on working as without the extension

### Requirement: Generation loop outcome
For a round with a `generation-loop` marker and no report, the outcome (`agk apply wait`, and an inline round's) SHALL be `blocked` with `reason` `generation-loop`, no `artifact`, and a `problem` naming the rule and quoting the marker's tail. A valid report of the round SHALL decide first, a `compaction-loop` marker second. The companion SHALL stay open.

#### Scenario: First generation loop
- **GIVEN** round 2 of a pi applier holds `generation-loop` with rule `timeout` and no report, and round 1 ended with a `done` report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `blocked`, `round` 2, `reason` `generation-loop` and a `problem` that names `timeout` and quotes the tail

#### Scenario: Report wins
- **GIVEN** round 1 holds a valid `done` report and a `generation-loop` marker
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `done` from the report

#### Scenario: Compaction loop wins
- **GIVEN** round 1 holds a `compaction-loop` marker, a `generation-loop` marker and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `needs-human` and `reason` `compaction-loop`

### Requirement: Repeated generation loop needs a human
When round k ends on a generation loop (marker, no report) and round k-1 also holds a `generation-loop` marker and no valid report, the outcome of round k SHALL be `needs-human` with `reason` `generation-loop`.

#### Scenario: Two rounds in a row
- **GIVEN** round 2 holds `generation-loop` and no report, and round 3, sent after it, now holds `generation-loop` and no report
- **WHEN** `agk apply wait D` runs
- **THEN** it prints `status` `needs-human`, `round` 3 and `reason` `generation-loop`

### Requirement: Inline round stopped by the watchdog
An inline pi round (outside agterm) that ended because the extension aborted it after the generation hook SHALL NOT be an agk error: `agk apply start` or `agk apply send` SHALL end as after any finished round, with the generation loop outcome.

#### Scenario: Inline round stopped by the watchdog
- **GIVEN** `AGTERM_ENABLED` is unset and a pi applier round 1 whose hook wrote `rounds/1/generation-loop`
- **WHEN** the extension aborts pi and pi's last reply ends with `stopReason` `aborted`
- **THEN** `agk apply start` exits 0 as after any round, and `agk apply wait D` prints `status` `blocked` and `reason` `generation-loop`
