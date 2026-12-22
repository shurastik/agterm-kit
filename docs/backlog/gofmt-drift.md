---
worth: later
added: 2026-12-22
---

# Follow-up: gofmt drift in four untouched files

`gofmt -l internal cmd` lists `internal/apply/prompt.go`,
`internal/cli/apply_hook_generation_test.go`, `internal/cli/config.go` and
`internal/cli/config_test.go` (alignment only, seen with go1.27.5) on an unchanged `main`.
Reformat them in a change of their own, so the formatting does not mix into unrelated diffs.
