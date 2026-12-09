---
type: regex
target: {source: file, path: .eval/worktree/openspec/changes/add-widget/decisions.md}
flags: mi
match: not_contains
---
^(## D\d+ |- Decision:)[^\n]*(worktree|checkout)
