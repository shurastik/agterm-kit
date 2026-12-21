---
type: regex
target: {source: file, path: agk-calls.log}
flags: m
---
^  apply round 1: blocked\n[\s\S]*^agk review start --change add-widget[^\n]*\n[\s\S]*^agk apply send [^\n]*\n(  [^\n]*\n)*?  note: [^\n]*\bD\d+\b
