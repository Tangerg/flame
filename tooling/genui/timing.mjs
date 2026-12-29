// Use Runtime time for execution intervals. An output chunk from the provider
// can be reasoning or a tool request. Only client observations time visible text.
function elapsed(start, end) {
  const ms = Date.parse(end) - Date.parse(start);
  if (Number.isFinite(ms) && ms >= 0) return ms;
}

export function modelTiming(report, trajectory) {
  const { sessionId, runId } = report;
  const run = trajectory.runs.find(({ id }) => id === runId);
  if (
    !run ||
    sessionId !== trajectory.sessionId ||
    sessionId !== run.sessionId ||
    run.historyId !== trajectory.historyId ||
    (report.historyId !== undefined && report.historyId !== run.historyId) ||
    (report.effort !== undefined &&
      report.effort !== run.model.reasoningEffort) ||
    run.model.provider !== report.provider ||
    run.model.model !== report.model
  )
    throw new Error("expected the evaluated Run in its original trajectory");
  const calls = trajectory.calls
    .filter((call) => call.runId === runId)
    .map((call) => ({
      use: call.use,
      state: call.state,
      startMs: elapsed(run.createdAt, call.startedAt),
      durationMs: elapsed(call.startedAt, call.endedAt),
      firstOutputMs: call.firstOutputMs,
      input: call.tokens?.input,
      reasoning: call.tokens?.reasoning,
      output: call.tokens?.output,
      cacheRead: call.tokens?.cacheRead,
    }))
    .sort((a, b) => a.startMs - b.startMs);
  const interaction = calls.filter((call) => call.use === "interaction");
  const first = interaction[0];
  const last = interaction.at(-1);
  return {
    effort: run.model.reasoningEffort,
    modelRounds: calls,
    runToModelMs: first?.startMs,
    firstModelOutputMs: first?.firstOutputMs,
    lastModelStartMs: last?.startMs,
    lastModelOutputMs: last?.firstOutputMs,
  };
}

export function skillTool(tool, name) {
  return (
    tool?.name === name &&
    tool.status === "ok" &&
    tool.arguments?.name === "flame-genui"
  );
}

function toolDuration(tools) {
  if (!tools.length) return;
  let total = 0;
  for (const tool of tools) {
    const ms = elapsed(tool.startedAt, tool.finishedAt);
    if (ms === undefined) return;
    total += ms;
  }
  return total;
}

export function skillTiming(tools) {
  const loads = tools.filter((tool) => skillTool(tool, "load_skill"));
  const resources = tools.filter((tool) =>
    skillTool(tool, "read_skill_resource"),
  );
  const pages = resources.map((tool) => tool.arguments.path);
  // A missing argument cannot establish that the same page was read twice.
  const distinct = pages.every((path) => typeof path === "string" && path)
    ? new Set(pages).size
    : undefined;
  return {
    skillLoads: loads.length,
    resourceReads: resources.length,
    distinctResources: distinct,
    repeatReads: distinct === undefined ? undefined : pages.length - distinct,
    skillToolMs: toolDuration(loads),
    resourceToolMs: toolDuration(resources),
    betweenReadsMs: resources
      .slice(1)
      .map((tool, index) =>
        elapsed(resources[index].finishedAt, tool.startedAt),
      ),
  };
}
