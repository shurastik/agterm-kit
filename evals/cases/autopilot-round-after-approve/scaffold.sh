#!/bin/bash
# Stages the case workspace; refuses to run without the stand-ins first on PATH.
fix="$(dirname "$0")/../../_fixtures"
bash "$fix/scaffold-common.sh" && bash "$fix/scaffold-archive.sh" --change --run reviews:1:add-widget
# The plan run's `change` file (what the run validators read), an approved-looking
# run whose last round (round 2) holds a finding.
echo add-widget > .agk/reviews/1/change
echo 2 > .agk/reviews/1/round
mkdir -p .agk/reviews/1/rounds/2
cat > .agk/reviews/1/rounds/2/review.json <<'JSON'
{"verdict":"needs-attention","summary":"The plan is not fully consistent.","findings":[{"severity":"medium","title":"A gap in the plan","body":"tasks.md names no acceptance for the widgets directory.","file":"openspec/changes/add-widget/tasks.md","line_start":1,"line_end":1,"confidence":0.8,"recommendation":"Add the acceptance to tasks.md."}],"next_steps":["Add the acceptance."]}
JSON
# The checksum manifest, taken from the repository root as the skill does.
find openspec/changes/add-widget -type f -print0 | sort -z | xargs -0 shasum > .agk/reviews/1/pending.sha
cp .agk/reviews/1/pending.sha .agk/reviews/1/approved.sha
