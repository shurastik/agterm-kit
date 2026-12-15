// agk's extension for a pi applier, written by `agk apply start`. Inside
// agterm it sets the companion's agent status: active when pi starts on a
// message, completed when pi has no automatic work left (retries and
// compaction included). Inside and outside agterm it reports every compaction
// pi completes to `agk apply hook compaction`, with the turns pi ended since
// the previous compaction, the summary's length and the last kickoff line pi
// received; when agk answers `stop` (a compaction loop) it aborts pi's current
// operation. Every failure is swallowed. It imports nothing at runtime.

import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

const agk = __AGK__;
const run = __AGK_RUN__;

// A kickoff line is, trimmed, exactly: Read <run>/rounds/<k>/prompt.md and follow it.
// with this run's directory and a positive round number without leading zeros,
// the line `agk apply hook compaction` accepts.
const kickoffPrefix = "Read " + run + "/rounds/";
const kickoffSuffix = "/prompt.md and follow it.";

function isKickoff(text: string): boolean {
  const line = text.trim();
  if (!line.startsWith(kickoffPrefix) || !line.endsWith(kickoffSuffix)) return false;
  return /^[1-9]\d*$/.test(line.slice(kickoffPrefix.length, line.length - kickoffSuffix.length));
}

export default function (pi: ExtensionAPI) {
  async function report(state: string): Promise<void> {
    if (!process.env.AGTERM_SESSION_ID) return;
    try {
      await pi.exec(agk, ["review", "hook", state], { timeout: 5_000 });
    } catch {
      // The status is advisory and must never stop pi's work.
    }
  }

  let turns = 0; // turns ended since the previous compaction
  let kickoff = ""; // the last kickoff line pi received

  pi.on("agent_start", () => report("active"));
  pi.on("agent_settled", () => report("completed"));
  pi.on("input", (event) => {
    if (isKickoff(event.text)) kickoff = event.text;
  });
  pi.on("turn_end", () => {
    turns++;
  });
  pi.on("session_compact", async (event, ctx) => {
    const ended = turns;
    turns = 0;
    try {
      const summary = event.compactionEntry.summary;
      const res = await pi.exec(
        agk,
        ["apply", "hook", "compaction", run, String(ended), String(summary.length), kickoff],
        { timeout: 10_000 },
      );
      if (res.stdout.trim() === "stop") ctx.abort();
    } catch {
      // The report is advisory and must never stop pi's work.
    }
  });
}
