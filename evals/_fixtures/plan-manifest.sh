#!/bin/bash
# The plan checksum manifest of a change, as agk-propose and agk-autopilot take
# it, run from the repository root: the scaffolds write an approved run's
# pending.sha with it. test.sh checks that it is the skills' own command.
#   plan-manifest.sh <change>
set -euo pipefail
c="${1:?usage: plan-manifest.sh <change>}"
{ find "openspec/changes/$c" -type f; find "openspec/changes/$c/specs" -name spec.md -type f 2>/dev/null | sed "s|^openspec/changes/$c/|openspec/|"; } | sort | while read -r f; do if [ -f "$f" ]; then shasum "$f"; else echo "absent  $f"; fi; done
