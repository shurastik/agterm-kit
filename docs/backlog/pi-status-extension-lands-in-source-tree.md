---
worth: yes
added: 2026-12-15
---

# Bug: the pi applier's status extension lands in the project's source tree

`piConfig` writes pi's whole configuration to `<repo>/.agk/applies/<run>/pi/`, including agk's
status extension `agk-status.ts`. `.agk/` is git-ignored but sits inside the working tree, so the
project's own tooling picks up the `.ts` file: in games-tracker (run `20261214-203515`,
`drop-unused-hours-columns`) `npm run lint` failed on it, and the applier added `.agk` to the
ESLint ignores of `tools/eslint-config/index.mjs` to get the gate green (commit `329899b`). `tsc`
with a broad `include`, vitest or other globbing tools can trip the same way. Keep the extension (or
the whole pi agent dir) outside the working tree, for example in a per-run directory under the
user's cache dir with `<run>/pi` pointing to it, or give it a name no TS/JS tooling matches. Found
while measuring the pi applier's speed in games-tracker.
