# Spec Delta

## MODIFIED Requirements

### Requirement: Sandboxed claude applier on Ollama
A claude applier with provider `ollama` SHALL run with Claude Code's Bash sandbox enabled, failing when the sandbox is unavailable, no way to run a command outside the sandbox, agk's deny rules, and the `WebFetch` and `WebSearch` tools denied. Every Bash command that no deny rule matches SHALL run inside the sandbox without a permission prompt, in the foreground and in the background (`run_in_background`), whatever its shape (pipes, redirections, compound commands). A sandboxed command SHALL be able to listen on a loopback port and connect to it, so a test server or an E2E gate runs; this SHALL hold from the start of the run, without a change to its settings. Its permission mode SHALL be `acceptEdits` unless configured.

#### Scenario: Shell confined to the sandbox
- **GIVEN** a claude applier on `ollama`
- **WHEN** it runs `touch ~/outside.txt`
- **THEN** the command fails and no file is created outside the allowed paths

#### Scenario: Deny rules still apply
- **GIVEN** a claude applier on `ollama`
- **WHEN** it runs `git push --force origin main`
- **THEN** the command is denied by its settings

#### Scenario: Background command runs without a prompt
- **GIVEN** a claude applier on `ollama`
- **WHEN** it runs `npx playwright test > $TMPDIR/e2e.log 2>&1; echo "EXIT=$?"` with `run_in_background`
- **THEN** the command runs inside the sandbox and no permission prompt opens

#### Scenario: Denied command in the background
- **GIVEN** a claude applier on `ollama`
- **WHEN** it runs `git commit -m x` with `run_in_background`
- **THEN** the command is denied by its settings and does not run

#### Scenario: Test server on a loopback port
- **GIVEN** a claude applier on `ollama` at the start of round 1
- **WHEN** it runs a command that listens on `127.0.0.1` on a free port and a second command that connects to that port
- **THEN** both succeed, with no `EPERM` and no permission prompt

#### Scenario: Host outside the allowlist stays denied
- **GIVEN** a claude applier on `ollama` whose `sandbox_domains` do not list `example.com`
- **WHEN** it runs `curl https://example.com`
- **THEN** the connection is denied without a permission prompt

#### Scenario: Default permission mode
- **GIVEN** the applier resolves to `claude` on `ollama` with no `permission_mode` configured
- **WHEN** the user runs `agk config`
- **THEN** the applier's `permission_mode` is `acceptEdits` with source `default`

#### Scenario: Native claude applier keeps its settings
- **GIVEN** the applier resolves to `claude` with no provider
- **WHEN** it starts
- **THEN** its settings carry no sandbox block, no `allow` rule of agk's, and its default permission mode is `auto`

## ADDED Requirements

### Requirement: Claude applier on Ollama starts without MCP servers and skills
A claude applier with provider `ollama` SHALL start with no MCP server from the user's settings, project files or plugins (only one its `extra_args` name with `--mcp-config` runs), and with skills and custom slash commands disabled, so its first prompt carries none of their instructions or tool definitions. The flags that do this SHALL come after the user's `extra_args`. A claude applier with no provider SHALL start as before.

#### Scenario: Ollama applier argv
- **GIVEN** the applier resolves to `claude` on `ollama`
- **WHEN** `agk apply start` starts it in a companion
- **THEN** its command line carries `--strict-mcp-config` and `--disable-slash-commands`, after the user's `extra_args`

#### Scenario: Headless turn on Ollama
- **GIVEN** the applier resolves to `claude` on `ollama` and runs outside agterm
- **WHEN** a headless turn runs
- **THEN** its command line carries `--strict-mcp-config` and `--disable-slash-commands`

#### Scenario: Native applier unchanged
- **GIVEN** the applier resolves to `claude` with no provider
- **WHEN** `agk apply start` starts it
- **THEN** its command line carries neither `--strict-mcp-config` nor `--disable-slash-commands`
