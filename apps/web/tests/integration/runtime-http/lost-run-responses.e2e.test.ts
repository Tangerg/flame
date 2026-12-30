import { describe, expect, it } from "vitest";
import {
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
  mutationSettlementIsUnknown,
} from "@flame/runtime-client";
import { MemoryMutationStorage } from "./mutationStorage";
import { type ProviderGate, createProviderGate } from "./fakeProvider";
import {
  awaitRun,
  nextSingleSessionChange,
  watchCatalog,
  within,
  waitingSet,
  runKey,
  answerText,
  sessionKey,
} from "./observation";
import { useRuntimeFixture } from "./fixture";
import { faultUnaryResponse, replayAfterCommitLoss } from "./transportFaults";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: run commands after lost responses", () => {
  const fixture = useRuntimeFixture("lost-run-responses", { packages: ["goals", "providers"] });

  it("keeps one Goal drive across lost start, stop and resume responses", async () => {
    const callAfterCommitLoss = replayAfterCommitLoss(fixture.createRuntimeClient);
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP Goal replay cutpoints",
    });
    const sessionId = asSessionId(session.card.session.id);
    const { events } = await watchCatalog(fixture.client, { topics: [{ name: "goals" }] });
    const address = { sessionId, historyId: session.card.session.historyId };
    const slot = await fixture.client.goals.get(address);
    const firstGate = createProviderGate("E2E_GOAL_REPLAY_CUTPOINT");
    let resumedGate: ProviderGate | undefined;
    fixture.providerGate = firstGate;

    try {
      const started = await callAfterCommitLoss("goals.start", (faultClient) =>
        faultClient.goals.start({
          ...address,
          slotVersion: slot.version,
          objective: "E2E_GOAL_REPLAY_CUTPOINT preserve one drive per command.",
        }),
      );
      expect(started).toMatchObject({ status: "active", used: { runs: 0 } });
      await within(firstGate.arrived.promise, "the replayed Goal's first model request");
      await nextSingleSessionChange(events, "goals", session.card.session.id);
      expect((await fixture.client.goals.get(address)).current).toMatchObject({
        status: "active",
        used: { runs: 0 },
      });
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [expect.objectContaining({ status: "running" })],
      });

      const paused = await callAfterCommitLoss("goals.stop", (client) =>
        client.goals.stop(started),
      );
      expect(paused.status).toBe("paused");
      await within(
        firstGate.closed.promise,
        "the replay-stopped Goal provider connection to close",
      );
      firstGate.release.resolve();
      fixture.providerGate = undefined;
      await nextSingleSessionChange(events, "goals", session.card.session.id);
      expect((await fixture.client.goals.get(address)).current).toMatchObject({
        status: "paused",
        reason: { code: "stoppedByUser" },
        used: { runs: 1 },
      });
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [
          expect.objectContaining({
            status: "finished",
            outcome: { kind: "canceled" },
          }),
        ],
      });

      resumedGate = createProviderGate("E2E_GOAL_REPLAY_CUTPOINT");
      fixture.providerGate = resumedGate;
      const resumed = await callAfterCommitLoss("goals.resume", (client) =>
        client.goals.resume(paused),
      );
      expect(resumed).toMatchObject({ status: "active", used: { runs: 1 } });
      await within(resumedGate.arrived.promise, "the replayed Goal's resumed model request");
      await nextSingleSessionChange(events, "goals", session.card.session.id);
      expect((await fixture.client.goals.get(address)).current).toMatchObject({
        status: "active",
        used: { runs: 1 },
      });
      const resumedRuns = await fixture.client.runs.list({ sessionId });
      expect(resumedRuns.items).toHaveLength(2);
      expect(resumedRuns.items.filter((run) => run.status === "running")).toHaveLength(1);
      expect(resumedRuns.items.filter((run) => run.outcome?.kind === "canceled")).toHaveLength(1);

      await expect(fixture.client.goals.stop(resumed)).resolves.toMatchObject({ status: "paused" });
      await within(resumedGate.closed.promise, "the cleanup Goal provider connection to close");
      expect((await fixture.client.goals.get(address)).current).toMatchObject({
        status: "paused",
        used: { runs: 2 },
      });
    } finally {
      firstGate.release.resolve();
      resumedGate?.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("consumes one durable HITL answer when the response acknowledgement is lost", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP HITL resume replay cutpoint",
    });
    const sessionId = asSessionId(session.card.session.id);
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_HITL ask before replaying the answer." }],
    });
    const runId = asRunId(started.runId);
    const set = await waitingSet(fixture.client, started);
    const gate = createProviderGate("E2E_HITL");
    fixture.providerGate = gate;
    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "requests", sessionId: session.card.session.id }],
    });
    const fault = faultUnaryResponse("runs.respond", "afterCommit");
    const faultClient = fixture.createRuntimeClient(fault.fetch);
    try {
      const resumed = await faultClient.runs.respond(answerText(set, "Yes"));
      expect(fault.attempts()).toBe(1);
      expect(resumed.rootRunId).toBe(started.runId);
      await within(gate.arrived.promise, "the resumed model request");
      expect((await fixture.client.sessions.snapshot({ sessionId })).requests).toEqual([]);
      gate.release.resolve();
      await expect(awaitRun(fixture.client, started)).resolves.toMatchObject({
        status: "finished",
        outcome: { kind: "completed" },
      });
      await expect(
        nextSingleSessionChange(runtimeEvents, "requests", session.card.session.id),
      ).resolves.toMatchObject({
        ref: { type: "Run", id: runId },
      });
      expect(
        (await fixture.client.requests.list({ ...sessionKey(set), rootRunId: runId })).items,
      ).toEqual([]);
      const items = await fixture.client.items
        .list({ ...runKey(started), kind: ["question"] })
        .autoPagingToArray();
      expect(items).toMatchObject([
        {
          id: set.requests[0]!.itemId,
          state: "settled",
          body: {
            type: "question",
            resolution: { decision: "answer", values: [{ text: "Yes" }] },
          },
        },
      ]);
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [
          expect.objectContaining({
            id: runId,
            status: "finished",
            outcome: { kind: "completed" },
          }),
        ],
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      await faultClient.close();
    }
  }, 30_000);

  it("settles a lost Stop receipt after another client removes the Run", async () => {
    const { card } = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(card.session.id);
    const opening = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_HITL wait until stopped before rollback." }],
    });
    const run = await awaitRun(fixture.client, opening, "waiting");
    const condition = run.actions.cancel.condition;
    if (!condition) throw new Error("waiting Run did not offer Stop");
    const fault = faultUnaryResponse("runs.cancel", "afterCommit");
    const client = fixture.createRuntimeClient(fault.fetch);
    try {
      const stop = client.runs.cancel({ ...runKey(opening), condition });
      await expect(stop).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(client.runtime.pendingCommands()).toMatchObject([
        { idempotencyKey: stop.idempotencyKey },
      ]);
      expect((await awaitRun(fixture.client, opening)).outcome?.kind).toBe("canceled");
      await fixture.client.history.rollback(
        await fixture.client.history.preview({
          ...sessionKey(opening),
          kind: "rollback",
          scope: "history",
          boundary: { position: "beginning" },
        }),
      );
      await expect(stop.retry()).rejects.toMatchObject({
        name: "RunHistoryRemovedError",
        admission: {
          status: "retired",
          sessionId,
          historyId: opening.historyId,
          runId: opening.runId,
        },
      });
      expect(client.runtime.pendingCommands()).toEqual([]);
      expect(fault.lookups()).toEqual([stop.idempotencyKey]);
      expect(fault.attempts()).toBe(1);
    } finally {
      await client.close();
    }
  }, 30_000);

  it("reuses a waiting Run's Stop condition and key after restarting its store", async () => {
    const { card } = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(card.session.id);
    const opening = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_HITL wait for a decision across the restart." }],
    });
    const run = await awaitRun(fixture.client, opening, "waiting");
    const condition = run.actions.cancel.condition;
    if (!condition) throw new Error("waiting Run did not offer Stop");
    const target = { ...runKey(opening), condition };
    const mutationStorage = new MemoryMutationStorage();
    const fault = faultUnaryResponse("runs.cancel", "beforeCommit");
    const open = () =>
      createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken: fixture.localToken,
          fetch: fault.fetch,
        }),
        { capabilities: () => fixture.discovery, mutationStorage },
      );
    const client = open();
    const stop = client.runs.cancel(target);
    try {
      await expect(stop).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(mutationStorage.size).toBe(1);
    } finally {
      await client.close();
    }
    await fixture.stopRuntimeProcess();
    await fixture.startRuntimeProcess();
    const reopened = open();
    try {
      const [original] = reopened.runtime.pendingCommands();
      if (original?.method !== "runs.cancel") throw new Error("missing Stop after restart");
      expect(original.idempotencyKey).toBe(stop.idempotencyKey);
      const finished = awaitRun(fixture.client, opening);
      void finished.catch(() => {});
      const canceled = await reopened.runtime.retryCommand("runs.cancel", original, target);
      expect(canceled.runId).toBe(opening.runId);
      expect((await finished).outcome?.kind).toBe("canceled");
      expect(fault.lookups()).toEqual([stop.idempotencyKey]);
      expect(fault.attempts()).toBe(2);
      expect(mutationStorage.size).toBe(0);
    } finally {
      await reopened.close();
    }
  }, 30_000);
});
