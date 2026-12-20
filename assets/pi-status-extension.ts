// agk's extension for a pi applier, written by `agk apply start`. Inside
// agterm it sets the companion's agent status: active when pi starts on a
// message, completed when pi has no automatic work left (retries and
// compaction included). Inside and outside agterm it reports every compaction
// pi completes to `agk apply hook compaction`, with the turns pi ended since
// the previous compaction, the summary's length and the last kickoff line pi
// received; when agk answers `stop` (a compaction loop) it aborts pi's current
// operation. It also watches every response for a generation loop: a clock
// that starts at the first streamed update of a response (and stops at the
// first tool call), a paragraph of at least 80 characters repeated three
// times, and a response cut off by the output cap (`stopReason` `length`);
// each rule reports itself to `agk apply hook generation` with the last
// 2000 characters of the response and aborts pi only when agk answers `stop`.
// It drops every assistant message whose `stopReason` is `aborted` from the
// messages pi sends to the model, so an aborted response never goes out as if
// it had happened. It registers the `/agk-fresh` command, which starts a new
// session of the pi applier for the run and sends it the kickoff line of the
// fresh round, and it reports the new session's id to `agk apply hook session`
// on `session_start`. Every failure is swallowed. It imports nothing at runtime.

import type { ExtensionAPI, ExtensionContext } from "@earendil-works/pi-coding-agent";

const agk = __AGK__;
const run = __AGK_RUN__;
const generationTimeout = __AGK_TIMEOUT__;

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

// A fresh prompt is, trimmed, exactly: <run>/rounds/<k>/prompt.md of this run,
// with a positive round number without leading zeros.
const freshPrefix = run + "/rounds/";
const freshSuffix = "/prompt.md";

function isFreshPrompt(text: string): boolean {
  const line = text.trim();
  if (!line.startsWith(freshPrefix) || !line.endsWith(freshSuffix)) return false;
  return /^[1-9]\d*$/.test(line.slice(freshPrefix.length, line.length - freshSuffix.length));
}

// Aborted responses are dropped from the messages pi sends to the model:
// a response aborted by a loop would otherwise go out as if it had happened.
function dropAborted(messages: Array<{ role: string; stopReason?: string }>): Array<{ role: string; stopReason?: string }> {
  return messages.filter((m) => !(m.role === "assistant" && m.stopReason === "aborted"));
}

interface GenerationResponse {
  start: number; // first streamed update of the response
  stream: string; // thinking and text deltas, in arrival order
  pending: string; // the paragraph in progress
  paragraphs: Map<string, number>; // whitespace-collapsed paragraph -> count
  fired: boolean; // a rule already reported this response
  toolStarted: boolean; // a tool call started; the clock is stopped
}

function newResponse(): GenerationResponse {
  return { start: Date.now(), stream: "", pending: "", paragraphs: new Map(), fired: false, toolStarted: false };
}

// The tail passed to the hook: the last 2000 characters of the response.
function tail(stream: string): string {
  return stream.slice(-2000);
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
  let response: GenerationResponse | null = null; // the response in progress

  async function fire(rule: string, ctx: ExtensionContext): Promise<void> {
    if (!response || response.fired) return;
    response.fired = true;
    try {
      const res = await pi.exec(
        agk,
        ["apply", "hook", "generation", run, rule, kickoff, tail(response.stream)],
        { timeout: 10_000 },
      );
      if (res.stdout.trim() === "stop") ctx.abort();
    } catch {
      // The report is advisory and must never stop pi's work.
    }
    // The response stays alive (fired stays true) until message_end: a response
    // that fired is not checked again, whatever the hook answered.
  }

  async function addDelta(delta: string, ctx: ExtensionContext): Promise<void> {
    if (!response) response = newResponse();
    response.stream += delta;
    response.pending += delta;
    let idx: number;
    while ((idx = response.pending.indexOf("\n\n")) !== -1) {
      const paragraph = response.pending.slice(0, idx);
      response.pending = response.pending.slice(idx + 2);
      const collapsed = paragraph.replace(/\s+/g, " ").trim();
      if (collapsed.length >= 80) {
        const n = (response.paragraphs.get(collapsed) || 0) + 1;
        response.paragraphs.set(collapsed, n);
        if (n === 3) {
          await fire("repeat", ctx);
          return;
        }
      }
    }
  }

  pi.on("context", (event) => {
    // An unchanged list keeps Ollama's cached prefix, so it is returned only
    // when something was dropped.
    const kept = dropAborted(event.messages as Array<{ role: string; stopReason?: string }>);
    if (kept.length === event.messages.length) return;
    return { messages: kept };
  });
  pi.on("session_start", (event, ctx) => {
    if (event.reason !== "new") return;
    const id = ctx.sessionManager.getSessionId();
    if (!id) return;
    try {
      pi.exec(agk, ["apply", "hook", "session", run, id], { timeout: 5_000 }).catch(() => {});
    } catch {
      // The record is advisory and must never stop pi's work.
    }
  });
  pi.registerCommand("agk-fresh", {
    description: "Start a fresh session for the run",
    handler: async (args, ctx) => {
      const prompt = args.trim();
      if (!isFreshPrompt(prompt)) return;
      await ctx.newSession({
        parentSession: ctx.sessionManager.getSessionFile(),
        withSession: (c) => c.sendUserMessage("Read " + prompt + " and follow it."),
      });
    },
  });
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
  pi.on("message_update", async (event, ctx) => {
    if (!response) response = newResponse();
    const ae = event.assistantMessageEvent;
    if (ae.type === "toolcall_start") {
      // the timeout clock stops for good at the first tool call of the response
      response.toolStarted = true;
    } else if (ae.type === "thinking_delta" || ae.type === "text_delta") {
      await addDelta(ae.delta, ctx);
    }
    if (!response || response.fired || response.toolStarted) return;
    if (Date.now() - response.start >= generationTimeout * 1000) {
      await fire("timeout", ctx);
    }
  });
  pi.on("message_end", async (event, ctx) => {
    if (!response) return;
    if (event.message && event.message.stopReason === "length" && !response.fired) {
      await fire("length", ctx);
    }
    response = null;
  });
}
