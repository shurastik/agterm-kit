---
type: regex
target: {source: file, path: openspec/changes/add-widget/decisions.md}
flags: mi
match: not_contains
---
^(## D\d+ |- Decision:)[^\n]*(worktree|checkout)
