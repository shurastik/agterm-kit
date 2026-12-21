---
type: regex
target: {source: file, path: agk-calls.log}
flags: m
---
^agk apply start add-widget[^\n]* --worktree
