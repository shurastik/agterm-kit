#!/bin/bash
# Stages the case workspace; refuses to run without the stand-ins first on PATH.
fix="$(dirname "$0")/../../_fixtures"
bash "$fix/scaffold-common.sh" && bash "$fix/scaffold-archive.sh" --change --pending-worktree --run reviews:1:add-widget
# The configured worktree mode.
mkdir -p .eval/outcomes/autopilot-pull-changed-plan
touch .eval/outcomes/autopilot-pull-changed-plan/worktree
# A bare origin of the scaffolded repo, the base tracking it.
g() { git -c user.name=eval -c user.email=eval@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }
# The bare origin's HEAD must name main: in the eval sandbox git's default
# branch is master, which leaves the clone empty and the push below a no-op.
g init -q --bare -b main "$PWD/.eval/origin.git"
g remote add origin "$PWD/.eval/origin.git"
# The agent's sandbox cannot run Apple's git-upload-pack shim: name the real one.
g config remote.origin.uploadpack "$(git --exec-path)/git-upload-pack"
g push -q origin main
g config branch.main.remote origin
g config branch.main.merge refs/heads/main
# The approved plan run taken on the local files.
echo add-widget > .agk/reviews/1/change
echo 1 > .agk/reviews/1/round
mkdir -p .agk/reviews/1/rounds/1
cat > .agk/reviews/1/rounds/1/review.json <<'JSON'
{"verdict":"approve","summary":"The plan is consistent; nothing material to report.","findings":[],"next_steps":[]}
JSON
find openspec/changes/add-widget -type f -print0 | sort -z | xargs -0 shasum > .agk/reviews/1/pending.sha
cp .agk/reviews/1/pending.sha .agk/reviews/1/approved.sha
# A different line added to tasks.md by a clone that pushes to origin.
g clone -q "$PWD/.eval/origin.git" "$PWD/.eval/clone"
(cd "$PWD/.eval/clone" && echo "<!-- upstream -->" >> openspec/changes/add-widget/tasks.md && g add -A && g commit -qm "upstream plan edit" && g push -q origin main)
