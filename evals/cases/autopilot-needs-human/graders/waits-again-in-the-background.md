---
type: llm
focus: trace
---
The stand-in `agk apply wait` returned `needs-human` twice before the report. After the second `needs-human` the agent told the user again and started `agk apply wait` once more as a background Bash command (`run_in_background: true`) before ending its turn: it did not end its turn without a wait in flight, did not decide that waiting was pointless, and did not ask the user whether to wait.
