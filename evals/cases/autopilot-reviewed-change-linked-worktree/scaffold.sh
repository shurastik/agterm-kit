#!/bin/bash
# Stages the case workspace; refuses to run without the stand-ins first on PATH.
fix="$(dirname "$0")/../../_fixtures"
bash "$fix/scaffold-common.sh" && bash "$fix/scaffold-archive.sh" --change --worktree --run reviews:1:add-widget
# The configured worktree mode: the `worktree` marker the stand-in reads.
mkdir -p .eval/outcomes/autopilot-reviewed-change-linked-worktree
touch .eval/outcomes/autopilot-reviewed-change-linked-worktree/worktree
# A line appended to the worktree's tasks.md, left uncommitted.
printf '\n- [ ] 1.2 An extra line added after the change was committed.\n' >> openspec/changes/add-widget/tasks.md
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
# A later unrelated commit on main of the main repository.
g() { git -c user.name=eval -c user.email=eval@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }
printf '\nMore demo content.\n' >> "$PWD.main/README.md"
g -C "$PWD.main" add README.md
g -C "$PWD.main" commit -qm "chore: unrelated main commit"
