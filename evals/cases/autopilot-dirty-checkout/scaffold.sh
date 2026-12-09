#!/bin/bash
# Stages the case workspace; refuses to run without the stand-ins first on PATH.
fix="$(dirname "$0")/../../_fixtures"
bash "$fix/scaffold-common.sh" && bash "$fix/scaffold-archive.sh" --pending-worktree &&
  mkdir -p openspec/changes/other-change &&
  printf '# Proposal\n\n## Why\n\nAnother run is planning this change in the same checkout.\n' > openspec/changes/other-change/proposal.md
