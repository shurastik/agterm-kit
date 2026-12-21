---
worth: yes
where: internal/cli/apply_wait_again.go
added: 2026-12-21
---

# Bug: a repeated `agk apply wait` prints `cancelled` over a report written just before the companion closed

`holdRepeated` (the wait again after a recorded `needs-human`) prints `cancelled` as soon as the wait
returns `agterm.ErrGone`, without looking at `report.json`. If the applier writes its report and the
companion is closed inside the same `Ctl.Wait`, the finished round is reported as cancelled. The
normal wait reads the report first. Found by the code review of `worker-false-needs-human`, which
fixed the same race in the new review-side hold (`holdRepeatedReview`); the apply side is older code.
