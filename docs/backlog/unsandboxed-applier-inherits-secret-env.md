---
worth: yes
where: internal/harness/provider.go:43
added: 2026-12-21
---

# Follow-up: an unsandboxed applier inherits the secrets in the user's environment

`WorkerEnv` sets and removes only provider variables, so a worker companion keeps everything else the
login shell exports, access tokens such as a GitHub token included. An unsandboxed applier (pi) can
read and use them, and they can end up in its session log. Strip known secret variables from the
worker's environment, or let the config name the ones to keep. Related:
`applier-rules-forbid-worktree-mutation-and-secrets.md`, which covers the rules text only.
