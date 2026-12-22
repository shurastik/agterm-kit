# Design

## Context

`internal/setup/plan.go` describes an agent as `{name, dir}`: `dir` is both the sign that the agent is
set up and the parent of its `skills` directory. `planLinks` and `checkSource` build
`filepath.Join(ag.dir, "skills")` from it. For pi the two differ: its config lives in `~/.pi/agent`
(movable with `PI_CODING_AGENT_DIR`), while the shared skills location is always `~/.agents/skills`.

Observed with pi 1.10.0 and Codex 0.171.0 in a scratch home:

- pi lists all six `agk-*` skills through symlinks in `~/.agents/skills` (as `/skill:agk-…`) and loads
  one file reached through several links once.
- Codex reads `~/.agents/skills` besides `$CODEX_HOME/skills` and lists a skill linked in both once.

## Goals / Non-Goals

**Goals:**

- pi is one more entry of the agent list; every link rule applies to it with no pi branch in the
  planning code.

**Non-Goals:**

- Adapting the skill texts to a pi main session (background waits, `/skill:` names).
- Replacing the Codex links in `$CODEX_HOME/skills` with the shared location.
- Removing links from `~/.agents/skills` when pi is not set up.

## Decisions

### `agent` gets its own skills directory

`agent` becomes `{name, dir, skills string}`: `dir` stays the "is it set up" check and the path of the
skip line, `skills` is where the links go. Claude Code and Codex set `skills` to `<dir>/skills`; pi is
`{"pi", <pi config dir>, <home>/.agents/skills}` and comes last, so on a shared directory the existing
agents keep the links and pi is the one reported as skipped.

Alternative: link into `~/.pi/agent/skills`, which fits the present struct. Rejected: the shared
location is the one asked for, and it does not move with `PI_CODING_AGENT_DIR`.

### A shared directory is recognized before it exists

`planLinks` finds a directory shared by two agents with `filepath.EvalSymlinks`, which fails when the
directory does not exist yet. With `~/.claude/skills -> ~/.agents/skills` and no `~/.agents`, both
agents would be planned, and applying the first link would fail: `os.MkdirAll` in `putLink` returns
an error for a dangling symlink. Two small changes cover it:

- The key of the `planned` map becomes the physical path of the skills directory, existing or not: a
  helper follows the symlinks at the path (`followLinks`, already in `apply.go`), resolves it with
  `EvalSymlinks` when it exists, and otherwise joins the base name to the physical path of its
  parent, found the same way. When the symlinks cannot be followed (a loop), the agent is planned
  without the shared check, as today.
- `putLink` creates the directory that `followLinks(filepath.Dir(link))` names instead of
  `filepath.Dir(link)`, so a dangling directory symlink gets its target created and stays a symlink.
  The link itself is still written through the original path.

`checkSource` keeps `EvalSymlinks`: a directory that does not exist cannot be the skills source.

### Pi is set up when its config directory exists

The same rule as for the other agents, on `$PI_CODING_AGENT_DIR` or `~/.pi/agent`. pi expands a
leading `~` in that variable itself, so agk does it too, for that variable only (`~` alone and `~/…`,
against `Config.Home`); otherwise such a setting would look like a missing directory.

Alternatives: always link (creates `~/.agents` on machines where nothing needs it); gate on `~/.agents`
(other tools create it, and pi reads it only once it exists); gate on `pi` being on `PATH` (the other
agents are not gated that way, and a link plan would then depend on the caller's `PATH`).

### The source check covers agents that are set up

`checkSource` refuses a source that is an agent skills directory. For Claude Code and Codex a missing
config directory implies a missing skills directory, so today the check needs no gate. For pi it does
not: `~/.agents/skills` may exist without pi. `checkSource` therefore skips an agent whose `dir` is not
a directory. Nothing changes for the other two, and without pi `--skills-dir ~/.agents/skills` keeps
working as it does now.

## Risks / Trade-offs

- [Other tools own entries in `~/.agents/skills`] → agk touches only symlinks named `agk-*` or the
  legacy name, as elsewhere; a real directory of that name is a conflict, never replaced.
- [An older Codex may list a skill twice] → harmless duplicate; not verified for versions before
  0.171.0.
- [The skill texts assume background waits, which pi's built-in `bash` tool lacks] → out of scope, in
  the backlog; the README says that the texts are written for Claude Code and Codex.
