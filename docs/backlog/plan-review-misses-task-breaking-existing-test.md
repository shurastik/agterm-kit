---
worth: later
added: 2026-12-17
---

# Follow-up: the plan review misses a task that breaks an existing test

In the ctf change `smooth-own-camera` the design changed the hard-snap condition while the tasks
required every existing test to stay green unchanged; one existing test asserted the old behaviour.
Neither the planner nor the plan review (`agk review start --change`) caught it, and the pi applier
spent 75 minutes in a repetition loop on the contradiction until decision D12 was sent. Have the
plan review check that a task whose change breaks an existing test names that test and its new
expectation. Found while monitoring the ctf run `20261216-170858`.
