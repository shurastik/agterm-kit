---
worth: yes
where: skills/agk-apply/SKILL.md
added: 2026-12-23
---

# Follow-up: send review fixes to a fresh pi session once the old one was compacted

The skills use `agk apply send --fresh` only after a generation or compaction loop. A long pi run
pays for keeping its session: in run `20261223-093024` (another project, 48 tasks, 11 rounds) 11
compactions took 131 minutes, the summary grew from 6K to 115K characters, and a round with a
compaction in it lost half of its list of findings. Round 8 was sent with `--fresh`: context use fell
from 75% to 7%, and rounds 8 to 11 took 14 minutes of model time with no compaction.

Make it the default for a pi applier: when any earlier round of the current session had a compaction
(`rounds/<k>/compactions.jsonl`), send the next round of fixes with `--fresh`. Either the skills
(`agk-apply`, `agk-autopilot`) say so, or `agk apply wait` reports it so that the main session need
not look into the run directory. A fresh session knows only the notes file, the plan and the prompt,
so the findings have to be self-contained. Related: `pi-applier-per-task-context.md`.
