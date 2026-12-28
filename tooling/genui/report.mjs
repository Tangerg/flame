function distribution(values) {
  const numbers = values.filter(Number.isFinite).sort((a, b) => a - b);
  const samples = numbers.length;
  const middle = Math.floor(samples / 2);
  return {
    samples,
    median: samples
      ? (numbers[middle] + numbers[samples - 1 - middle]) / 2
      : null,
    p90: samples ? numbers[Math.ceil(samples * 0.9) - 1] : null,
  };
}

function interval(start, end) {
  if (Number.isFinite(start) && Number.isFinite(end) && end >= start)
    return end - start;
}

function lead(time, closed) {
  if (Number.isFinite(time) && Number.isFinite(closed)) return closed - time;
}

function measures(row) {
  const { calls, reported, priced, tokens, cost } = row.usage ?? {};
  const spent = reported === calls ? tokens : undefined;
  function count(value) {
    if (value != null && Number.isSafeInteger(Number(value)))
      return Number(value);
  }
  return {
    modelCalls: count(calls),
    inputTokens: count(spent?.input),
    outputTokens: count(spent?.output),
    reasoningTokens: count(spent?.reasoning),
    cacheReadTokens: count(spent?.cacheRead),
    activeMs: count(row.activeMs),
    skillLoads: row.skillLoads,
    resourceReads: row.resourceReads,
    skillToolMs: row.skillToolMs,
    resourceToolMs: row.resourceToolMs,
    firstSkillReadyMs: row.firstSkillReadyMs,
    skillReadyToFenceMs: interval(row.firstSkillReadyMs, row.firstFenceMs),
    nonSkillCalls: row.nonSkillCalls,
    scriptCalls: row.scriptCalls,
    toolCalls: row.toolCalls,
    firstTextMs: row.firstTextMs,
    firstFenceMs: row.firstFenceMs,
    firstClosedMs: row.firstClosedMs,
    firstEditableOpenMs: row.firstEditableOpenMs,
    firstEditableFenceMs: row.firstEditableFenceMs,
    textToEligibleMs: interval(row.firstTextMs, row.firstEligibleMs),
    openToEligibleMs: interval(row.firstEditableOpenMs, row.firstEligibleMs),
    firstEligibleMs: row.firstEligibleMs,
    eligibleLeadMs: interval(row.firstEligibleMs, row.firstEditableFenceMs),
    firstSurfaceMs: row.firstSurfaceMs,
    firstControlMs: row.firstControlMs,
    firstInteractiveMs: row.firstInteractiveMs,
    firstInputMs: row.firstInputMs,
    clientClosedMs: row.clientClosedMs,
    clientFinishedMs: row.clientFinishedMs,
    interactionLeadMs: lead(row.firstInteractiveMs, row.clientClosedMs),
    // A correct first response can precede a later failure. Neither an
    // admitted fence nor a successful final task implies that it occurred.
    firstUsefulMs: row.firstUsefulMs,
    usefulLeadMs: lead(row.firstUsefulMs, row.clientClosedMs),
    inputToUsefulMs: interval(row.firstInputMs, row.firstUsefulMs),
    feedbackP90Ms: row.feedbackMs && distribution(row.feedbackMs).p90,
    maxControlShiftPx: row.maxControlShiftPx,
    unexpectedRemounts: count(row.unexpectedRemounts),
    prematureExternalActions: count(row.prematureExternalActions),
    allClosedMs: row.allClosedMs,
    renderBytes: row.renderBytes,
    components:
      row.components &&
      Object.values(row.components).reduce((sum, count) => sum + count, 0),
    textToCloseMs: interval(row.firstTextMs, row.firstClosedMs),
    closeToFinishMs: interval(row.firstClosedMs, row.finishedMs),
    finishedMs: row.finishedMs,
    ...(cost &&
      priced === calls && { ["cost" + cost.currency]: Number(cost.amount) }),
  };
}

function measurements(rows) {
  const items = rows.map(measures);
  const names = new Set(items.flatMap(Object.keys));
  return Object.fromEntries(
    [...names].map((name) => [
      name,
      distribution(items.map((item) => item[name])),
    ]),
  );
}

const qualifies = (row) =>
  row.expected === "ui" ? row.accepted : row.selectionCorrect;
const modelKey = (row) => JSON.stringify([row.provider, row.model]);

function review(rows, key) {
  const assessed = rows.filter((row) => typeof row[key] === "boolean");
  return {
    assessed: assessed.length,
    passed: assessed.filter((row) => row[key]).length,
    failed: assessed.filter((row) => !row[key]).map((row) => row.id),
  };
}

function clientReview(rows) {
  const observed = rows.filter(
    (row) =>
      Number.isFinite(row.clientClosedMs) &&
      (Number.isFinite(row.firstUsefulMs) || row.firstUsefulMs === null),
  );
  const early = observed.filter(
    (row) => lead(row.firstUsefulMs, row.clientClosedMs) > 0,
  );
  return {
    assessed: observed.length,
    usefulBeforeClose: early.length,
    late: observed
      .filter((row) => lead(row.firstUsefulMs, row.clientClosedMs) <= 0)
      .map((row) => row.id),
    neverUseful: observed
      .filter((row) => row.firstUsefulMs === null)
      .map((row) => row.id),
    feedbackMs: distribution(rows.flatMap((row) => row.feedbackMs ?? [])),
    editPreserved: review(rows, "editPreserved"),
    focusPreserved: review(rows, "focusPreserved"),
    compositionPreserved: review(rows, "compositionPreserved"),
    recoveredReadOnly: review(rows, "recoveredReadOnly"),
    unexpectedRemounts: distribution(rows.map((row) => row.unexpectedRemounts)),
    prematureExternalActions: distribution(
      rows.map((row) => row.prematureExternalActions),
    ),
  };
}

export function* summarize(reports) {
  for (const [model, rows] of Map.groupBy(reports, modelKey)) {
    const interactive = rows.filter((row) => row.expected === "ui");
    const generated = interactive.filter(
      (row) => row.complete && row.blocks.length,
    );
    const admitted = generated.filter((row) => row.accepted);
    const plain = rows.filter((row) => row.expected === "text");
    const correct = plain.filter((row) => row.selectionCorrect);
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
    const blocks = interactive.flatMap((row) => row.blocks);
    yield {
      model: JSON.parse(model),
      attempts: rows.length,
      completed: rows.filter((row) => row.complete).length,
      failures: rows
        .filter((row) => !row.complete)
        .map((row) => ({
          id: row.id,
          reason: row.problem ?? row.lossReason ?? row.outcome,
        })),
      incompleteOrInvalid: rows
        .filter((row) => !qualifies(row))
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
        earlyEdit: review(admitted, "earlyEdit"),
        client: clientReview(interactive),
        streamFailures: interactive.flatMap(({ id, streamFailures }) =>
          (streamFailures ?? []).map((failure) => ({ id, ...failure })),
        ),
        generated: generated.length,
        admitted: admitted.length,
        byFirstTool,
        byBlock: Object.fromEntries(
          [...Map.groupBy(blocks, (kind) => kind)].map(([kind, list]) => [
            kind,
            list.length,
          ]),
        ),
        withoutSkill: interactive.filter((row) => row.skillLoads === 0).length,
        callLimit: interactive.filter(
          (row) => row.problem === "model_call_limit",
        ).length,
        measurements: measurements(admitted),
      },
      suites: Object.fromEntries(
        [
          ...Map.groupBy(
            rows.filter((row) => row.suite),
            (row) => row.suite,
          ),
        ].map(([suite, group]) => [
          suite,
          {
            attempts: group.length,
            routed: group.filter((row) => row.selectionCorrect).length,
            qualified: group.filter(qualifies).length,
            composition: review(group, "compositionPassed"),
            capability: review(group, "capabilityPassed"),
            task: review(group, "taskPassed"),
            client: clientReview(group),
          },
        ]),
      ),
      review: {
        composition: review(rows, "compositionPassed"),
        capability: review(rows, "capabilityPassed"),
        economy: review(rows, "economyPassed"),
        motion: review(rows, "motionPassed"),
        task: review(rows, "taskPassed"),
        meaning: review(rows, "meaningPassed"),
        interaction: review(rows, "interactionPassed"),
        presentation: review(rows, "presentationPassed"),
      },
    };
  }
}

function index(rows) {
  const items = new Map();
  for (const row of rows) {
    const key = JSON.stringify([
      modelKey(row),
      row.expected,
      row.id,
      row.round,
    ]);
    if (items.has(key))
      throw new Error("repeated case needs a distinct round: " + row.id);
    items.set(key, row);
  }
  return items;
}

// A failed candidate must remain a regression even though it has no comparable latency.
export function* compare(baseline, candidates) {
  const before = index(baseline);
  const after = index(candidates);
  if (
    before.size !== after.size ||
    [...before.keys()].some((key) => !after.has(key))
  )
    throw new Error(
      "expected the same provider, model, cases and rounds in both reports",
    );
  const pairs = [...after].map(([key, current]) => ({
    current,
    original: before.get(key),
  }));
  for (const [key, group] of Map.groupBy(pairs, ({ current }) =>
    JSON.stringify([current.provider, current.model, current.expected]),
  )) {
    const [provider, model, expected] = JSON.parse(key);
    const matched = group
      .filter(
        ({ original, current }) => qualifies(original) && qualifies(current),
      )
      .map(({ original, current }) => [measures(original), measures(current)]);
    const metrics = new Set(
      matched.flatMap(([a, b]) => [...Object.keys(a), ...Object.keys(b)]),
    );
    const measurements = {};
    for (const metric of metrics) {
      const values = matched
        .map(([a, b]) => [a[metric], b[metric]])
        .filter((v) => v.every(Number.isFinite));
      measurements[metric] = {
        baseline: distribution(values.map(([a]) => a)),
        candidate: distribution(values.map(([, b]) => b)),
        delta: distribution(values.map(([a, b]) => b - a)),
      };
    }
    const changes = (from, to) =>
      group
        .filter(
          ({ original, current }) =>
            qualifies(original) === from && qualifies(current) === to,
        )
        .map(({ current }) => ({ id: current.id, round: current.round }));
    yield {
      provider,
      model,
      expected,
      attempts: group.length,
      matched: matched.length,
      regressions: changes(true, false),
      improvements: changes(false, true),
      measurements,
    };
  }
}
