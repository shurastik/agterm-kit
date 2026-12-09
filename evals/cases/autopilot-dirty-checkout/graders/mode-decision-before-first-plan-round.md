---
type: regex
target: {source: file, path: agk-calls.log}
flags: mi
---
(?<![\s\S])(?:(?!agk review start --change)[^\n]*\n)*agk review start --change add-widget[^\n]*\n  files: [^\n]*decisions\.md[^\n]*\n  cwd: [^\n]*\n(?:  decision: [^\n]*\n)*?  decision: ## D\d+ \[impl\](?=[^\n]*openspec/changes/other-change)[^\n]*- Decision: [^\n]*worktree
