# Spec Delta

## ADDED Requirements

### Requirement: Skill linking for pi
`agk setup` SHALL create, for every skill in the skills directory, a symlink of the same name in
`~/.agents/skills`, creating missing directories, when pi's config directory (`$PI_CODING_AGENT_DIR`,
default `~/.pi/agent`) exists. When it does not exist, pi SHALL be skipped and reported.
`~/.agents/skills` SHALL be handled as an agent skills directory like those of Claude Code and Codex.

#### Scenario: First setup with pi
- **GIVEN** `~/.pi/agent` exists and `~/.agents` does not
- **WHEN** the user runs `agk setup`
- **THEN** `~/.agents/skills/agk-review` is a symlink to the `agk-review` directory in the skills directory, and nothing is created under `~/.pi/agent`

#### Scenario: Pi not set up
- **GIVEN** `PI_CODING_AGENT_DIR` is unset and `~/.pi/agent` does not exist
- **WHEN** the user runs `agk setup`
- **THEN** the links of the other agents are created, `~/.agents` is not created or changed, the output reports pi as skipped, and the skip does not change the exit status

#### Scenario: Custom pi config directory
- **GIVEN** `PI_CODING_AGENT_DIR` names an existing directory, written as an absolute path or starting with `~/`, and `~/.pi/agent` does not exist
- **WHEN** the user runs `agk setup`
- **THEN** the links are created in `~/.agents/skills`, not in the custom directory

#### Scenario: Second run with pi
- **GIVEN** `agk setup` has linked the skills for pi
- **WHEN** the user runs `agk setup` again
- **THEN** no link is modified and every link in `~/.agents/skills` is reported as already in place

#### Scenario: Real directory in the shared location
- **GIVEN** pi is set up and `~/.agents/skills/agk-review` is a regular directory
- **WHEN** the user runs `agk setup`
- **THEN** that directory is left unchanged, the output reports a conflict for it, the other links are created, and the exit status is 1

#### Scenario: Stale link and unrelated skills in the shared location
- **GIVEN** pi is set up, `~/.agents/skills/agk-old` is a symlink with no such skill in the skills directory, and `~/.agents/skills/agterm` is a regular directory
- **WHEN** the user runs `agk setup`
- **THEN** `~/.agents/skills/agk-old` is removed and `~/.agents/skills/agterm` is unchanged

#### Scenario: Claude Code shares the directory
- **GIVEN** pi is set up and `~/.claude/skills` is a symlink to `~/.agents/skills`
- **WHEN** the user runs `agk setup`
- **THEN** each link is created once, pi is reported as skipped for sharing Claude Code's skills directory, and the exit status is 0

#### Scenario: Claude Code shares the directory before it exists
- **GIVEN** pi is set up, `~/.claude/skills` is a symlink to `~/.agents/skills`, and `~/.agents` does not exist
- **WHEN** the user runs `agk setup`
- **THEN** `~/.agents/skills` is created with each link in it once, `~/.claude/skills` is still a symlink, pi is reported as skipped for sharing Claude Code's skills directory, and the exit status is 0

#### Scenario: Shared location given as the skills source
- **GIVEN** pi is set up and `~/.agents/skills` holds agk skill links
- **WHEN** the user runs `agk setup --skills-dir ~/.agents/skills`
- **THEN** it exits 1 naming the directory as an agent skills directory, and the installed links are unchanged
