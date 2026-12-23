import { describe, expect, it } from "vitest";
import { asRunId, asSessionId, RpcError } from "@flame/runtime-client";
import { createProviderGate, unavailableProviderStatus } from "./fakeProvider";
import { awaitRun, watchGoal, within, sessionKey, answerText } from "./observation";
import { installationTarget } from "@/features/plugins/adapters/packages";
import { useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: Goals", () => {
  const fixture = useRuntimeFixture("goals", { packages: ["goals", "providers"] });

  it("rechecks history when a queued Goal first acquires the Session", async () => {
    const { client } = fixture;
    const { card } = await client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(card.session.id);
    const address = { sessionId, historyId: card.session.historyId };
    const { version: slotVersion } = await client.goals.get(address);
    const gate = createProviderGate("E2E_GOAL_QUEUED_BEFORE_FAILURE", {
      failure: unavailableProviderStatus,
    });
    fixture.providerGate = gate;
    try {
      const started = await client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: gate.marker }],
      });
      await within(gate.arrived.promise, "the manual Run reaching its provider");
      const watch = await watchGoal(client, sessionId);
      const queued = await client.goals.start({
        ...address,
        slotVersion,
        objective: "Continue once the manual Run finishes",
        maxModelCalls: 1,
      });
      expect(queued.status).toBe("active");
      gate.release.resolve();
      const paused = await watch("paused");
      expect(paused).toMatchObject({
        goalId: queued.goalId,
        reason: { code: "runStartFailed" },
        used: { runs: "0", calls: "0" },
      });
      if (!paused) throw new Error("queued Goal disappeared");
      await expect(client.goals.resume(paused)).rejects.toMatchObject({
        data: { code: "effect_unresolved", recorded: false },
      });
      expect((await client.goals.get(address)).current).toEqual(paused);
      expect((await client.runs.list(address)).items.map((run) => run.id)).toEqual([started.runId]);
      await client.goals.clear(paused);
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  });

  it("fences every Goal mutation to the incarnation observed by its caller", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const address = { sessionId, historyId: session.card.session.historyId };
    const { version: slotVersion } = await fixture.client.goals.get(address);
    const other = fixture.createRuntimeClient();
    const oldGate = createProviderGate("E2E_ORIGINAL_GOAL_TARGET");
    const newGate = createProviderGate("E2E_REPLACEMENT_GOAL_TARGET");
    fixture.providerGate = oldGate;
    try {
      const original = await fixture.client.goals.start({
        ...address,
        slotVersion,
        objective: "E2E_ORIGINAL_GOAL_TARGET an earlier goal the user saw.",
      });
      await within(oldGate.arrived.promise, "the first Goal's model request");
      const paused = await other.goals.stop(original);
      oldGate.release.resolve();
      const objective = "E2E_REPLACEMENT_GOAL_TARGET a different goal by another client.";
      fixture.providerGate = newGate;
      const isGoalConflict = (error: unknown) =>
        error instanceof RpcError && error.data.code === "goal_stale";
      const slot = await other.goals.get(address);
      await expect(
        other.goals.start({ ...address, slotVersion: slot.version, objective }),
      ).rejects.toMatchObject({ data: { code: "goal_exists" } });
      await expect(other.goals.resume(original)).rejects.toSatisfy(isGoalConflict);
      const replacement = await other.goals.start({
        ...address,
        slotVersion: slot.version,
        objective,
        replace: paused,
      });
      expect(replacement.goalId).not.toBe(original.goalId);
      await within(newGate.arrived.promise, "the replacement Goal's model request");
      await expect(fixture.client.goals.stop(original)).rejects.toSatisfy(isGoalConflict);
      await expect(fixture.client.goals.resume(original)).rejects.toSatisfy(isGoalConflict);
      await expect(fixture.client.goals.clear(original)).rejects.toSatisfy(isGoalConflict);
      await expect(
        fixture.client.goals.revise({ ...original, objective: "Edit an earlier goal." }),
      ).rejects.toSatisfy(isGoalConflict);
      const staleReplacement = {
        ...address,
        slotVersion: slot.version,
        objective: "Replace an earlier goal.",
        replace: original,
      };
      await expect(fixture.client.goals.start(staleReplacement)).rejects.toSatisfy(isGoalConflict);
      await expect(other.goals.get(address)).resolves.toMatchObject({
        current: { goalId: replacement.goalId, objective, status: "active" },
        last: { goalId: original.goalId, cause: "revised", used: { runs: "1" } },
      });
      await expect(other.goals.clear(replacement)).rejects.toMatchObject({
        data: { code: "goal_locked" },
      });
      const stopped = await other.goals.stop(replacement);
      const cleared = await other.goals.clear(stopped);
      expect(cleared).toMatchObject({
        current: null,
        last: { goalId: replacement.goalId, cause: "cleared" },
      });
      expect(cleared.version).not.toBe(slotVersion);
      await expect(fixture.client.goals.clear(stopped)).rejects.toSatisfy(isGoalConflict);
      await expect(fixture.client.goals.start(staleReplacement)).rejects.toSatisfy(isGoalConflict);
      await expect(other.goals.get(address)).resolves.toEqual(cleared);
    } finally {
      oldGate.release.resolve();
      newGate.release.resolve();
      fixture.providerGate = undefined;
      const { current } = await other.goals.get(address);
      if (current?.status === "active") await other.goals.stop(current);
      await other.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30_000);

  it("charges a stopped Goal's admitted model call against its resumption budget", async () => {
    const { session } = (await fixture.client.sessions.create({ workspaceId: fixture.workspaceId }))
      .card;
    const key = { sessionId: asSessionId(session.id), historyId: session.historyId };
    const { version: slotVersion } = await fixture.client.goals.get(key);
    const gate = createProviderGate("E2E_GOAL_BUDGET");
    fixture.providerGate = gate;
    try {
      const active = await fixture.client.goals.start({
        ...key,
        slotVersion,
        maxModelCalls: 1,
        objective: "E2E_GOAL_BUDGET end this run at its first model request.",
      });
      await within(gate.arrived.promise, "the only permitted model request");
      const stopped = await fixture.client.goals.stop(active);
      await expect(fixture.client.goals.get(key)).resolves.toMatchObject({
        current: { goalId: active.goalId, maxModelCalls: 1, used: { calls: "1", runs: "1" } },
      });
      await expect(fixture.client.goals.resume(stopped)).rejects.toMatchObject({
        data: { code: "budget_exceeded" },
      });
      const author = await fixture.packageNamed("flame.goals");
      const disabled = await fixture.client.plugins.setEnabled({
        ...installationTarget(author),
        enabled: false,
      });
      try {
        const { current } = await fixture.client.goals.get(key);
        expect(current).toMatchObject({
          goalId: active.goalId,
          actions: { stop: false, clear: true, resume: false, revise: true, replace: true },
        });
        await expect(fixture.client.goals.clear(stopped)).resolves.toMatchObject({
          current: null,
          last: { goalId: active.goalId, cause: "cleared" },
        });
      } finally {
        await fixture.client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
      }
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("publishes Goal changes before and after the model-reported outcome settles", async () => {
    const gate = createProviderGate("E2E_GOAL_SETTLEMENT", { minimumToolResults: 1 });
    fixture.providerGate = gate;
    try {
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "HTTP goal settlement lifecycle",
      });
      const sessionId = asSessionId(session.card.session.id);
      const address = { sessionId, historyId: session.card.session.historyId };
      const { version: slotVersion } = await fixture.client.goals.get(address);
      const waitForGoal = await watchGoal(fixture.client, sessionId);

      await expect(
        fixture.client.goals.start({
          ...address,
          slotVersion,
          objective: "E2E_GOAL_SETTLEMENT expose the terminal settlement window.",
        }),
      ).resolves.toMatchObject({ sessionId, status: "active", used: { runs: "0" } });
      await waitForGoal();

      await within(gate.arrived.promise, "the post-outcome model request");
      const completing = await waitForGoal("completing");
      expect(completing).toMatchObject({
        sessionId: session.card.session.id,
        status: "completing",
        actions: { stop: false, resume: false, clear: false, revise: false, replace: false },
      });
      expect(completing).not.toHaveProperty("reason");

      gate.release.resolve();
      fixture.providerGate = undefined;
      await waitForGoal(null);
      await expect(fixture.client.goals.get(address)).resolves.toMatchObject({
        current: null,
        last: { cause: "fulfilled", used: { runs: "1", calls: "2" } },
      });
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [
          expect.objectContaining({
            sessionId,
            status: "finished",
            outcome: { kind: "completed", unresolved: [] },
          }),
        ],
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("parks and resumes a goal run through a durable answer set", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP goal HITL lifecycle",
    });
    const sessionId = asSessionId(session.card.session.id);
    const address = { sessionId, historyId: session.card.session.historyId };
    const { version: slotVersion } = await fixture.client.goals.get(address);
    const waitForGoal = await watchGoal(fixture.client, sessionId);
    const started = await fixture.client.goals.start({
      ...address,
      slotVersion,
      objective: "E2E_HITL E2E_GOAL_AFTER_INPUT ask for input, then complete the goal.",
    });
    expect(started).toMatchObject({
      sessionId: session.card.session.id,
      status: "active",
      used: { runs: "0" },
    });

    const current = await waitForGoal("paused");
    expect(current).toMatchObject({
      sessionId: session.card.session.id,
      status: "paused",
      reason: { code: "awaitingInput" },
      used: { runs: "0" },
    });

    const runs = await fixture.client.runs.list({ sessionId });
    expect(runs.items).toEqual([
      expect.objectContaining({
        sessionId: session.card.session.id,
        status: "waiting",
      }),
    ]);
    const ownedRun = runs.items[0];
    if (!ownedRun) throw new Error("goal-owned waiting run disappeared");
    const runId = asRunId(ownedRun.id);
    const key = sessionKey(ownedRun);
    const set = await fixture.client.requests.openSet({ ...key, rootRunId: runId });
    if (!set.condition) throw new Error("the waiting goal has no answer condition");
    if (!current) throw new Error("missing parked goal");
    await expect(fixture.client.goals.resume(current)).resolves.toMatchObject({
      sessionId: session.card.session.id,
      status: "active",
    });

    const resumed = await fixture.client.runs.respond(
      answerText({ ...set, condition: set.condition }, "Yes"),
    );
    expect(resumed.resolutions).toMatchObject([
      { requestId: set.requests[0]!.id, decision: "answer" },
    ]);
    await expect(awaitRun(fixture.client, { ...key, runId })).resolves.toMatchObject({
      outcome: { kind: "completed" },
    });
    expect((await fixture.client.requests.list({ ...key, rootRunId: runId })).items).toEqual([]);
    const { items } = await fixture.client.items.list({ ...key, runId, kind: ["question"] });
    expect(items).toMatchObject([
      { state: "settled", body: { type: "prompt", decisions: [{ values: [{ text: "Yes" }] }] } },
    ]);

    await waitForGoal(null);
  }, 30_000);

  it("stops an active goal, cancels its run and resumes from durable usage", async () => {
    const gate = createProviderGate("E2E_GOAL_STOP");
    fixture.providerGate = gate;
    try {
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "HTTP goal stop and resume",
      });
      const sessionId = asSessionId(session.card.session.id);
      const address = { sessionId, historyId: session.card.session.historyId };
      const { version: slotVersion } = await fixture.client.goals.get(address);
      const started = await fixture.client.goals.start({
        ...address,
        slotVersion,
        objective: "E2E_GOAL_STOP exercise stop and resume.",
      });
      expect(started).toMatchObject({ status: "active", used: { runs: "0" } });
      await within(gate.arrived.promise, "the goal-owned model request");

      const paused = await fixture.client.goals.stop(started);
      expect(paused.status).toBe("paused");
      await within(gate.closed.promise, "the stopped goal provider connection to close");
      gate.release.resolve();
      fixture.providerGate = undefined;
      expect((await fixture.client.goals.get(address)).current).toMatchObject({
        sessionId: session.card.session.id,
        status: "paused",
        reason: { code: "stoppedByUser" },
        used: { runs: "1" },
      });
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [
          expect.objectContaining({
            outcome: { kind: "canceled", unresolved: [] },
            status: "finished",
          }),
        ],
      });

      const waitForGoal = await watchGoal(fixture.client, sessionId);
      await expect(fixture.client.goals.resume(paused)).resolves.toMatchObject({
        sessionId: session.card.session.id,
        status: "active",
        used: { runs: "1" },
      });
      await waitForGoal(null);
      const runs = await fixture.client.runs.list({ sessionId });
      expect(runs.items).toHaveLength(2);
      expect(runs.items.filter((run) => run.outcome?.kind === "canceled")).toHaveLength(1);
      expect(runs.items.filter((run) => run.outcome?.kind === "completed")).toHaveLength(1);
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);
});
