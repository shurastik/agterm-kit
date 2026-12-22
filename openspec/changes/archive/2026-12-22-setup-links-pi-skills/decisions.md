# Decisions

The decisions the model took in place of the user during the autopilot run.

## D1 [scope] Links only, skill texts not adapted
- Open: whether the change also adapts the `agk-*` skill texts to a pi main session (no background waits, `/skill:` names). The user started the run without answering this question.
- Decision: only the links; the adaptation becomes a backlog item.
- Why: the request is about where the skills are installed, and the loop has not been run from a pi session yet, so what really breaks there is unknown.

## D2 [scope] Pi links only when pi is set up
- Open: whether `~/.agents/skills` is filled always or only on a machine with pi.
- Decision: only when `$PI_CODING_AGENT_DIR` or `~/.pi/agent` exists; otherwise pi is reported as skipped.
- Why: it is the rule for the other two agents, and nothing else needs the directory.

## D3 [impl] Applier runs in the current checkout
- Open: no foreign paths in the checkout; the mode was not named by the user.
- Decision: run the applier in the current checkout.
- Why: there is no other work to keep apart.

## D4 [impl] The gofmt gate covers only the files of this change
- Open: applier round 1 was blocked on task 3.1: `gofmt -l internal cmd` lists four files that this change does not touch, with the local go1.27.5.
- Decision: task 3.1 checks only the Go files the change touches; the four files become a backlog item (task 2.5) and are not reformatted here.
- Why: they are listed on an unchanged `main` too, and reformatting them would mix unrelated edits into the diff.
