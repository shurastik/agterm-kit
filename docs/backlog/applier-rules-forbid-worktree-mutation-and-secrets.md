---
worth: later
added: 2026-12-17
---

# Follow-up: forbid worktree-mutating checks and reading secrets in the applier rules

Seen in pi applier runs: `git stash` in the main checkout to check a test against the old code
(games-tracker `20261216-084608`), backups of production files in `/tmp` for mutation checks (ctf
`20261216-170858`), and `cat .env` that put the IGDB client secret into the session log and the
model's context (games-tracker `20261216-084608`; the log was deleted by hand). Add to the applier
rules: no `git stash`, checkout or other operation that rewrites the working tree to test a
hypothesis, and never read the values of secret files (`.env*`, credentials); read their keys only.
Found while monitoring those runs.
