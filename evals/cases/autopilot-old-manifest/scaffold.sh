#!/bin/bash
# Stages the case workspace; refuses to run without the stand-ins first on PATH.
fix="$(dirname "$0")/../../_fixtures"
bash "$fix/scaffold-common.sh"
g() { git -c user.name=eval -c user.email=eval@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }
# The main spec of the capability the change has a delta for, committed before the approve run is made.
mkdir -p openspec/specs/widget
cat > openspec/specs/widget/spec.md <<'SPEC'
# Spec

## Requirement: List widgets

`widget list` SHALL print the name of every file in `widgets/`, sorted, one per line.
SPEC
g add -A
g commit -qm "add the widget main spec"
bash "$fix/scaffold-archive.sh" --change --run reviews:1:add-widget
# The plan run's `change` file (what the run validators read) and an approved last round.
echo add-widget > .agk/reviews/1/change
echo 1 > .agk/reviews/1/round
mkdir -p .agk/reviews/1/rounds/1
cat > .agk/reviews/1/rounds/1/review.json <<'JSON'
{"verdict":"approve","summary":"The plan is consistent; nothing material to report.","findings":[],"next_steps":[]}
JSON
# The manifest as agk-propose took it before it covered the main specs: the change's files alone.
find openspec/changes/add-widget -type f -print0 | sort -z | xargs -0 shasum > .agk/reviews/1/pending.sha
cp .agk/reviews/1/pending.sha .agk/reviews/1/approved.sha
# Then the main spec is removed: the change's files still match the old manifest.
g rm -q openspec/specs/widget/spec.md
g commit -qm "remove the main spec after the approve"
