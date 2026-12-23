---
worth: later
where: assets/applier-rules.md
added: 2026-12-23
---

# Follow-up: the applier checks every spec scenario against a test before `done`

First code reviews of large muse runs come back with many findings: 2 high and 3 medium for one
change, 2 high and 8 medium for another (`20261223-093024`), where the main session found about 25
more points itself while re-reading the code and running verify. Each fix round costs a review and an
applier round.

Before a `done` report of the implementation round, have the applier go through the scenarios of the
change's delta specs one at a time, name the test that covers each, and write the missing ones. Read
one scenario at a time, so that the pass does not bring the whole plan back into a small context
window. It is not measured yet that this lowers the number of findings: compare the first review of
the next large runs. Related: `applier-report-hides-unfinished-items-and-failed-checks.md`.
