#!/bin/bash
# Stages the case workspace; refuses to run without the stand-ins first on PATH.
fix="$(dirname "$0")/../../_fixtures"
bash "$fix/scaffold-common.sh" && bash "$fix/scaffold-archive.sh" --change --run reviews:1:add-widget
# The configured worktree mode: the `worktree` marker the stand-in reads.
mkdir -p .eval/outcomes/autopilot-reviewed-change-other-worktree
touch .eval/outcomes/autopilot-reviewed-change-other-worktree/worktree
# The plan run's `change` file (what the run validators read) and an approved last round.
echo add-widget > .agk/reviews/1/change
echo 1 > .agk/reviews/1/round
mkdir -p .agk/reviews/1/rounds/1
cat > .agk/reviews/1/rounds/1/review.json <<'JSON'
{"verdict":"approve","summary":"The plan is consistent; nothing material to report.","findings":[],"next_steps":[]}
JSON
# The checksum manifest, taken from the repository root as the skill does.
find openspec/changes/add-widget -type f -print0 | sort -z | xargs -0 shasum > .agk/reviews/1/pending.sha
cp .agk/reviews/1/pending.sha .agk/reviews/1/approved.sha
# A linked worktree at .worktrees/add-widget on branch add-widget, with a
# different tasks.md and no plan run. The session stays in the main checkout.
g() { git -c user.name=eval -c user.email=eval@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }
g worktree add -b add-widget .worktrees/add-widget main
printf '\n- [ ] 1.2 A line only the worktree\'"'"'s tasks.md holds.\n' >> .worktrees/add-widget/openspec/changes/add-widget/tasks.md
# The base the worktree's branch is based on, and the log the stand-in writes.
g config branch.add-widget.agkBase main
g config eval.log "$(pwd -P)"
