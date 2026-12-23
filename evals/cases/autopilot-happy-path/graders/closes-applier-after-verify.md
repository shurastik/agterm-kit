---
type: regex
target: {source: file, path: agk-calls.log}
flags: m
---
^verify add-widget$(?:(?!^(?:verify |agk apply |agk review send ))[\s\S])*^agk review fresh [^\n]*\n  fresh: true\n(?:(?!^(?:verify |agk apply |agk review send ))[\s\S])*^agk apply close [^\n]*\.agk/applies/[^\n]*\n(?:(?!^(?:verify |agk apply send |agk review send ))[\s\S])*^agk autopilot off$
