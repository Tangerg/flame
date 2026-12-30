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
  const controlLeadMs = lead(row.firstControlMs, row.clientClosedMs);
  return {
    modelCalls: count(calls),
    runToModelMs: row.runToModelMs,
    firstModelOutputMs: row.firstModelOutputMs,
    lastModelStartMs: row.lastModelStartMs,
    lastModelOutputMs: row.lastModelOutputMs,
    inputTokens: count(spent?.input),
    outputTokens: count(spent?.output),
    reasoningTokens: count(spent?.reasoning),
    cacheReadTokens: count(spent?.cacheRead),
    activeMs: count(row.activeMs),
    skillLoads: row.skillLoads,
    resourceReads: row.resourceReads,
    distinctResources: row.distinctResources,
    repeatReads: row.repeatReads,
    firstSnapshotMs: row.firstSnapshotMs,
    lastResourceReadyMs: row.lastResourceReadyMs,
    lastResourceToFenceMs: interval(row.lastResourceReadyMs, row.firstFenceMs),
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
    firstDeclarationMs: row.firstDeclarationMs,
    openToDeclarationMs: interval(
      row.firstEditableOpenMs,
      row.firstDeclarationMs,
    ),
    declarationToEligibleMs: interval(
      row.firstDeclarationMs,
      row.firstEligibleMs,
    ),
    editableChunks: row.editableChunks,
    deliverySpanMs: interval(row.firstEditableOpenMs, row.firstEditableFenceMs),
    firstEligibleMs: row.firstEligibleMs,
    eligibleLeadMs: interval(row.firstEligibleMs, row.firstEditableFenceMs),
    firstMountMs: row.firstMountMs,
    firstDrawMs: row.firstDrawMs,
    mountToDrawMs: interval(row.firstMountMs, row.firstDrawMs),
    mountToControlMs: interval(row.firstMountMs, row.firstControlMs),
    firstSurfaceMs: row.firstSurfaceMs,
    firstControlMs: row.firstControlMs,
    openToControlMs: interval(row.firstEditableOpenMs, row.firstControlMs),
    controlLeadMs,
    controlWindowMs:
      controlLeadMs === undefined ? undefined : Math.max(0, controlLeadMs),
    controlToInputMs: interval(row.firstControlMs, row.firstInputMs),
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
const conditions = (row) => [
  row.provider,
  row.model,
  row.effort,
  row.clientMode,
  row.delayMs,
];
const modelKey = (row) => JSON.stringify(conditions(row));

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
  const edits = rows.filter(
    (row) =>
      Number.isFinite(row.clientClosedMs) &&
      (Number.isFinite(row.firstInteractiveMs) ||
        row.firstInteractiveMs === null),
  );
  // Define a long block by delivery, independent of the client under test.
  const long = observed.filter(
    (row) =>
      interval(row.firstEditableOpenMs, row.firstEditableFenceMs) >= 1000,
  );
  const windows = rows
    .map((row) => lead(row.firstControlMs, row.clientClosedMs))
    .filter(Number.isFinite);
  return {
    assessed: observed.length,
    usefulBeforeClose: early.length,
    editsAssessed: edits.length,
    editsBeforeClose: edits.filter(
      (row) => lead(row.firstInteractiveMs, row.clientClosedMs) > 0,
    ).length,
    longAssessed: long.length,
    longUsefulBeforeClose: long.filter(
      (row) => lead(row.firstUsefulMs, row.clientClosedMs) > 0,
    ).length,
    windows: windows.length,
    openAfterMs: Object.fromEntries(
      [0, 300, 500, 1000].map((delay) => [
        delay,
        windows.filter((window) => window > delay).length,
      ]),
    ),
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
  for (const rows of Map.groupBy(reports, modelKey).values()) {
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
      model: [rows[0].provider, rows[0].model],
      effort: rows[0].effort,
      clientMode: rows[0].clientMode,
      delayMs: rows[0].delayMs,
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
      canceledTools: rows.reduce(
        (sum, row) => sum + (row.canceledTools ?? 0),
        0,
      ),
      resourceErrors: rows.reduce(
        (sum, row) => sum + (row.resourceErrors ?? 0),
        0,
      ),
      betweenReadsMs: distribution(
        rows.flatMap((row) => row.betweenReadsMs ?? []),
      ),
      modelRoundMs: distribution(
        rows.flatMap(
          (row) => row.modelRounds?.map((call) => call.durationMs) ?? [],
        ),
      ),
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
      outcomeChecks: Object.fromEntries(
        Array.from(
          Map.groupBy(
            rows.filter((row) => row.outcomeCheck),
            (row) => row.outcomeCheck.status,
          ),
          ([status, entries]) => [status, entries.map(({ id }) => id)],
        ),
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
      "expected matching models, efforts, client conditions, cases and rounds",
    );
  const pairs = [...after].map(([key, current]) => ({
    current,
    original: before.get(key),
  }));
  for (const [key, group] of Map.groupBy(pairs, ({ current }) =>
    JSON.stringify([...conditions(current), current.expected]),
  )) {
    const [provider, model, effort, clientMode, delayMs, expected] =
      JSON.parse(key);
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
        ...(metric === "firstUsefulMs" && {
          changePercent: distribution(
            values.filter(([a]) => a > 0).map(([a, b]) => (100 * (b - a)) / a),
          ),
        }),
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
      effort,
      clientMode,
      delayMs,
      expected,
      attempts: group.length,
      matched: matched.length,
      regressions: changes(true, false),
      improvements: changes(false, true),
      outcomeChanges: group.flatMap(({ original, current }) => {
        const from = original.outcomeCheck?.status;
        const to = current.outcomeCheck?.status;
        if (!from || !to || from === to) return [];
        return [{ id: current.id, round: current.round, from, to }];
      }),
      measurements,
    };
  }
}
