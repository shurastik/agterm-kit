// agk's status extension for a pi applier, written by `agk apply start`. It
// sets the companion's agent status in agterm: active when pi starts on a
// message, completed when pi has no automatic work left (retries and
// compaction included). It imports nothing at runtime.

import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

const agk = __AGK__;

export default function (pi: ExtensionAPI) {
  async function report(state: string): Promise<void> {
    if (!process.env.AGTERM_SESSION_ID) return;
    try {
      await pi.exec(agk, ["review", "hook", state], { timeout: 5_000 });
    } catch {
      // The status is advisory and must never stop pi's work.
    }
  }

  pi.on("agent_start", () => report("active"));
  pi.on("agent_settled", () => report("completed"));
}
