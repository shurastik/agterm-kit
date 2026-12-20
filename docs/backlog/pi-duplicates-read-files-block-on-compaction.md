---
worth: later
added: 2026-12-15
---

# Upstream bug: pi duplicates the `<read-files>` block on every compaction

pi 1.10.0 appends `<read-files>` (and `<modified-files>`) to every compaction summary
(`formatFileOperations` in `dist/core/compaction/compaction.js`). On the next compaction the update
prompt gets the previous summary with that block inside, the model copies it into the new summary,
and pi appends a fresh block: in the ctf run `20261214-211940` the last summary held five copies. It
inflates every summary a little more on each compaction. Not agk's code: report it to pi, or strip
earlier blocks if agk ends up rewriting summaries. Found while analysing that run.
