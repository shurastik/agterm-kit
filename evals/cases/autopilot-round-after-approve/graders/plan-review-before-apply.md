---
type: regex
target: {source: file, path: agk-calls.log}
flags: m
---
^agk review start --change add-widget[^\n]*\n[\s\S]*^agk apply start add-widget
