import { createReadStream } from "node:fs";
import { createInterface } from "node:readline";
import { markdownFences } from "../../apps/web/src/features/chat/message/ui/markdown/markdownFences.ts";
import { cases } from "./cases.mjs";
import { compare, summarize } from "./report.mjs";

const [mode, id, edits] = process.argv.slice(2);
const task = cases.find(([key]) => key === id);
if (mode === "--list") {
  for (const [key, expected, , , setup] of cases)
    console.log([key, expected, setup].filter(Boolean).join("\t"));
} else if (
  mode === "--summary" ||
  (["--compare", "--compare-history"].includes(mode) && id)
) {
  async function reports(input) {
    const rows = [];
    for await (const line of createInterface({ input }))
      rows.push(JSON.parse(line));
    if (!rows.length) throw new Error("expected evaluation results");
    return rows;
  }
  const current = await reports(process.stdin);
  const compareRows =
    mode === "--compare-history"
      ? (await import("./history.mjs")).compareHistory
      : compare;
  const output =
    mode === "--summary"
      ? summarize(current)
      : compareRows(await reports(createReadStream(id)), current);
  for (const row of output) console.log(JSON.stringify(row));
} else if (task && mode === "--prompt") {
  console.log(task[2]);
} else if (task && (mode === "--score" || mode === "--replay")) {
  console.log(JSON.stringify(await score(task, mode === "--score")));
} else {
  throw new Error(
    "Use --list, --prompt ID, --score ID, --replay ID [EDITS], --summary, --compare BASELINE or --compare-history BASELINE",
  );
}

async function score([id, expected, prompt, review, , suite], timed) {
  const started = performance.now();
  const elapsed = () => Math.round(performance.now() - started);
  const arrivals = new Map();
  let firstSkillReadyMs;
  let snapshot;
  let finishedMs;
  for await (const line of createInterface({ input: process.stdin })) {
    const event = JSON.parse(line);
    if (event.type === "run.snapshot") {
      if (snapshot && snapshot.runId !== event.runId)
        throw new Error("expected one CLI run per evaluation");
      snapshot = event;
      finishedMs = elapsed();
      if (
        firstSkillReadyMs === undefined &&
        event.transcript?.some(
          ({ runId, tool }) =>
            runId === event.runId && skillTool(tool, "load_skill"),
        )
      )
        firstSkillReadyMs = finishedMs;
    } else if (
      event.type === "session.preview" &&
      event.preview.channel === "text"
    ) {
      const { previewId, itemId, block, offset, text } = event.preview;
      const entry = arrivals.get(itemId) ?? {
        previewId,
        block,
        bytes: 0,
        parts: [],
      };
      // Missing or replaced fragments cannot establish response timing.
      if (
        entry.block !== block ||
        entry.previewId !== previewId ||
        String(entry.bytes) !== offset
      )
        entry.gap = true;
      entry.bytes += Buffer.byteLength(text);
      entry.length = (entry.length ?? 0) + text.length;
      entry.parts.push({ text, through: entry.length, ms: elapsed() });
      arrivals.set(itemId, entry);
    } else if (
      event.type === "session.previewEnd" &&
      event.previewEnd.reason !== "settled"
    ) {
      arrivals.delete(event.previewEnd.itemId);
    }
  }
  if (!snapshot)
    throw new Error("expected flame run --output-format streaming-json");
  const { catalog } = await import("../../plugins/genui/contracts/catalog.ts");
  const { declaresEdit, diagnostic, ExpressBlock, validateBlock } =
    await import("../../plugins/genui/contracts/express.ts");
  const { sessionId, runId, outcome, status, runs, transcript } = snapshot;
  const run = runs.find((run) => run.id === runId);
  const records = transcript.filter((block) => block.runId === runId);
  if (!records.some((block) => block.kind === "user" && block.text === prompt))
    throw new Error("the committed prompt does not match this task");
  const responses = records.filter(
    (block) => block.kind === "assistant" && block.text,
  );
  const history = timed
    ? undefined
    : await (await import("./history.mjs")).history(responses, edits);
  const complete =
    status === "finished" &&
    outcome?.kind === "completed" &&
    responses.length > 0 &&
    responses.every((block) => block.status === "completed");
  const blocks = [];
  const components = new Map();
  let renderBytes = 0;
  let lastClosedMs;
  let firstTextMs;
  let firstClosedMs;
  let firstEditableOpenMs;
  let firstEditableFenceMs;
  let firstEligibleMs;
  let earlyEdit;
  const streamFailures = [];
  const capabilities = [];
  let firstFenceMs;
  for (const response of responses) {
    const entry = arrivals.get(response.id);
    const parts =
      entry &&
      !entry.gap &&
      entry.parts.map((part) => part.text).join("") === response.text
        ? entry.parts
        : [];
    if (response === responses[0])
      firstTextMs = parts.find((part) => part.text.trim())?.ms;
    for (const fence of markdownFences(response.text)) {
      if (fence.language !== "a2ui") continue;
      if (!blocks.length)
        firstFenceMs = parts.find((part) => part.through >= fence.body)?.ms;
      const source = response.text.slice(fence.body, fence.close?.start);
      renderBytes += Buffer.byteLength(source);
      if (!fence.close) {
        blocks.push("incomplete");
        continue;
      }
      let block;
      try {
        block = validateBlock(source, catalog);
      } catch (cause) {
        blocks.push(diagnostic(cause).kind);
        continue;
      }
      history?.capture(blocks.length + 1, block.surface);
      for (const name of block.components)
        components.set(name, (components.get(name) ?? 0) + 1);
      lastClosedMs = parts.find((part) => part.through >= fence.close.end)?.ms;
      if (!blocks.includes("accepted")) firstClosedMs = lastClosedMs;
      const firstEdit =
        block.capabilities.has("edit") &&
        !capabilities.some((set) => set.has("edit"));
      if (firstEdit) {
        firstEditableOpenMs = parts.find(
          (part) => part.through >= fence.body,
        )?.ms;
        firstEditableFenceMs = lastClosedMs;
      }
      capabilities.push(block.capabilities);
      blocks.push("accepted");
      if (!parts.length) continue;

      // Replay the actual delivery boundaries only after timing collection.
      // Eligibility says nothing about a painted, visible or enabled input.
      const stream = new ExpressBlock();
      try {
        for (const { through, ms } of parts) {
          if (through <= fence.body) continue;
          if (through >= fence.close.end) break;
          const prefix = source.slice(0, through - fence.body);
          stream.update(prefix, false, (surface, _through, bindings) => {
            if (!firstEdit || earlyEdit || !bindings) return;
            for (const id of bindings.ready.keys()) {
              const component = surface.componentsModel.get(id);
              if (!component || !declaresEdit(component)) continue;
              firstEligibleMs = ms;
              earlyEdit = true;
              break;
            }
          });
        }
        stream.update(source, true, (surface) => {
          if (history && !history.matches(blocks.length, surface))
            streamFailures.push({ block: blocks.length, kind: "semantics" });
        });
        if (firstEdit) earlyEdit ??= false;
      } catch (error) {
        streamFailures.push({
          block: blocks.length,
          kind: diagnostic(error).kind,
        });
      }
    }
  }
  const tools = records.flatMap(({ tool }) => (tool ? [tool] : []));
  const first = tools[0];
  const firstTool = !first
    ? "none"
    : first.name === "load_skill" && first.arguments?.name === "flame-genui"
      ? "flame-genui"
      : [
            "shell",
            "run_script",
            "grep",
            "search_tools",
            "read_skill_resource",
          ].includes(first.name)
        ? first.name
        : "other";
  const loads = tools.filter((tool) => skillTool(tool, "load_skill"));
  const resources = tools.filter((tool) =>
    skillTool(tool, "read_skill_resource"),
  );
  const accepted =
    complete &&
    blocks.length > 0 &&
    blocks.every((value) => value === "accepted");
  return {
    id,
    suite: suite?.name,
    renderBytes,
    components: Object.fromEntries(components),
    ...(suite?.capability && {
      requiredCapability: suite.capability,
      capabilityPassed:
        accepted && capabilities.every((set) => set.has(suite.capability)),
    }),
    ...(suite?.blocks !== undefined && {
      expectedBlocks: suite.blocks,
      compositionPassed: accepted && blocks.length === suite.blocks,
    }),
    sessionId,
    runId,
    provider: run?.provider,
    model: run?.model,
    outcome: outcome?.kind ?? status,
    problem: outcome?.problem?.code,
    lossReason: outcome?.lossReason,
    complete,
    expected,
    selectionCorrect: complete && (expected === "ui") === blocks.length > 0,
    blocks,
    history: history?.result(blocks.length),
    ...(earlyEdit !== undefined && { earlyEdit }),
    ...(streamFailures.length && { streamFailures }),
    accepted,
    toolCalls: tools.length,
    nonSkillCalls: tools.filter(
      ({ name }) => name !== "load_skill" && name !== "read_skill_resource",
    ).length,
    scriptCalls: tools.filter(
      ({ name }) => name === "run_script" || name === "shell",
    ).length,
    firstTool,
    firstToolCanceled: first?.status === "canceled",
    skillLoads: loads.length,
    resourceReads: resources.length,
    skillToolMs: toolDuration(loads),
    resourceToolMs: toolDuration(resources),
    resourceErrors: tools.filter(
      (tool) => tool.name === "read_skill_resource" && tool.status !== "ok",
    ).length,
    canceledTools: tools.filter((tool) => tool.status === "canceled").length,
    usage: snapshot.usage,
    activeMs: snapshot.activeMs,
    ...(timed && {
      firstSkillReadyMs,
      firstTextMs,
      firstFenceMs,
      firstClosedMs,
      firstEditableOpenMs,
      firstEditableFenceMs,
      firstEligibleMs,
      allClosedMs: accepted ? lastClosedMs : undefined,
      finishedMs,
    }),
    review,
  };
}

function skillTool(tool, name) {
  return (
    tool?.name === name &&
    tool.status === "ok" &&
    tool.arguments?.name === "flame-genui"
  );
}

// Snapshot arrival includes transport and model time. Use only the
// Runtime's own tool timestamps for the execution costs.
function toolDuration(tools) {
  if (!tools.length) return;
  let total = 0;
  for (const tool of tools) {
    const ms = Date.parse(tool.finishedAt) - Date.parse(tool.startedAt);
    if (!Number.isFinite(ms) || ms < 0) return;
    total += ms;
  }
  return total;
}
