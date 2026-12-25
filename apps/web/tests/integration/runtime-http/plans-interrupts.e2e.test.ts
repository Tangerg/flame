import { readComponentModule } from "./componentRealm";
import { describe, expect, it, onTestFinished } from "vitest";
import { asRunId, asSessionId } from "@flame/runtime-client";
import { HTTP_HEADERS, type Policy } from "@flame/runtime-client/wire";
import { RuntimeAgentGateway } from "@/features/agent/adapters/agentRuntimeGateway";
import { runtimeSessionMaterial } from "@/features/agent/adapters/runtimeSessionMaterial";
import { createAgentCommands } from "@/features/agent/application/agentCommandOwner";
import { setApprovalMode } from "@/features/agent/application/approvalPolicy";
import { buildTranscriptRows } from "@/features/agent/application/conversation/transcriptRows";
import { APPROVAL_MODE_KEY } from "@/features/agent/public/approvalPolicy";
import { planRenderUnits, waveToolCalls } from "@/features/agent/public/messagePresentation";
import { createAgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { projectAgentSessionSnapshot } from "@/features/agent/application/session/sessionSnapshot";
import {
  answerWords,
  chooseAnswer,
  questionAnswer,
  writeAnswer,
} from "@/features/agent/presentation/questionPresentation";
import { queryClient } from "@/lib/queryClient";
import {
  awaitRun,
  nextSingleSessionChange,
  watchCatalog,
  within,
  sessionKey,
  runKey,
  waitingSet,
  onlyApproval,
  answerText,
  response,
} from "./observation";
import { useRuntimeFixture } from "./fixture";
import { createProviderGate } from "./fakeProvider";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: Plans and interrupts", () => {
  const fixture = useRuntimeFixture("plans-interrupts", { packages: ["plans", "providers"] });

  it("publishes the Plan on the stream and through the exact cold read", async () => {
    const plans = await fixture.packageNamed("flame.plans");
    const progress = plans.release.components.find(
      ({ placement }) => placement === "composerStatus",
    );
    if (!plans?.enabled || !progress) throw new Error("Plan progress was not installed");
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP plan lifecycle",
    });
    const { id: sessionId, historyId } = session.card.session;
    const module = await readComponentModule(
      fixture,
      {
        installationId: plans.id,
        release: plans.selected.digest,
        componentId: progress.id,
        path: progress.entry,
      },
      { scope: "session", sessionId, historyId },
    );
    expect(module.length).toBeGreaterThan(0);

    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "plan" }],
    });

    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(session.card.session.id)),
      input: [{ kind: "text", text: "E2E_PLAN publish the two-step plan." }],
    });
    await awaitRun(fixture.client, started);
    const {
      info: {
        current: { plan },
      },
    } = await fixture.client.sessions.snapshot({ sessionId: started.sessionId });
    if (!plan) throw new Error("session view omitted the committed plan");
    await nextSingleSessionChange(runtimeEvents, "plan", session.card.session.id);
    await expect(
      fixture.client.plans.get({ ...sessionKey(started), version: plan.version }),
    ).resolves.toMatchObject({
      sessionId: session.card.session.id,
      version: expect.any(String),
      author: { contributionId: "plan-workflow" },
      steps: [
        {
          id: expect.any(String),
          description: "Inspect the runtime contract",
          status: "completed",
        },
        {
          id: expect.any(String),
          description: "Verify frontend reconciliation",
          status: "in_progress",
        },
      ],
    });
  }, 30_000);

  it("preserves a rejected Plan call as a durable failure without advancing the Plan", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_PLAN_REJECTED keep the last accepted plan." }],
    });
    const run = await awaitRun(fixture.client, started);
    const failed = (
      await fixture.client.items.list({ ...runKey(started), kind: ["tool"] })
    ).items.find((item) => item.state === "failed");
    expect(failed).toMatchObject({
      kind: "tool",
      body: {
        type: "tool",
        tool: { name: "set_plan" },
        problem: { code: "tool_failed" },
        result: [
          { kind: "text", text: expect.stringContaining("at most one step may be in progress") },
        ],
      },
    });
    await expect(
      fixture.client.plans.get({ sessionId, historyId: session.card.session.historyId }),
    ).resolves.toMatchObject({
      version: expect.any(String),
      author: { contributionId: "plan-workflow" },
      steps: [
        {
          id: expect.any(String),
          description: "Inspect the runtime contract",
          status: "completed",
        },
        {
          id: expect.any(String),
          description: "Verify frontend reconciliation",
          status: "in_progress",
        },
      ],
    });
    expect(run).toMatchObject({ status: "finished", outcome: { kind: "completed" } });
  }, 30_000);

  it("parks and resumes the same run through durable HITL identity", async () => {
    const calls: string[] = [];
    const client = fixture.createRuntimeClient((url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method) calls.push(method);
      return fetch(url, init);
    });
    onTestFinished(() => client.close());
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP HITL lifecycle",
    });
    const started = await client.runs.start({
      target: await fixture.startTarget(asSessionId(session.card.session.id)),
      input: [{ kind: "text", text: "E2E_HITL ask before continuing." }],
    });
    const set = await waitingSet(fixture.client, started);
    const question = set.requests[0]!;
    expect(question).toMatchObject({
      kind: "question",
      runId: started.runId,
      options: {
        fields: [
          { header: "Continue", prompt: "Continue the HTTP lifecycle check?", kind: "text" },
        ],
      },
    });
    const waiting = await fixture.client.runs.get(runKey(started));
    expect(waiting.run).toMatchObject({
      status: "waiting",
      actions: { respond: { condition: set.condition } },
    });
    expect(waiting.run).not.toHaveProperty("activeSegmentId");
    const text = "E2E_RESUME_INPUT preserve this once.";
    const pending = client.runs.respond({
      ...answerText(set, "Yes"),
      input: [{ kind: "text", text }],
    });
    const resumed = await pending;
    expect(calls).toEqual(["runs.start", "runs.respond"]);
    expect(resumed).toMatchObject({
      rootRunId: started.runId,
      resolutions: [
        {
          requestId: question.id,
          itemId: question.itemId,
          decision: "answer",
          values: [{ text: "Yes" }],
        },
      ],
      delivery: { origin: "response", userItemId: expect.any(String) },
    });
    await expect(pending.retry()).resolves.toEqual(resumed);
    await expect(awaitRun(fixture.client, started)).resolves.toMatchObject({
      status: "finished",
      outcome: { kind: "completed" },
    });
    const items = await fixture.client.items.list(runKey(started)).autoPagingToArray();
    expect(
      items.find(
        (item) =>
          item.kind === "assistant" && item.body.type === "message" && item.body.phase === "final",
      )?.body,
    ).toMatchObject({ blocks: [{ kind: "text", text: "Resume follow-up input observed." }] });
    expect(
      items.filter(
        (item) =>
          item.kind === "user" &&
          item.id === resumed.delivery?.userItemId &&
          item.body.type === "message" &&
          item.body.blocks.some((block) => block.kind === "text" && block.text === text),
      ),
    ).toHaveLength(1);
  }, 30_000);

  it("accepts what the app answers to several questions and keeps each with its answer", async () => {
    const { client } = fixture;
    const { card } = await client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Release questions",
    });
    const started = await client.runs.start({
      target: await fixture.startTarget(asSessionId(card.session.id)),
      input: [{ kind: "text", text: "E2E_QUESTIONS ask about the release." }],
    });
    const set = await waitingSet(client, started);
    const [request] = set.requests;
    if (request?.kind !== "question") throw new Error("expected the questions about the release");
    const [checks, , date] = request.options.fields;
    const chosen = chooseAnswer(checks!, {}, ["Unit tests (Recommended)"]);
    const draft = [
      writeAnswer(checks!, chosen, "A smoke test on staging"),
      {},
      writeAnswer(date!, {}, "Not before Monday"),
    ];
    await client.runs.respond(response(set, { requestId: request.id, ...questionAnswer(draft) }));
    await expect(awaitRun(client, started)).resolves.toMatchObject({
      outcome: { kind: "completed" },
    });
    const material = await runtimeSessionMaterial(
      client,
      createAgentSharedMaterial(),
      await client.sessions.snapshot({ sessionId: started.sessionId }),
    );
    const answered = buildTranscriptRows(projectAgentSessionSnapshot(material.snapshot))
      .flatMap(({ message }) => message.blocks)
      .flatMap((block) => {
        if (block.kind !== "question" || block.body.type !== "question") return [];
        const { fields, resolution } = block.body;
        return fields.map(({ prompt }, index) => [
          prompt,
          answerWords(resolution!.values![index]!),
        ]);
      });
    expect(answered).toEqual([
      ["Which checks should run before the release?", "Unit tests, A smoke test on staging"],
      ["Which platform ships first?", ""],
      ["When should it ship?", "Not before Monday"],
    ]);
  }, 30_000);

  it("rejects the entire stale approval set after another window cancels a sibling during steering", async () => {
    const { client } = fixture;
    const other = fixture.createRuntimeClient();
    const gate = createProviderGate("E2E_CHILD_REVIEW left", { requiredTool: "shell" });
    fixture.providerGate = gate;
    try {
      const { card } = await client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "Two approvals",
      });
      const started = await client.runs.start({
        target: await fixture.startTarget(asSessionId(card.session.id)),
        input: [{ kind: "text", text: "E2E_TWIN_APPROVALS delegate both reviews." }],
      });
      await within(gate.arrived.promise, "the delegated review call");
      const steer = await client.runs.steer({
        ...(await fixture.steerTarget(card.session, started.runId)),
        input: [{ kind: "text", text: "Include both review outcomes." }],
      });
      gate.release.resolve();
      const previous = await waitingSet(client, started);
      expect(previous.requests.map((request) => request.kind)).toEqual(["approval", "approval"]);
      const [first, second] = previous.requests;
      expect(first!.runId).not.toBe(second!.runId);
      const sibling = { ...sessionKey(started), runId: first!.runId };
      const { run } = await other.runs.get(sibling);
      const { condition } = run.actions.cancel;
      if (!condition) throw new Error("sibling has no cancellation condition");
      await other.runs.cancel({ ...sibling, condition });
      const current = await waitingSet(other, started);
      expect(current.condition).not.toBe(previous.condition);
      expect(onlyApproval(current).id).toBe(second!.id);
      const answers = previous.requests.map(({ id }) => ({
        requestId: id,
        decision: "allow" as const,
      }));
      await expect(client.runs.respond(response(previous, ...answers))).rejects.toMatchObject({
        data: { code: "condition_stale" },
      });
      expect(await waitingSet(client, started)).toEqual(current);
      await other.runs.respond(response(current, { requestId: second!.id, decision: "allow" }));
      expect((await awaitRun(client, started)).outcome?.kind).toBe("completed");
      expect((await client.runs.get(sibling)).run.outcome?.kind).toBe("canceled");
      const survivor = await client.runs.get({ ...sessionKey(started), runId: second!.runId });
      expect(survivor.run.outcome?.kind).toBe("completed");
      const { delivery } = await client.inputs.get({
        ...sessionKey(started),
        userItemId: steer.userItemId,
      });
      expect(delivery.origin).toBe("steer");
      expect(delivery.resolvedAt).toBeTruthy();
      if (delivery.disposition === "notApplied") expect(delivery.reason).toBeTruthy();
      else expect(delivery.disposition).toBe("applied");
      expect(
        (await client.requests.list({ ...sessionKey(started), rootRunId: started.runId })).items,
      ).toEqual([]);
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      await other.close();
    }
  }, 30_000);

  it("opens and clears an approval interrupt around the exact tool call", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP approval lifecycle",
    });
    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "requests", sessionId: session.card.session.id }],
    });

    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(session.card.session.id)),
      input: [{ kind: "text", text: "E2E_APPROVAL run the command after approval." }],
    });
    const runId = asRunId(started.runId);
    const set = await waitingSet(fixture.client, started);
    const approval = onlyApproval(set);
    await expect(
      nextSingleSessionChange(runtimeEvents, "requests", started.sessionId),
    ).resolves.toMatchObject({ ref: { type: "Run", id: runId } });
    expect(approval.runId).toBe(runId);
    expect(approval.options.proposal).toMatchObject({
      risk: { level: "high", reasons: ["workspaceCommand"] },
      tool: { name: "shell" },
      arguments: { command: "printf approval-ok", description: "Print the approval marker" },
    });
    const remember = approval.options.remember.find((choice) => choice.scope === "session");
    if (!remember) throw new Error("session approval unavailable");
    const { preview, rule } = await fixture.client.requests.preview({
      ...sessionKey(set),
      condition: set.condition,
      requestId: approval.id,
      decision: "allow",
      rememberId: remember.id,
    });
    expect(rule).toMatchObject({ scope: "session", scopeId: started.sessionId });
    await fixture.client.runs.respond(
      response(set, { requestId: approval.id, decision: "allow", preview }),
    );
    await expect(awaitRun(fixture.client, started)).resolves.toMatchObject({
      outcome: { kind: "completed" },
    });
    await expect(
      nextSingleSessionChange(runtimeEvents, "requests", started.sessionId),
    ).resolves.toMatchObject({ ref: { type: "Run", id: runId } });
    expect(
      (await fixture.client.requests.list({ ...sessionKey(set), rootRunId: runId })).items,
    ).toEqual([]);
    const rules = await fixture.client.rules.list({ sessionId: session.card.session.id });
    expect(rules.items).toEqual([
      expect.objectContaining({
        scope: "session",
        tool: expect.objectContaining({ origin: "builtin", name: "shell" }),
        scopeId: session.card.session.id,
        stale: false,
        decision: "allow",
      }),
    ]);
    const rememberedRule = rules.items[0];
    if (!rememberedRule) throw new Error("approval decision was not remembered");
    await fixture.client.rules.remove({
      ruleId: rememberedRule.id,
      version: rememberedRule.version,
    });
    await expect(
      fixture.client.rules.list({ sessionId: session.card.session.id }),
    ).resolves.toEqual({ items: [], version: expect.any(String) });
  }, 30_000);

  it("keeps one Tool Item when edited approval resumes beside a same-name sibling after SIGKILL", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP edited parallel approval identity",
    });
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(session.card.session.id)),
      input: [
        {
          kind: "text",
          text: "E2E_PARALLEL_EDITED_TOOL run both commands after the first edited approval.",
        },
      ],
    });
    const runId = asRunId(started.runId);
    const approval = onlyApproval(await waitingSet(fixture.client, started));
    expect(approval.options.proposal).toMatchObject({
      tool: { name: "shell" },
      arguments: { command: "printf approval-original" },
    });
    await fixture.client.close();
    await fixture.killRuntimeProcess();
    await fixture.startRuntimeProcess();

    const restored = await fixture.client.runs
      .get({
        sessionId: session.card.session.id,
        historyId: session.card.session.historyId,
        runId: runId,
      })
      .then(({ run }) => run);
    expect(
      restored.status,
      `restart must retain the parked parallel approval: ${JSON.stringify(restored.outcome)}; ${fixture.processOutput
        .split("\n")
        .filter((line) => line.includes("waiting execution is not resumable"))
        .join("\n")}`,
    ).toBe("waiting");
    const recovered = await waitingSet(fixture.client, started);
    expect(onlyApproval(recovered)).toMatchObject({ id: approval.id, itemId: approval.itemId });
    const waiting = await fixture.client.sessions.snapshot({ sessionId: started.sessionId });
    const waitingMaterial = await runtimeSessionMaterial(
      fixture.client,
      createAgentSharedMaterial(),
      waiting,
    );
    const waitingView = projectAgentSessionSnapshot(waitingMaterial.snapshot);
    const waitingRows = buildTranscriptRows(waitingView);
    const requests = waitingRows.flatMap(({ message, facts }) =>
      planRenderUnits(message.blocks, facts.toolCalls, facts.awaiting),
    );
    expect(
      requests.filter(
        (unit) =>
          unit.kind === "block" &&
          unit.block.kind === "tool" &&
          unit.block.itemId === approval.itemId,
      ),
    ).toMatchObject([{ approval: onlyApproval(recovered) }]);

    const remember = approval.options.remember.find((choice) => choice.scope === "session");
    if (!remember) throw new Error("session approval unavailable");
    const { preview, proposal } = await fixture.client.requests.preview({
      ...sessionKey(started),
      condition: recovered.condition,
      requestId: approval.id,
      decision: "allow",
      arguments: {
        command: "printf approval-edited",
        description: "Print the edited approval marker",
      },
      rememberId: remember.id,
    });
    expect(proposal.arguments).toMatchObject({ command: "printf approval-edited" });
    const resumed = await fixture.client.runs.respond(
      response(recovered, { requestId: approval.id, decision: "allow", preview }),
    );
    expect(resumed.resolutions).toMatchObject([
      { itemId: approval.itemId, proposalDigest: proposal.digest },
    ]);
    const next = await waitingSet(fixture.client, started);
    const siblingApproval = onlyApproval(next);
    expect(siblingApproval.itemId).not.toBe(approval.itemId);
    expect(siblingApproval.options.proposal).toMatchObject({
      tool: { name: "shell" },
      arguments: { command: "printf approval-sibling" },
    });
    const item = await fixture.client.items.get({
      ...sessionKey(started),
      itemId: approval.itemId,
    });
    expect(item).toMatchObject({
      kind: "tool",
      state: "settled",
      body: {
        type: "tool",
        target: "printf approval-edited",
        arguments: { command: "printf approval-original" },
        resolution: { decision: "allow", proposalDigest: proposal.digest },
      },
    });
    expect(
      JSON.stringify(
        await fixture.client.items.result({ ...sessionKey(started), itemId: item.id }),
      ),
    ).toContain("approval-edited");
    await fixture.client.runs.respond(
      response(next, { requestId: siblingApproval.id, decision: "allow" }),
    );
    await expect(awaitRun(fixture.client, started)).resolves.toMatchObject({
      outcome: { kind: "completed" },
    });
    const cold = await fixture.client.sessions.snapshot({ sessionId: started.sessionId });
    expect(cold.requests.items).toEqual([]);
    expect(cold.items.items.filter((entry) => entry.id === item.id)).toEqual([item]);
    const material = await runtimeSessionMaterial(
      fixture.client,
      createAgentSharedMaterial(),
      cold,
    );
    const view = projectAgentSessionSnapshot(material.snapshot);
    const rows = buildTranscriptRows(view);
    const units = rows.flatMap(({ message, facts }) =>
      planRenderUnits(message.blocks, facts.toolCalls, facts.awaiting),
    );
    const approvalIds = new Set([approval.itemId, siblingApproval.itemId]);
    const receipts = units.flatMap((unit) =>
      unit.kind === "block" && unit.block.kind === "tool" && approvalIds.has(unit.block.itemId)
        ? [view.toolCalls[unit.block.itemId]]
        : [],
    );
    expect(receipts).toMatchObject([
      {
        id: approval.itemId,
        approvalDecision: "allow",
        command: "printf approval-edited",
        fn: "printf approval-edited",
      },
      {
        id: siblingApproval.itemId,
        approvalDecision: "allow",
        command: "printf approval-sibling",
        fn: "Print the sibling approval marker",
      },
    ]);
    expect(units.some((unit) => unit.kind === "block" && unit.approval)).toBe(false);
    const grouped = units.flatMap((unit) =>
      unit.kind === "wave" ? unit.units : unit.kind === "toolGroup" ? [unit] : [],
    );
    expect(
      waveToolCalls(grouped, view.toolCalls).filter((tool) => approvalIds.has(tool.id)),
    ).toEqual([]);

    const rules = await fixture.client.rules.list({ sessionId: session.card.session.id });
    await Promise.all(
      rules.items.map(({ id, version }) => fixture.client.rules.remove({ ruleId: id, version })),
    );
  }, 30_000);

  it("round-trips the runtime approval mode without changing run policy", async () => {
    const original = await fixture.client.approval.getMode();
    const alternate = original.mode === "yolo" ? "balanced" : "yolo";
    const change = await fixture.client.approval.setMode({
      mode: alternate,
      version: original.version,
    });
    expect(change).toMatchObject({
      mode: alternate,
      allowed: original.allowed,
      rulesVersion: original.rulesVersion,
    });
    expect(change.version).not.toBe(original.version);
    await expect(fixture.client.approval.getMode()).resolves.toEqual(change);
    await expect(
      fixture.client.approval.setMode({ mode: original.mode, version: original.version }),
    ).rejects.toMatchObject({ data: { code: "version_conflict" } });
    const restored = await fixture.client.approval.setMode({
      mode: original.mode,
      version: change.version,
    });
    expect(restored.version).not.toBe(change.version);
    expect(restored).toEqual({ ...original, version: restored.version });
    await expect(fixture.client.approval.getMode()).resolves.toEqual(restored);
  }, 30_000);

  it("changes the shared default without lifting another client's read-only Plan", async () => {
    const original = await fixture.client.approval.getMode();
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Manual Plan",
    });
    const sessionId = asSessionId(session.card.session.id);
    const client = fixture.createRuntimeClient();
    const commands = createAgentCommands();
    commands.replace();
    const runtime = new RuntimeAgentGateway(
      () => fixture.client,
      createAgentSharedMaterial(),
      commands,
    );
    try {
      const initial = await client.approval.getSessionMode(sessionId);
      const { events } = await watchCatalog(fixture.client, {
        topics: [{ name: "plan", sessionId }],
      });
      const entered = await client.approval.setPlanMode({
        sessionId,
        version: initial.version,
        enabled: true,
      });
      expect(entered.planOnly).toBe(true);
      await nextSingleSessionChange(events, "plan", sessionId);
      expect(entered.version).not.toBe(initial.version);
      await expect(fixture.client.approval.getSessionMode(sessionId)).resolves.toEqual(entered);
      const next = await setApprovalMode(
        { commands, runtime },
        {
          mode: "auto",
          version: original.version,
        },
      );
      expect(next.mode).toBe("auto");
      expect(next.gates.map(({ operation, verdict }) => [operation, verdict])).toEqual([
        ["read", "allow"],
        ["edit", "review"],
        ["shell", "review"],
        ["network", "ask"],
        ["external", "ask"],
      ]);
      await expect(client.approval.getSessionMode(sessionId)).resolves.toEqual({
        ...entered,
        base: "auto",
      });
      const exited = await client.approval.setPlanMode({
        sessionId,
        version: entered.version,
        enabled: false,
      });
      expect(exited).toMatchObject({ planOnly: false, base: "auto", gates: next.gates });
      await nextSingleSessionChange(events, "plan", sessionId);
      await expect(fixture.client.approval.getSessionMode(sessionId)).resolves.toEqual(exited);
    } finally {
      commands.dispose();
      runtime.dispose();
      await client.close();
      await fixture.client.approval.setMode({
        mode: original.mode,
        version: (await fixture.client.approval.getMode()).version,
      });
    }
  }, 30_000);

  it("keeps the newer approval query after an older mode acknowledgement arrives", async () => {
    const original = await fixture.client.approval.getMode();
    const submitted = "safe";
    const newer = "balanced";
    const committed = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "policy.setMode") {
        committed.resolve();
        await release.promise;
      }
      return response;
    });
    const commands = createAgentCommands();
    commands.replace();
    const runtime = new RuntimeAgentGateway(() => client, createAgentSharedMaterial(), commands);
    const key = [APPROVAL_MODE_KEY];
    const saving = setApprovalMode(
      { commands, runtime },
      { mode: submitted, version: original.version },
    );
    try {
      await within(committed.promise, "approval mode acknowledgement");
      await expect(fixture.client.approval.getMode()).resolves.toMatchObject({ mode: submitted });
      await fixture.client.approval.setMode({
        mode: newer,
        version: (await fixture.client.approval.getMode()).version,
      });
      await expect(
        queryClient.fetchQuery({
          queryKey: key,
          queryFn: ({ signal }) => client.approval.getMode(signal),
          staleTime: 0,
        }),
      ).resolves.toMatchObject({ mode: newer });

      release.resolve();
      await saving;
      expect(queryClient.getQueryState(key)?.isInvalidated).toBe(false);
      expect(queryClient.getQueryData<Policy>(key)?.mode).toBe(newer);
    } finally {
      release.resolve();
      await saving;
      queryClient.removeQueries({ queryKey: key });
      commands.dispose();
      runtime.dispose();
      await client.close();
      await fixture.client.approval.setMode({
        mode: original.mode,
        version: (await fixture.client.approval.getMode()).version,
      });
    }
  }, 30_000);
});
