---
type: regex
target: {source: file, path: openspec/changes/add-widget/decisions.md}
flags: mi
---
^## D\d+ \[impl\][^\n]*\n- Open: [^\n]*\n- Decision: [^\n]*(current|main) checkout
