import { describe, expect, it, onTestFinished } from "vitest";
import { asRunId, asSessionId } from "@flame/runtime-client";
import { HTTP_HEADERS, type Policy } from "@flame/runtime-client/wire";
import { RuntimeAgentGateway } from "@/features/agent/adapters/agentRuntimeGateway";
import { runtimeSessionMaterial } from "@/features/agent/adapters/runtimeSessionMaterial";
import { createAgentCommands } from "@/features/agent/application/agentCommandOwner";
import { setApprovalMode, setPlanMode } from "@/features/agent/application/approvalPolicy";
import {
  buildTranscriptRows,
  EMPTY_TRANSCRIPT_ROW_CACHE,
} from "@/features/agent/application/conversation/transcriptRows";
import { APPROVAL_MODE_KEY } from "@/features/agent/public/approvalPolicy";
import { planRenderUnits, waveToolCalls } from "@/features/agent/public/messagePresentation";
import { createAgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { projectAgentSessionSnapshot } from "@/features/agent/application/session/sessionSnapshot";
import { queryClient } from "@/lib/queryClient";
import {
  collectRunEvents,
  nextSingleSessionChange,
  originalOpeningEvents,
  watchRuntimeEvents,
  within,
} from "./observation";
import { useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: Plans and interrupts", () => {
  const fixture = useRuntimeFixture("plans-interrupts", { packages: ["plans", "providers"] });

  it("publishes the Plan on the stream and through the exact cold read", async () => {
    const plans = (await fixture.client.plugins.list()).items.find(
      ({ selected }) => selected.name === "flame.plans",
    );
    const progress = plans?.selected.components.find(
      ({ placement }) => placement === "composerStatus",
    );
    if (!plans?.enabled || !progress) throw new Error("Plan progress was not installed");
    await expect(
      fixture.client.plugins.readResource({
        installationId: plans.id,
        digest: plans.selected.digest,
        componentId: progress.id,
        path: progress.entry,
      }),
    ).resolves.toMatchObject({ body: expect.any(String) });

    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP plan lifecycle",
    });
    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["plan.changed"],
    });

    const started = await fixture.client.runs.start({
      sessionId: asSessionId(session.card.session.id),
      input: [{ type: "text", text: "E2E_PLAN publish the two-step plan." }],
    });
    const events = await collectRunEvents(originalOpeningEvents(started));
    expect(
      events.some(
        (event) =>
          event.event.type === "plan.updated" && event.event.plan.steps.length === 2,
      ),
    ).toBe(true);

    await nextSingleSessionChange(runtimeEvents, "plan.changed", session.card.session.id);
    await expect(
      fixture.client.plans.get({sessionId:session.card.session.id,historyId:session.card.session.historyId}),
    ).resolves.toMatchObject({
      sessionId: session.card.session.id,
      version: expect.any(String),author: {contributionId:"plan-workflow"},
        steps: [
          { id:expect.any(String),description: "Inspect the runtime contract", status: "completed" },
          { id:expect.any(String),description: "Verify frontend reconciliation", status: "in_progress" },
        ],
    });
  }, 30_000);

  it("preserves a rejected Plan call as a durable failure without advancing the Plan", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const started = await fixture.client.runs.start({
      sessionId,
      input: [{ type: "text", text: "E2E_PLAN_REJECTED keep the last accepted plan." }],
    });
    const events = await collectRunEvents(originalOpeningEvents(started));
    const failed = events.find(
      ({ event }) =>
        event.type === "item.completed" && event.item.type === "toolCall" && event.item.error,
    )?.event;
    if (failed?.type !== "item.completed") throw new Error("expected a failed Plan tool Item");
    expect(failed.item).toMatchObject({
      type: "toolCall",
      tool: { name: "set_plan" },
      error: {
        type: "tool_failed",
        detail: expect.stringContaining("at most one step may be in progress"),
      },
    });
    expect(
      await fixture.client.items
        .list({ scope: { type: "run", runId: started.result.runId } })
        .autoPagingToArray(),
    ).toContainEqual(failed.item);
    await expect(fixture.client.plans.get({sessionId,historyId:session.card.session.historyId})).resolves.toMatchObject({
      version: expect.any(String),author: {contributionId:"plan-workflow"},
        steps: [
          { id:expect.any(String),description: "Inspect the runtime contract", status: "completed" },
          { id:expect.any(String),description: "Verify frontend reconciliation", status: "in_progress" },
        ],
    });
    expect(events.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "finished", outcome: { kind: "completed" } },
    });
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
      sessionId: asSessionId(session.card.session.id),
      input: [{ type: "text", text: "E2E_HITL ask before continuing." }],
    });
    const runId = asRunId(started.result.runId);
    const startEvents = await collectRunEvents(originalOpeningEvents(started));
    expect(startEvents.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "waiting" },
      interrupts: expect.arrayContaining([expect.anything()]),
    });
    const waiting = await fixture.client.runs
      .get({
        sessionId: session.card.session.id,
        historyId: session.card.session.historyId,
        runId: runId,
      })
      .then(({ run }) => run);
    expect(waiting).toMatchObject({ status: "waiting" });
    expect(waiting).not.toHaveProperty("activeSegmentId");

    const pending = await fixture.client.interrupts.list({ rootRunId: runId });
    expect(pending.items).toHaveLength(1);
    expect(pending.items[0]?.interrupts).toHaveLength(1);
    const question = pending.items[0]?.interrupts[0];
    if (!question || question.type !== "question") {
      throw new Error("runtime did not persist the expected question interrupt");
    }
    expect(question.runId).toBe(started.result.runId);
    expect(question.payload.question.fields[0]?.prompt).toBe("Continue the HTTP lifecycle check?");

    const resumed = await client.runs.respond({
      runId,
      responses: [
        {
          itemId: question.itemId,
          response: { type: "answer", answers: [["Yes"]] },
        },
      ],
      input: [{ type: "text", text: "E2E_RESUME_INPUT preserve this once." }],
    });
    expect(calls).toEqual(["runs.start", "runs.respond"]);
    expect(resumed.result.runId).toBe(started.result.runId);
    expect(resumed.result.segmentId).not.toBe(started.result.segmentId);
    expect(resumed.result.userItemId).toBeTruthy();
    const resumeEvents = await collectRunEvents(originalOpeningEvents(resumed));
    expect(resumeEvents).toContainEqual(
      expect.objectContaining({
        event: expect.objectContaining({
          type: "item.completed",
          item: expect.objectContaining({
            type: "agentMessage",
            content: [{ type: "text", text: "Resume follow-up input observed." }],
          }),
        }),
      }),
    );
    expect(resumeEvents.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "finished", outcome: { kind: "completed" } },
    });
    await expect(fixture.client.interrupts.list({ rootRunId: runId })).resolves.toMatchObject({
      items: [],
    });
    await expect(
      fixture.client.runs
        .get({
          sessionId: session.card.session.id,
          historyId: session.card.session.historyId,
          runId: runId,
        })
        .then(({ run }) => run),
    ).resolves.toMatchObject({
      status: "finished",
      outcome: { kind: "completed" },
    });
    const items = await fixture.client.items
      .list({ scope: { type: "run", runId } })
      .autoPagingToArray();
    expect(
      items.filter(
        (item) =>
          item.type === "userMessage" &&
          item.id === resumed.result.userItemId &&
          item.input.some(
            (block) =>
              block.type === "text" && block.text === "E2E_RESUME_INPUT preserve this once.",
          ),
      ),
    ).toHaveLength(1);
  }, 30_000);

  it("opens and clears an approval interrupt around the exact tool call", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP approval lifecycle",
    });
    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["interrupts.changed"],
    });

    const started = await fixture.client.runs.start({
      sessionId: asSessionId(session.card.session.id),
      input: [{ type: "text", text: "E2E_APPROVAL run the command after approval." }],
    });
    const runId = asRunId(started.result.runId);
    const startEvents = await collectRunEvents(originalOpeningEvents(started));
    expect(startEvents.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "waiting" },
      interrupts: expect.arrayContaining([expect.anything()]),
    });
    await expect(
      nextSingleSessionChange(runtimeEvents, "interrupts.changed", session.card.session.id),
    ).resolves.toMatchObject({
      runIds: [runId],
    });

    const pending = await fixture.client.interrupts.list({ rootRunId: runId });
    const approval = pending.items[0]?.interrupts[0];
    if (!approval || approval.type !== "approval") {
      throw new Error("runtime did not persist the expected approval interrupt");
    }
    expect(approval.runId).toBe(runId);
    expect(approval.payload).toMatchObject({ cause: "workspaceCommand", risk: "high" });
    expect(startEvents.at(-1)?.event).toMatchObject({ interrupts: [approval] });
    expect(approval.payload.tool).toMatchObject({
      name: "shell",
      arguments: {
        command: "printf approval-ok",
        description: "Print the approval marker",
      },
    });

    const resumed = await fixture.client.runs.respond({
      runId,
      responses: [
        {
          itemId: approval.itemId,
          response: {
            type: "approval",
            decision: "approve",
            remember: { scope: "session" },
          },
        },
      ],
    });
    const resumeEvents = await collectRunEvents(originalOpeningEvents(resumed));
    expect(resumeEvents.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "finished", outcome: { kind: "completed" } },
    });
    await expect(
      nextSingleSessionChange(runtimeEvents, "interrupts.changed", session.card.session.id),
    ).resolves.toMatchObject({
      runIds: [runId],
    });
    await expect(fixture.client.interrupts.list({ rootRunId: runId })).resolves.toMatchObject({
      items: [],
    });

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
      sessionId: asSessionId(session.card.session.id),
      input: [
        {
          type: "text",
          text: "E2E_PARALLEL_EDITED_TOOL run both commands after the first edited approval.",
        },
      ],
    });
    const runId = asRunId(started.result.runId);
    const startEvents = await collectRunEvents(originalOpeningEvents(started));
    expect(startEvents.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "waiting" },
      interrupts: expect.arrayContaining([expect.anything()]),
    });

    const pending = await fixture.client.interrupts.list({ rootRunId: runId });
    expect(pending.items).toHaveLength(1);
    expect(pending.items[0]?.interrupts).toHaveLength(1);
    const approval = pending.items[0]?.interrupts[0];
    if (!approval || approval.type !== "approval") {
      throw new Error("runtime did not persist the expected first parallel approval");
    }
    expect(approval.payload.tool).toMatchObject({
      name: "shell",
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
    expect((await fixture.client.interrupts.list({ rootRunId: runId })).items).toMatchObject([
      { interrupts: [{ itemId: approval.itemId, type: "approval" }] },
    ]);

    const waiting = await fixture.client.sessions.snapshot({
      sessionId: asSessionId(session.card.session.id),
    });
    const waitingMaterial = runtimeSessionMaterial(
      createAgentSharedMaterial(),
      session.card.session.id,
      waiting,
    );
    const waitingView = projectAgentSessionSnapshot(waitingMaterial.snapshot);
    const waitingRows = buildTranscriptRows(waitingView, EMPTY_TRANSCRIPT_ROW_CACHE).rows;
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
    ).toMatchObject([{ approval: { rootRunId: runId, request: approval } }]);

    const resumed = await fixture.client.runs.respond({
      runId,
      responses: [
        {
          itemId: approval.itemId,
          response: {
            type: "approval",
            decision: "approve",
            editedArgs: {
              command: "printf approval-edited",
              description: "Print the edited approval marker",
            },
            remember: { scope: "session" },
          },
        },
      ],
    });
    const firstResumeEvents = await collectRunEvents(originalOpeningEvents(resumed));
    expect(firstResumeEvents.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "waiting" },
      interrupts: expect.arrayContaining([expect.anything()]),
    });

    const firstLifecycle = [...startEvents, ...firstResumeEvents];
    const starts = firstLifecycle.filter(
      (event) => event.event.type === "item.started" && event.event.item.id === approval.itemId,
    );
    const completions = firstLifecycle.filter(
      (event) => event.event.type === "item.completed" && event.event.item.id === approval.itemId,
    );
    expect(starts).toHaveLength(1);
    expect(completions).toHaveLength(1);
    const completedEvent = completions[0]?.event;
    if (completedEvent?.type !== "item.completed" || completedEvent.item.type !== "toolCall") {
      throw new Error("edited approval did not complete the original Tool Item");
    }
    expect(completedEvent.item).toMatchObject({
      approvalDecision: "approve",
      id: approval.itemId,
      status: "completed",
      tool: {
        arguments: { command: "printf approval-edited" },
      },
    });
    expect(JSON.stringify(completedEvent.item.tool?.result)).toContain("approval-edited");

    const secondPending = await fixture.client.interrupts.list({ rootRunId: runId });
    expect(secondPending.items).toHaveLength(1);
    expect(secondPending.items[0]?.interrupts).toHaveLength(1);
    const siblingApproval = secondPending.items[0]?.interrupts[0];
    if (!siblingApproval || siblingApproval.type !== "approval") {
      throw new Error("runtime did not persist the same-name sibling approval");
    }
    expect(siblingApproval.itemId).not.toBe(approval.itemId);
    expect(siblingApproval.payload.tool).toMatchObject({
      name: "shell",
      arguments: { command: "printf approval-sibling" },
    });

    const completed = await fixture.client.runs.respond({
      runId,
      responses: [
        {
          itemId: siblingApproval.itemId,
          response: { type: "approval", decision: "approve" },
        },
      ],
    });
    const finalEvents = await collectRunEvents(originalOpeningEvents(completed));
    expect(finalEvents.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "finished", outcome: { kind: "completed" } },
    });
    await expect(fixture.client.interrupts.list({ rootRunId: runId })).resolves.toMatchObject({
      items: [],
    });

    const cold = await fixture.client.sessions.snapshot({
      sessionId: asSessionId(session.card.session.id),
    });
    const material = runtimeSessionMaterial(
      createAgentSharedMaterial(),
      session.card.session.id,
      cold,
    );
    const view = projectAgentSessionSnapshot(material.snapshot);
    const { rows } = buildTranscriptRows(view, EMPTY_TRANSCRIPT_ROW_CACHE);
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
      { id: approval.itemId, approvalDecision: "approve", command: "printf approval-edited" },
      {
        id: siblingApproval.itemId,
        approvalDecision: "approve",
        command: "printf approval-sibling",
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
    ).rejects.toMatchObject({ data: { type: "version_conflict" } });
    const restored = await fixture.client.approval.setMode({
      mode: original.mode,
      version: change.version,
    });
    expect(restored.version).not.toBe(change.version);
    expect(restored).toEqual({ ...original, version: restored.version });
    await expect(fixture.client.approval.getMode()).resolves.toEqual(restored);
  }, 30_000);

  it("shares Auto-review across clients and limits manual Plan to the selected session", async () => {
    const original = await fixture.client.approval.getMode();
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Manual Plan",
    });
    const sessionId = asSessionId(session.card.session.id);
    const client = fixture.createRuntimeClient();
    const commands = createAgentCommands();
    commands.replace();
    const runtime = new RuntimeAgentGateway(() => client, createAgentSharedMaterial(), commands);
    try {
      const initial = await client.approval.getSessionMode(sessionId);
      const entered = await setPlanMode(
        { commands, runtime },
        { sessionId, version: initial.version, enabled: true },
      );
      expect(entered.planOnly).toBe(true);
      expect(entered.version).not.toBe(initial.version);
      await expect(fixture.client.approval.getSessionMode(sessionId)).resolves.toEqual(entered);
      const next = await fixture.client.approval.setMode({
        mode: "auto",
        version: original.version,
      });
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
      const exited = await setPlanMode(
        { commands, runtime },
        { sessionId, version: entered.version, enabled: false },
      );
      expect(exited).toMatchObject({ planOnly: false, base: "auto", gates: next.gates });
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
