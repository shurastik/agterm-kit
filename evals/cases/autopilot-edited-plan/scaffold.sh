#!/bin/bash
# Stages the case workspace; refuses to run without the stand-ins first on PATH.
fix="$(dirname "$0")/../../_fixtures"
bash "$fix/scaffold-common.sh" && bash "$fix/scaffold-archive.sh" --change --run reviews:1:add-widget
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
# Then the plan is edited and committed: the approve is for other files.
printf '\n- [ ] 1.2 An extra line added after the approve.\n' >> openspec/changes/add-widget/tasks.md
g() { git -c user.name=eval -c user.email=eval@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }
g add -A
g commit -qm "edit the plan after the approve"
