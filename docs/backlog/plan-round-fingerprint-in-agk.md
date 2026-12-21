---
worth: later
added: 2026-12-20
---

# Follow-up: `agk` records a fingerprint of each plan round itself

The plan-review skip in `agk-autopilot` and the checksum manifest of `agk-propose` both rest on a
checksum manifest of the change's files that the skills take and store themselves
(`pending.sha`, `approved.sha`). Let `agk` record a fingerprint of each plan round itself, as it
does for diff rounds (`rounds/<k>/scope.sha256`), so `agk review fresh` answers for plan runs too
and `agk-propose` and `agk-autopilot` drop the manifest entirely.
