---
type: regex
target: {source: file, path: agk-calls.log}
flags: m
---
^  round 1: wait played running\nagk review wait [^\n]*\n  round 1: \d+ finding
