---
worth: yes
where: assets/applier-rules.md
added: 2026-12-23
---

# Follow-up: the applier's report hides unfinished items and failed checks

The round report has one free-text `summary`, and a `done` report can read better than the work is.
Two cases from muse appliers on 2026-12-23:

- Run `20261223-093024` (another project), round 2: the report said that 10 of 10 findings were fixed.
  Only items 1 to 5 were; under the numbers 6 to 10 it described other changes. The round had a
  compaction in it. The main session found out by reading the code, and round 3 fixed the rest.
- Run `20261223-215751` (`close-applier-after-verify`), round 1, no compaction: the new grader
  `closes-applier-after-verify` failed in 2 of 3 eval runs. The applier noticed it, reasoned that the
  case score 0.81 was above the threshold, and reported only that the thresholds passed.

Make the rules ask for both: in a fix round, a status for every item handed over (done or not, with
the file or test that shows it), written after reading the item list in the round's `prompt.md`
again; and every single check that failed, even when the gate around it passed. A structured
`items` field in `report.json` would let `agk apply wait` reject a `done` report that skips an item,
but `agk` would have to know the number of items. The main session still checks the code itself.
