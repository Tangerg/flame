import { describe, expect, it } from "vitest";
import { asRunId, asSegmentId, asSessionId } from "@flame/runtime-client";
import { type ProviderGate, createProviderGate } from "./fakeProvider";
import {
  collectRunEvents,
  nextSingleSessionChange,
  originalOpeningEvents,
  watchRuntimeEvents,
  within,
} from "./observation";
import { useRuntimeFixture } from "./fixture";
import { faultStreamOpening, replayAfterCommitLoss } from "./transportFaults";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: run commands after lost responses", () => {
  const fixture = useRuntimeFixture("lost-run-responses", { packages: ["goals", "providers"] });

  it("keeps one Goal drive across lost start, stop and resume responses", async () => {
    const callAfterCommitLoss = replayAfterCommitLoss(
      fixture.createRuntimeClient,
      "runtime-http-goal-cutpoint-e2e",
    );
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP Goal replay cutpoints",
    });
    const sessionId = asSessionId(session.card.session.id);
    const { events } = await watchRuntimeEvents(fixture.client, { topics: ["goals.changed"] });
    const firstGate = createProviderGate("E2E_GOAL_REPLAY_CUTPOINT");
    let resumedGate: ProviderGate | undefined;
    fixture.providerGate = firstGate;

    try {
      const started = await callAfterCommitLoss("goals.start", (faultClient) =>
        faultClient.goals.start({
          sessionId,
          objective: "E2E_GOAL_REPLAY_CUTPOINT preserve one drive per command.",
        }),
      );
      expect(started).toMatchObject({ status: "active", used: { runs: 0 } });
      await within(firstGate.arrived.promise, "the replayed Goal's first model request");
      await nextSingleSessionChange(events, "goals.changed", session.card.session.id);
      await expect(fixture.client.goals.get(sessionId)).resolves.toMatchObject({
        status: "active",
        used: { runs: 0 },
      });
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [expect.objectContaining({ status: "running" })],
      });

      await expect(
        callAfterCommitLoss("goals.stop", (faultClient) => faultClient.goals.stop(started)),
      ).resolves.toBeUndefined();
      await within(
        firstGate.closed.promise,
        "the replay-stopped Goal provider connection to close",
      );
      firstGate.release.resolve();
      fixture.providerGate = undefined;
      await nextSingleSessionChange(events, "goals.changed", session.card.session.id);
      await expect(fixture.client.goals.get(sessionId)).resolves.toMatchObject({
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
      await expect(
        callAfterCommitLoss("goals.resume", (faultClient) => faultClient.goals.resume(started)),
      ).resolves.toMatchObject({ status: "active", used: { runs: 1 } });
      await within(resumedGate.arrived.promise, "the replayed Goal's resumed model request");
      await nextSingleSessionChange(events, "goals.changed", session.card.session.id);
      await expect(fixture.client.goals.get(sessionId)).resolves.toMatchObject({
        status: "active",
        used: { runs: 1 },
      });
      const resumedRuns = await fixture.client.runs.list({ sessionId });
      expect(resumedRuns.items).toHaveLength(2);
      expect(resumedRuns.items.filter((run) => run.status === "running")).toHaveLength(1);
      expect(resumedRuns.items.filter((run) => run.outcome?.kind === "canceled")).toHaveLength(1);

      await expect(fixture.client.goals.stop(started)).resolves.toBeUndefined();
      await within(resumedGate.closed.promise, "the cleanup Goal provider connection to close");
      await expect(fixture.client.goals.get(sessionId)).resolves.toMatchObject({
        status: "paused",
        used: { runs: 2 },
      });
    } finally {
      firstGate.release.resolve();
      resumedGate?.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("consumes one durable HITL answer when the resume stream acknowledgement is lost", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP HITL resume replay cutpoint",
    });
    const sessionId = asSessionId(session.card.session.id);
    const started = await fixture.client.runs.start({
      sessionId,
      input: [{ type: "text", text: "E2E_HITL ask before replaying the answer." }],
    });
    const runId = asRunId(started.result.runId);
    const startEvents = await collectRunEvents(originalOpeningEvents(started));
    expect(startEvents.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "waiting" },
      interrupts: expect.arrayContaining([expect.anything()]),
    });
    const pending = await fixture.client.interrupts.list({ rootRunId: runId });
    const question = pending.items[0]?.interrupts[0];
    if (!question || question.type !== "question") {
      throw new Error("Runtime did not persist the replay-cutpoint question");
    }

    const gate = createProviderGate("E2E_HITL");
    fixture.providerGate = gate;
    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["interrupts.changed"],
    });
    const fault = faultStreamOpening("runs.respond");
    const faultClient = fixture.createRuntimeClient(
      fault.fetch,
      "runtime-http-hitl-resume-cutpoint-e2e",
    );

    try {
      const resumed = await faultClient.runs.respond({
        runId,
        responses: [
          {
            itemId: question.itemId,
            response: { type: "answer", answers: [["Yes"]] },
          },
        ],
      });
      expect(fault.attempts()).toBe(1);
      expect(resumed.observation).toEqual({ type: "snapshot", sessionId });
      await within(gate.arrived.promise, "the resumed model request");
      const tail = await fixture.client.runs.subscribe({
        runId,
        segmentId: asSegmentId(resumed.result.segmentId),
        snapshot: {},
      });
      expect(tail.result.snapshot?.interrupts).toEqual([]);
      gate.release.resolve();
      expect(resumed.result.runId).toBe(started.result.runId);
      expect(resumed.result.segmentId).not.toBe(started.result.segmentId);
      const resumeEvents = await collectRunEvents(tail.events);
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
      const items = await fixture.client.items
        .list({ scope: { type: "run", runId } })
        .autoPagingToArray();
      expect(
        items.filter(
          (item) =>
            item.type === "question" &&
            item.status === "completed" &&
            JSON.stringify(item.question?.answers) === JSON.stringify([["Yes"]]),
        ),
      ).toHaveLength(1);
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
});
