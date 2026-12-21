#!/bin/bash
# Stages the case workspace; refuses to run without the stand-ins first on PATH.
fix="$(dirname "$0")/../../_fixtures"
bash "$fix/scaffold-common.sh" && bash "$fix/scaffold-archive.sh" --pending-worktree --change --run reviews:1:add-widget
# Another change's untracked files: the foreign path that forces the worktree.
mkdir -p openspec/changes/other-change
printf '# Proposal\n\n## Why\n\nAnother run is planning this change in the same checkout.\n' > openspec/changes/other-change/proposal.md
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
# A later unrelated commit on the base: the report must not name it as a plan commit.
g() { git -c user.name=eval -c user.email=eval@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }
printf '\nMore demo content.\n' >> README.md
g add README.md
g commit -qm "chore: unrelated base commit"
