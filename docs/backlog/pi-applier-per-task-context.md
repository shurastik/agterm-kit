---
worth: later
added: 2026-12-17
---

# Follow-up: give a pi applier per-task context instead of the whole plan

The ctf change `smooth-own-camera` had about 65K tokens of plan artifacts (instructions JSON, design,
spec, tasks, proposal). The pi applier read them in full despite the prompt's "read the proposal
and design once" rule, and its first compaction came after 9 minutes at a 128K window. Feed the
applier the current task with the design and spec sections it names (an extension hook that injects
them per task, or a per-task prompt), instead of relying on the model to read selectively. Found
while monitoring the ctf run `20261216-170858`.
