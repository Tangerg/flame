import { createInterface } from "node:readline";
import { markdownFences } from "../../apps/web/src/features/chat/message/ui/markdown/markdownFences.ts";
import { cases } from "./cases.mjs";

const [mode, id] = process.argv.slice(2);
const task = cases.find(([key]) => key === id);
if (mode === "--list") {
  for (const [key, expected, , , setup] of cases)
    console.log([key, expected, setup].filter(Boolean).join("\t"));
} else if (mode === "--summary") {
  const reports = [];
  for await (const line of createInterface({ input: process.stdin }))
    reports.push(JSON.parse(line));
  if (!reports.length) throw new Error("expected evaluation results");
  function median(values) {
    const numbers = values.filter(Number.isFinite).sort((a, b) => a - b);
    const middle = Math.floor(numbers.length / 2);
    return {
      samples: numbers.length,
      median: numbers.length
        ? (numbers[middle] + numbers[numbers.length - 1 - middle]) / 2
        : null,
    };
  }

  function measurements(rows) {
    const complete = rows.filter(
      (row) => row.usage?.completeness === "complete",
    );
    function usage(field) {
      return median(
        complete.map((row) => {
          const value = row.usage[field];
          const number = Number(value);
          return value != null && Number.isSafeInteger(number) ? number : null;
        }),
      );
    }
    return {
      modelSteps: usage("steps"),
      inputTokens: usage("input"),
      outputTokens: usage("output"),
      resourceReads: median(rows.map((row) => row.resourceReads)),
      firstTextMs: median(rows.map((row) => row.firstTextMs)),
      firstClosedMs: median(rows.map((row) => row.firstClosedMs)),
      firstUsefulMs: median(
        rows.map((row) =>
          row.taskPassed === true ? row.firstUsefulMs : undefined,
        ),
      ),
      textToCloseMs: median(
        rows.map((row) => row.firstClosedMs - row.firstTextMs),
      ),
      closeToFinishMs: median(
        rows.map((row) => row.finishedMs - row.firstClosedMs),
      ),
      finishedMs: median(rows.map((row) => row.finishedMs)),
    };
  }

  for (const [model, rows] of Map.groupBy(reports, (report) =>
    JSON.stringify([report.provider, report.model]),
  )) {
    const interactive = rows.filter((row) => row.expected === "ui");
    const generated = interactive.filter(
      (row) => row.complete && row.blocks.length,
    );
    const admitted = generated.filter((row) => row.accepted);
    const plain = rows.filter((row) => row.expected === "text");
    const correct = plain.filter((row) => row.selectionCorrect);
    const reviewed = rows.filter((row) => typeof row.taskPassed === "boolean");
    const byFirstTool = Object.fromEntries(
      [...Map.groupBy(interactive, (row) => row.firstTool)].map(
        ([tool, group]) => [
          tool,
          {
            attempts: group.length,
            canceled: group.filter((row) => row.firstToolCanceled).length,
            admitted: group.filter((row) => row.accepted).length,
          },
        ],
      ),
    );
    console.log(
      JSON.stringify({
        model: JSON.parse(model),
        attempts: rows.length,
        completed: rows.filter((row) => row.complete).length,
        failures: rows
          .filter((row) => !row.complete)
          .map((row) => ({ id: row.id, reason: row.problem ?? row.outcome })),
        incompleteOrInvalid: rows
          .filter((row) =>
            row.expected === "ui" ? !row.accepted : !row.selectionCorrect,
          )
          .map((row) => row.id),
        canceledTools: rows.reduce((sum, row) => sum + row.canceledTools, 0),
        resourceErrors: rows.reduce((sum, row) => sum + row.resourceErrors, 0),
        text: {
          attempts: plain.length,
          correct: correct.length,
          measurements: measurements(correct),
        },
        interactive: {
          attempts: interactive.length,
          generated: generated.length,
          admitted: admitted.length,
          byFirstTool,
          withoutSkill: interactive.filter((row) => row.skillLoads === 0)
            .length,
          callLimit: interactive.filter(
            (row) => row.problem === "model_call_limit",
          ).length,
          measurements: measurements(admitted),
        },
        review: {
          assessed: reviewed.length,
          passed: reviewed.filter((row) => row.taskPassed).length,
        },
      }),
    );
  }
} else if (task && mode === "--prompt") {
  console.log(task[2]);
} else if (task && (mode === "--score" || mode === "--replay")) {
  console.log(JSON.stringify(await score(task, mode === "--score")));
} else {
  throw new Error(
    "Use --list, --prompt ID, --score ID, --replay ID or --summary",
  );
}

async function score([id, expected, prompt, review], timed) {
  const started = performance.now();
  const elapsed = () => Math.round(performance.now() - started);
  const arrivals = new Map();
  let snapshot;
  let finishedMs;
  for await (const line of createInterface({ input: process.stdin })) {
    const event = JSON.parse(line);
    if (event.type === "run.snapshot") {
      if (snapshot && snapshot.runId !== event.runId)
        throw new Error("expected one CLI run per evaluation");
      snapshot = event;
      finishedMs = elapsed();
    } else if (
      timed &&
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
  const { diagnostic, validateBlock } =
    await import("../../plugins/genui/contracts/express.ts");
  const { sessionId, runId, outcome, status, runs, transcript, usage } =
    snapshot;
  const run = runs.find((run) => run.id === runId);
  const records = transcript.filter((block) => block.runId === runId);
  if (!records.some((block) => block.kind === "user" && block.text === prompt))
    throw new Error("the committed prompt does not match this task");
  const responses = records.filter(
    (block) => block.kind === "assistant" && block.text,
  );
  const complete =
    status === "finished" &&
    outcome?.kind === "completed" &&
    responses.length > 0 &&
    responses.every((block) => block.status === "completed");
  const blocks = [];
  let firstTextMs;
  let firstClosedMs;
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
      if (!fence.close) {
        blocks.push("incomplete");
        continue;
      }
      try {
        validateBlock(
          response.text.slice(fence.body, fence.close.start),
          catalog,
        );
        if (!blocks.includes("accepted"))
          firstClosedMs = parts.find(
            (part) => part.through >= fence.close.end,
          )?.ms;
        blocks.push("accepted");
      } catch (cause) {
        blocks.push(diagnostic(cause).kind);
      }
    }
  }
  const tools = records.flatMap(({ tool }) => (tool ? [tool] : []));
  const first = tools[0];
  const firstTool = !first
    ? "none"
    : first.name === "load_skill" && first.arguments?.name === "flame-genui"
      ? "flame-genui"
      : ["shell", "search_tools", "read_skill_resource"].includes(first.name)
        ? first.name
        : "other";
  const loaded = (name) =>
    tools.filter(
      (tool) =>
        tool.name === name &&
        tool.status === "ok" &&
        tool.arguments?.name === "flame-genui",
    ).length;
  return {
    id,
    sessionId,
    runId,
    provider: run?.provider,
    model: run?.model,
    outcome: outcome?.kind ?? status,
    problem: outcome?.problem?.code,
    complete,
    expected,
    selectionCorrect: complete && (expected === "ui") === blocks.length > 0,
    blocks,
    accepted:
      complete &&
      blocks.length > 0 &&
      blocks.every((value) => value === "accepted"),
    firstTool,
    firstToolCanceled: first?.status === "canceled",
    skillLoads: loaded("load_skill"),
    resourceReads: loaded("read_skill_resource"),
    resourceErrors: tools.filter(
      (tool) => tool.name === "read_skill_resource" && tool.status !== "ok",
    ).length,
    canceledTools: tools.filter((tool) => tool.status === "canceled").length,
    usage,
    ...(timed && { firstTextMs, firstClosedMs, finishedMs }),
    review,
  };
}
