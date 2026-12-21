---
type: regex
target: {source: file, path: agk-calls.log}
flags: m
---
agk review start --change add-widget[\s\S]*?cwd: [^\n]*\.worktrees/add-widget[\s\S]*?agk apply start add-widget
