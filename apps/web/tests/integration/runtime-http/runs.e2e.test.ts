import { parseJSON, stringifyJSON, type JSONValue } from "@frame/sdk/json";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import {
  asRunId,
  asSegmentId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
  RpcConnectionError,
  RpcProtocolError,
} from "@flame/runtime-client";
import { wireMethodRequiresIdempotency, type WireMethodName } from "@flame/runtime-client/methods";
import {
  HTTP_HEADERS,
  PROTOCOL_VERSION,
  RPC_HTTP,
  runEventIsReplayable,
  type RunEvent,
} from "@flame/runtime-client/wire";
import { createProviderGate } from "./fakeProvider";
import {
  collectRunEvents,
  collectSessionRuntimeEvents,
  nextSingleSessionChange,
  originalOpeningEvents,
  watchRuntimeEvents,
  within,
} from "./observation";
import { useRuntimeFixture } from "./fixture";
import { MemoryMutationStorage } from "./mutationStorage";

const unconfirmedModelOutcome = {
  type: "lost",
  loss: expect.objectContaining({ reason: "unresolvedModelCall" }),
  unresolvedEffects: [
    expect.objectContaining({
      cause: "termination",
      detail: expect.stringContaining("model provider: exchange is unconfirmed"),
    }),
  ],
};

const sseCursorLine = /^id: .+\n/m;

function patchSSEEnvelope(frame: string, fields: Record<string, JSONValue>): string {
  return frame.replace(/^data: (.+)$/m, (_, encoded) => {
    const notification = parseJSON(encoded) as Record<string, JSONValue>;
    return `data: ${stringifyJSON({ ...notification, ...fields })}`;
  });
}

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: runs", () => {
  const fixture = useRuntimeFixture("runs", {
    packages: ["feedback", "plans", "providers", "trajectory"],
  });

  it("drains every retained byte even when the first page already reports exit", async () => {
    const { client } = fixture;
    const session = await client.sessions.create({ workspace: { path: fixture.root } });
    const sessionId = asSessionId(session.id);
    const started = await client.runs.start({
      sessionId,
      input: [{ type: "text", text: "E2E_APPROVAL print the build log." }],
    });
    await collectRunEvents(originalOpeningEvents(started));
    const runId = asRunId(started.result.runId);
    const pending = await client.interrupts.list({ rootRunId: runId });
    const approval = pending.data[0]?.interrupts[0];
    if (approval?.type !== "approval") throw new Error("expected a shell approval");

    const { events } = await watchRuntimeEvents(client, { topics: ["shells.changed"] });
    // Split the first UTF-8 character across the 256 KiB page boundary.
    const resumed = await client.runs.resume({
      runId,
      responses: [
        {
          itemId: approval.itemId,
          response: {
            type: "approval",
            decision: "approve",
            editedArgs: { command: "printf '%0262143d中文' 0", description: "Print the build log" },
          },
        },
      ],
    });
    await collectRunEvents(originalOpeningEvents(resumed));
    await nextSingleSessionChange(events, "shells.changed", sessionId);
    const shells = client.sessions.shells;
    const [shell] = (await shells.list(sessionId)).data;
    if (!shell || shell.exit?.code !== 0) throw new Error("missing completed command log");
    const ref = { sessionId, shellId: shell.id };
    const log = await shells.subscribe(ref);
    const chunks: Buffer[] = [];
    for await (const page of log.events) {
      expect(page.exit?.code).toBe(0);
      chunks.push(Buffer.from(page.base64, "base64"));
    }
    expect(Buffer.concat(chunks).toString()).toBe("0".repeat(262143) + "中文");
    await shells.release(ref);
    await nextSingleSessionChange(events, "shells.changed", sessionId);
    expect((await shells.list(sessionId)).data).toEqual([]);
  }, 30_000);

  it("returns the original acceptance without opening another observation", async () => {
    const session = await fixture.client.sessions.create();
    const sessionId = asSessionId(session.id);
    const gate = createProviderGate("E2E_REPLAY_RECEIPT");
    fixture.providerGate = gate;
    let original: Response | undefined;
    let replayMediaType: string | null = null;
    const client = fixture.createRuntimeClient(async (input, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "runs.start")
        return fetch(input, init);
      original = await fetch(input, { ...init, signal: null });
      await within(gate.arrived.promise, "the original Run to reach the provider");
      const replay = await fetch(input, init);
      replayMediaType = replay.headers.get(HTTP_HEADERS.contentType);
      return replay;
    });
    try {
      const replay = await client.runs.start({
        sessionId,
        input: [{ type: "text", text: "E2E_REPLAY_RECEIPT retain this original acceptance." }],
      });
      expect(replayMediaType).toContain(RPC_HTTP.documentMediaType);
      expect(replay.observation).toEqual({ type: "snapshot", sessionId });
      if (!original) throw new Error("the original Start response was not captured");
      expect(original.headers.get(HTTP_HEADERS.contentType)).toContain(RPC_HTTP.streamMediaType);
      gate.release.resolve();
      const body = await original.text();
      const opening = [...body.matchAll(/^data: (.+)$/gm)].map((match) => parseJSON(match[1]!));
      expect(opening.length).toBeGreaterThan(1);
      expect(opening[0]).toMatchObject({ result: replay.result });
      await fixture.client.sessions.delete(sessionId);
    } finally {
      gate.release.resolve();
      if (original && !original.bodyUsed) await original.body?.cancel();
      await client.close();
      fixture.providerGate = undefined;
    }
  });

  describe("with an incumbent Run awaiting its model", () => {
    const gate = createProviderGate("E2E_OVERLAPPING_START");
    let sessionId: ReturnType<typeof asSessionId>;
    let incumbent: Awaited<ReturnType<typeof fixture.client.runs.start>>;

    beforeEach(async () => {
      fixture.providerGate = gate;
      const session = await fixture.client.sessions.create({ title: "Overlapping start attempts" });
      sessionId = asSessionId(session.id);
      incumbent = await fixture.client.runs.start({
        sessionId,
        input: [{ type: "text", text: "E2E_OVERLAPPING_START hold the incumbent Run." }],
      });
      await within(gate.arrived.promise, "the incumbent Run's model request");
    });

    afterEach(() => {
      gate.release.resolve();
      fixture.providerGate = undefined;
    });

    it("settles overlapping Start attempts from the Runtime's accepted receipt", async () => {
      const refusalReady = Promise.withResolvers<void>();
      const releaseRefusal = Promise.withResolvers<void>();
      const retryReady = Promise.withResolvers<void>();
      const releaseRetry = Promise.withResolvers<void>();
      let starts = 0;
      const client = fixture.createRuntimeClient(async (input, init) => {
        if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "runs.start")
          return fetch(input, init);
        if (++starts === 1) {
          const response = await fetch(input, init);
          refusalReady.resolve();
          await releaseRefusal.promise;
          return response;
        }
        retryReady.resolve();
        await releaseRetry.promise;
        return fetch(input, init);
      });
      try {
        const first = client.runs.start({
          sessionId,
          input: [{ type: "text", text: "Start after the incumbent finishes." }],
        });
        const refusal = first.catch((error: unknown) => error);
        await within(refusalReady.promise, "the Runtime's original Start refusal");
        gate.release.resolve();
        const retry = first.retry();
        expect(retry.idempotencyKey).toBe(first.idempotencyKey);
        await within(retryReady.promise, "the overlapping Start to reach dispatch");
        releaseRefusal.resolve();
        await expect(refusal).resolves.toMatchObject({
          data: { type: "session_has_active_run" },
          recordedOutcome: false,
        });
        await collectRunEvents(originalOpeningEvents(incumbent));
        releaseRetry.resolve();
        const accepted = await retry;
        await expect(first.retry()).resolves.toMatchObject({ result: accepted.result });
        expect(starts).toBe(2);
        const { data: runs } = await fixture.client.runs.list({ sessionId });
        expect(runs.map((run) => run.id).sort()).toEqual(
          [incumbent.result.runId, accepted.result.runId].sort(),
        );
      } finally {
        releaseRefusal.resolve();
        releaseRetry.resolve();
        await client.close();
      }
    });
  });

  it("streams a complete run and reconciles its durable state", async () => {
    const session = await fixture.client.sessions.create({
      workspace: { path: fixture.root },
      title: "HTTP run lifecycle",
    });
    const started = await fixture.client.runs.start({
      sessionId: asSessionId(session.id),
      input: [{ type: "text", text: "E2E_RUN complete without tools." }],
    });
    const runId = asRunId(started.result.runId);
    const events = await collectRunEvents(originalOpeningEvents(started));

    expect(events.at(0)?.event.type).toBe("segment.started");
    expect(events.some((event) => event.event.type === "item.delta")).toBe(true);
    expect(events.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "finished", outcome: { type: "completed" } },
    });
    const finished = await fixture.client.runs.get(runId);
    expect(finished).toMatchObject({
      id: runId,
      sessionId: session.id,
      status: "finished",
      outcome: { type: "completed" },
    });
    const summary = await fixture.client.sessions.get(asSessionId(session.id));
    expect(summary.lastActivityAt).toBe(finished.finishedAt);
    expect(summary.updatedAt).toBe(session.updatedAt);
    expect(summary.revision).toBe(session.revision);
    await expect(
      fixture.client.items.list({ scope: { type: "session", sessionId: session.id } }),
    ).resolves.toMatchObject({
      data: expect.arrayContaining([
        expect.objectContaining({ type: "userMessage", runId: started.result.runId }),
        expect.objectContaining({ type: "agentMessage", runId: started.result.runId }),
      ]),
    });
    await expect(fixture.client.usage.session(asSessionId(session.id))).resolves.toMatchObject({
      total: { inputTokens: 8, outputTokens: 4 },
      coverage: { calls: 1, completedCalls: 1, reportedCalls: 1 },
      byModel: [
        expect.objectContaining({
          key: "openai-compatible/e2e-model",
          total: { inputTokens: 8, outputTokens: 4 },
        }),
      ],
    });
  }, 30_000);

  async function expectStartToRejectCursor(cursor: string) {
    const sessionId = asSessionId((await fixture.client.sessions.create()).id);
    try {
      const response = await fixture.postRPC(
        "runs.start",
        {
          sessionId,
          input: [{ type: "text", text: "E2E_RUN a cursor cannot admit this request." }],
        },
        {
          Accept: `${RPC_HTTP.documentMediaType}, ${RPC_HTTP.streamMediaType}`,
          [HTTP_HEADERS.idempotencyKey]: "opening-with-subscription-cursor",
          [HTTP_HEADERS.lastEventId]: cursor,
        },
      );
      expect(response.headers.get(HTTP_HEADERS.contentType)).toContain(RPC_HTTP.documentMediaType);
      expect(parseJSON(await response.text())).toMatchObject({
        error: { data: { problem: { type: "invalid_params" } } },
      });
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({ data: [] });
    } finally {
      await fixture.client.sessions.delete(sessionId);
    }
  }

  it("retains the committed SSE cursor across previews and refuses it on a new Run", async () => {
    const session = await fixture.client.sessions.create();
    const transport = createHttpTransport({
      baseUrl: fixture.baseUrl,
      localToken: fixture.localToken,
    });
    try {
      await transport.send(
        {
          jsonrpc: "2.0",
          id: "preview-cursor",
          method: "runs.start",
          params: {
            sessionId: session.id,
            input: [{ type: "text", text: "E2E_RUN publish live previews." }],
          },
        },
        undefined,
        { idempotencyKey: crypto.randomUUID() },
      );
      let committed: string | undefined;
      let previews = 0;
      for await (const frame of transport.recv()) {
        if (frame.type === "streamEnd") {
          if (frame.error) throw frame.error;
          break;
        }
        if ("error" in frame.message) throw new Error(frame.message.error.message);
        if (!("method" in frame.message)) continue;
        const event = frame.message.params as RunEvent;
        if (runEventIsReplayable(event.event.type)) committed = event.eventId;
        else {
          // Drain the Run so session deletion cannot mask a cursor failure.
          expect.soft(committed).toBeTruthy();
          expect.soft(frame.metadata?.eventStream?.cursor).toBe(committed);
          expect.soft(frame.metadata?.eventStream?.idSet).toBe(false);
          previews++;
        }
      }
      expect(previews).toBeGreaterThan(0);
      if (!committed) throw new Error("the source Run did not publish an event cursor");
      await within(
        expectStartToRejectCursor(committed),
        "a Run command to refuse the replay cursor",
      );
    } finally {
      await transport.close();
      await fixture.client.sessions.delete(asSessionId(session.id));
    }
  }, 30_000);

  it("retains unread Run events after the terminal frame closes the response", async () => {
    const closed = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (input, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "runs.start") {
        init?.signal?.addEventListener("abort", () => closed.resolve(), { once: true });
      }
      return fetch(input, init);
    });
    try {
      const session = await fixture.client.sessions.create({ workspace: { path: fixture.root } });
      const started = await client.runs.start({
        sessionId: asSessionId(session.id),
        input: [{ type: "text", text: "E2E_RUN complete before observation starts." }],
      });
      await within(closed.promise, "the completed Run response to close");
      const events = await collectRunEvents(originalOpeningEvents(started));
      expect(events.at(0)?.event.type).toBe("segment.started");
      expect(events.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: { type: "completed" } },
      });
    } finally {
      await client.close();
    }
  }, 30_000);

  it.each(["runId", "segmentId"] as const)(
    "refuses a root terminal with another Run's %s",
    async (field) => {
      const foreignSession = await fixture.client.sessions.create();
      const session = await fixture.client.sessions.create();
      const foreign = await fixture.client.runs.start({
        sessionId: asSessionId(foreignSession.id),
        input: [{ type: "text", text: "E2E_RUN complete a separate run." }],
      });
      await within(collectRunEvents(originalOpeningEvents(foreign)), "the separate Run to finish");
      const client = fixture.createRuntimeClient(async (input, init) => {
        const response = await fetch(input, init);
        if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "runs.start") return response;
        expect(response.headers.get(HTTP_HEADERS.contentType)).toContain(RPC_HTTP.streamMediaType);
        const frames = (await response.text()).split("\n\n");
        const terminal = frames.findIndex((frame) => frame.includes('"type":"segment.finished"'));
        if (terminal < 0) throw new Error("expected the root Run's terminal frame");
        frames[terminal] = frames[terminal]!.replace(/^(data: )(.*)$/m, (_, prefix, encoded) => {
          const notification = parseJSON(encoded) as { params: Record<string, JSONValue> };
          notification.params[field] = foreign.result[field];
          return prefix + stringifyJSON(notification);
        });
        return new Response(frames.join("\n\n"), {
          status: response.status,
          headers: response.headers,
        });
      });
      try {
        const opening = await client.runs.start({
          sessionId: asSessionId(session.id),
          input: [{ type: "text", text: "E2E_RUN finish with its original identity." }],
        });
        await expect(
          within(collectRunEvents(originalOpeningEvents(opening)), "the misaddressed Run frame"),
        ).rejects.toSatisfy(
          (error: unknown) =>
            error instanceof RpcProtocolError &&
            error.violations[0]?.path === `$.${field}` &&
            Boolean(error.requestId),
        );
        await expect(fixture.client.runs.get(asRunId(opening.result.runId))).resolves.toMatchObject(
          { status: "finished", outcome: { type: "completed" } },
        );
      } finally {
        await client.close();
        await fixture.client.sessions.delete(asSessionId(session.id));
        await fixture.client.sessions.delete(asSessionId(foreignSession.id));
      }
    },
    30_000,
  );

  it.each([
    {
      fault: "a mismatched replay cursor",
      path: "$.id",
      change: (frame: string, initialCursorLine: string) =>
        frame.replace(sseCursorLine, initialCursorLine),
    },
    {
      fault: "an omitted replay cursor",
      path: "$.id",
      change: (frame: string) => frame.replace(sseCursorLine, ""),
    },
    {
      fault: "a matching cursor carried only by a preceding control block",
      path: "$.id",
      change: (frame: string) => frame.replace(sseCursorLine, "$&\n"),
    },
    {
      fault: "a different event name",
      path: "$.event",
      change: (frame: string) => `event: diagnostic\n${frame}`,
    },
    {
      fault: "empty event data",
      path: "$",
      change: (frame: string) => frame.replace(/^data: .+$/m, "data:"),
    },
    {
      fault: "an undeclared JSON-RPC field",
      path: "$",
      change: (frame: string) => patchSSEEnvelope(frame, { undeclared: true }),
    },
    {
      fault: "an unknown notification method",
      path: "$.method",
      change: (frame: string) => patchSSEEnvelope(frame, { method: "notifications.unrecognized" }),
    },
  ] as const)(
    "refuses a Run's terminal SSE frame with $fault",
    async ({ change, path }) => {
      const session = await fixture.client.sessions.create();
      const sessionId = asSessionId(session.id);
      const client = fixture.createRuntimeClient(async (input, init) => {
        const response = await fetch(input, init);
        if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "runs.start") return response;
        expect(response.headers.get(HTTP_HEADERS.contentType)).toContain(RPC_HTTP.streamMediaType);
        const frames = (await response.text()).split("\n\n");
        const firstCursor = frames
          .find((frame) => sseCursorLine.test(frame))
          ?.match(sseCursorLine)?.[0];
        const terminal = frames.findIndex((frame) => frame.includes('"type":"segment.finished"'));
        if (!firstCursor || terminal < 0 || !sseCursorLine.test(frames[terminal]!))
          throw new Error("expected two replayable Run frames");
        frames[terminal] = change(frames[terminal]!, firstCursor);
        return new Response(frames.join("\n\n"), {
          status: response.status,
          headers: response.headers,
        });
      });
      try {
        const opening = await client.runs.start({
          sessionId,
          input: [{ type: "text", text: "E2E_RUN finish with replayable events." }],
        });
        await expect(
          within(collectRunEvents(originalOpeningEvents(opening)), "the malformed SSE frame"),
        ).rejects.toSatisfy(
          (error: unknown) =>
            error instanceof RpcProtocolError &&
            error.violations[0]?.path === path &&
            Boolean(error.requestId),
        );
        await expect(fixture.client.runs.get(asRunId(opening.result.runId))).resolves.toMatchObject(
          { status: "finished", outcome: { type: "completed" } },
        );
      } finally {
        await client.close();
        await fixture.client.sessions.delete(sessionId);
      }
    },
    30_000,
  );

  it.each([
    { fault: "notification before acknowledgement", phase: "opening", error: RpcProtocolError },
    { fault: "duplicate acknowledgement", phase: "observation", error: RpcProtocolError },
    {
      fault: "end before the root terminal event",
      phase: "observation",
      error: RpcConnectionError,
    },
  ] as const)(
    "refuses a Run stream with $fault",
    async ({ fault, phase, error }) => {
      const session = await fixture.client.sessions.create({ workspace: { path: fixture.root } });
      const sessionId = asSessionId(session.id);
      const gate = createProviderGate("E2E_SUBSCRIBE");
      fixture.providerGate = gate;
      const subscribed = Promise.withResolvers<void>();
      const client = fixture.createRuntimeClient(async (input, init) => {
        const response = await fetch(input, init);
        expect(response.headers.get(HTTP_HEADERS.contentType)).toContain(RPC_HTTP.streamMediaType);
        subscribed.resolve();
        const [acknowledgement, firstEvent, ...tail] = (await response.text()).split("\n\n");
        if (!acknowledgement?.includes('"result"') || !firstEvent?.includes('"method"'))
          throw new Error("expected Runtime acknowledgement followed by a Run event");
        const frames =
          fault === "end before the root terminal event"
            ? [acknowledgement, "", ""]
            : phase === "opening"
              ? [firstEvent, acknowledgement, ...tail]
              : [acknowledgement, acknowledgement, firstEvent, ...tail];
        return new Response(frames.join("\n\n"), {
          status: response.status,
          headers: response.headers,
        });
      });
      try {
        const started = await fixture.client.runs.start({
          sessionId,
          input: [{ type: "text", text: "E2E_SUBSCRIBE finish after the subscriber opens." }],
        });
        const runId = asRunId(started.result.runId);
        const segmentId = asSegmentId(started.result.segmentId);
        await within(gate.arrived.promise, "the held model request");
        const observation = client.runs.subscribe({ runId, segmentId }).then(
          async ({ events }) => {
            try {
              await collectRunEvents(events);
              return { type: "completed" };
            } catch (error) {
              return { type: "observation", error };
            }
          },
          (error: unknown) => {
            subscribed.reject(error);
            return { type: "opening", error };
          },
        );
        try {
          await within(subscribed.promise, "Runtime's response to the subscription");
          gate.release.resolve();
          expect(await within(observation, "the invalid observation to settle")).toEqual({
            type: phase,
            error: expect.any(error),
          });
        } finally {
          gate.release.resolve();
          const events = await collectRunEvents(originalOpeningEvents(started));
          expect(events.at(-1)?.event).toMatchObject({
            type: "segment.finished",
            run: { status: "finished", outcome: { type: "completed" } },
          });
        }
      } finally {
        gate.release.resolve();
        fixture.providerGate = undefined;
        await client.close();
        await fixture.client.sessions.delete(sessionId);
      }
    },
    30_000,
  );

  it("reattaches to a live segment before releasing the in-flight model", async () => {
    const gate = createProviderGate("E2E_SUBSCRIBE");
    fixture.providerGate = gate;
    try {
      const session = await fixture.client.sessions.create({
        workspace: { path: fixture.root },
        title: "HTTP run reattach",
      });
      const started = await fixture.client.runs.start({
        sessionId: asSessionId(session.id),
        input: [{ type: "text", text: "E2E_SUBSCRIBE hold the model request." }],
      });
      await within(gate.arrived.promise, "the reattach model request");

      const attached = await fixture.client.runs.subscribe({
        runId: asRunId(started.result.runId),
        segmentId: asSegmentId(started.result.segmentId),
      });
      expect(attached.result).toMatchObject({
        runId: started.result.runId,
        segmentId: started.result.segmentId,
        headEventId: expect.stringMatching(/^evt_/),
      });

      gate.release.resolve();
      const [openingEvents, attachedEvents] = await within(
        Promise.all([
          collectRunEvents(originalOpeningEvents(started)),
          collectRunEvents(attached.events),
        ]),
        "both run streams to finish",
      );
      expect(openingEvents.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: { type: "completed" } },
      });
      expect(attachedEvents.some((event) => event.event.type === "item.delta")).toBe(true);
      expect(attachedEvents.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: { type: "completed" } },
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("replays retained Run events while leaving previous previews behind", async () => {
    const session = await fixture.client.sessions.create({ workspace: { path: fixture.root } });
    const sessionId = asSessionId(session.id);
    const gate = createProviderGate("E2E_SUBSCRIBE");
    fixture.providerGate = gate;
    const replaying = createFlameClient(createHttpTransport({ baseUrl: fixture.baseUrl }), {
      capabilities: () => fixture.negotiated,
      requestMeta: () => ({
        protocolVersion: PROTOCOL_VERSION,
        clientCapabilities: {
          features: { childRuns: { enabled: true } },
          interruptTypes: ["approval", "question"],
          excludedEphemeralEvents: ["item.delta"],
        },
      }),
    });
    try {
      const opening = await fixture.client.runs.start({
        sessionId,
        input: [{ type: "text", text: "E2E_SUBSCRIBE hold at the live preview." }],
      });
      await within(gate.arrived.promise, "the held model request");
      const live = originalOpeningEvents(opening)[Symbol.asyncIterator]();
      try {
        const previous = await within(
          (async () => {
            const events: RunEvent[] = [];
            for (;;) {
              const next = await live.next();
              if (next.done) throw new Error("Run ended before its model preview");
              events.push(next.value);
              if (next.value.event.type === "segment.progress") return events;
            }
          })(),
          "the initial live Run events",
        );
        const started = previous.find((event) => event.event.type === "segment.started");
        const committed = previous.find((event) => event.event.type === "item.completed");
        const preview = previous.at(-1);
        if (!started || !committed || !preview) throw new Error("expected the Run's initial facts");

        const replay = await replaying.runs.subscribe(
          {
            runId: asRunId(opening.result.runId),
            segmentId: asSegmentId(opening.result.segmentId),
          },
          undefined,
          { lastEventId: started.eventId },
        );
        gate.release.resolve();
        const [events, liveTail] = await within(
          Promise.all([
            collectRunEvents(replay.events),
            collectRunEvents({ [Symbol.asyncIterator]: () => live }),
          ]),
          "replay and live delivery",
        );
        const ids = events.map(({ eventId }) => eventId);
        expect(ids).toContain(committed.eventId);
        expect(ids).not.toContain(preview.eventId);
        expect(liveTail.some(({ event }) => event.type === "item.delta")).toBe(true);
        expect(events.some(({ event }) => event.type === "item.delta")).toBe(false);
        expect(events.at(-1)?.event).toMatchObject({
          type: "segment.finished",
          run: { status: "finished", outcome: { type: "completed" } },
        });
      } finally {
        await live.return?.();
      }
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      await replaying.close();
      await fixture.client.sessions.delete(sessionId);
    }
  }, 30_000);

  it("delivers committed Run events when a consumer stops reading model previews", async () => {
    const session = await fixture.client.sessions.create({ workspace: { path: fixture.root } });
    const sessionId = asSessionId(session.id);
    const textChunks = Array.from(
      { length: fixture.negotiated.limits.runReplay.maxEvents + 1_024 },
      () => "x",
    );
    const gate = createProviderGate("E2E_BUFFERED_PREVIEWS", { textChunks });
    fixture.providerGate = gate;
    const settled = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (input, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "runs.start") {
        init?.signal?.addEventListener("abort", () => settled.resolve(), { once: true });
      }
      return fetch(input, init);
    }, "buffered-preview-client");
    try {
      const opening = await client.runs.start({
        sessionId,
        input: [{ type: "text", text: "E2E_BUFFERED_PREVIEWS stream the answer in small pieces." }],
      });
      await within(gate.arrived.promise, "the provider to start the preview burst");
      const live = await fixture.client.runs.subscribe({
        runId: asRunId(opening.result.runId),
        segmentId: asSegmentId(opening.result.segmentId),
      });
      gate.release.resolve();

      // Start the drain deadline at the live tail, after the provider has generated the burst.
      const committed: string[] = [];
      let livePreviews = 0;
      for await (const { event, eventId } of live.events) {
        if (event.type === "item.delta") livePreviews++;
        if (runEventIsReplayable(event.type)) committed.push(eventId);
      }
      await within(settled.promise, "the SDK to finish its unread Run observation");

      const events = await collectRunEvents(originalOpeningEvents(opening));
      const head = events.findIndex(({ eventId }) => eventId === live.result.headEventId);
      expect(head).toBeGreaterThanOrEqual(0);
      const tail = events.slice(head + 1);
      const bufferedPreviews = tail.filter(({ event }) => event.type === "item.delta").length;
      expect(bufferedPreviews).toBeLessThan(livePreviews);
      expect(
        tail.filter(({ event }) => runEventIsReplayable(event.type)).map(({ eventId }) => eventId),
      ).toEqual(committed);
      expect(events.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: { type: "completed" } },
      });
      const answer = events.flatMap(({ event }) =>
        event.type === "item.completed" && event.item.type === "agentMessage"
          ? event.item.content ?? []
          : [],
      );
      expect(answer).toMatchObject([{ type: "text", text: textChunks.join("") }]);
      await fixture.client.sessions.delete(sessionId);
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      await client.close();
    }
  }, 30_000);

  it("applies steering only after the in-flight model boundary", async () => {
    const gate = createProviderGate("E2E_STEER");
    fixture.providerGate = gate;
    try {
      const session = await fixture.client.sessions.create({
        workspace: { path: fixture.root },
        title: "HTTP run steering",
      });
      const started = await fixture.client.runs.start({
        sessionId: asSessionId(session.id),
        input: [{ type: "text", text: "E2E_STEER hold the first model boundary." }],
      });
      await within(gate.arrived.promise, "the steer model request");

      const input = [{ type: "text", text: "Include the queued steering instruction." }] as const;
      const steering = fixture.client.runs.steer(
        asRunId(started.result.runId),
        asSegmentId(started.result.segmentId),
        [...input],
      );
      const accepted = await steering;
      const namespace = fixture.negotiated.limits.idempotency.namespace;
      const query = {
        namespace,
        operation: "steer" as const,
        key: steering.idempotencyKey,
      };
      const receipt = await fixture.client.runs.getAcceptance(query);
      expect(receipt).toMatchObject({ type: "accepted", userItemId: accepted.userItemId });
      gate.release.resolve();

      const events = await within(
        collectRunEvents(originalOpeningEvents(started)),
        "the steered run stream to finish",
      );
      const steeredMessage = events.find(
        (event) =>
          event.event.type === "item.completed" &&
          event.event.item.type === "userMessage" &&
          event.event.item.input.some(
            (block) =>
              block.type === "text" && block.text === "Include the queued steering instruction.",
          ),
      );
      expect(steeredMessage?.event).toMatchObject({
        type: "item.completed",
        item: { id: accepted.userItemId },
      });
      expect(events.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: { type: "completed" } },
      });
      await expect(fixture.client.runs.getAcceptance(query)).resolves.toEqual(receipt);
      expect(receipt).toEqual({
        type: "accepted",
        sessionId: session.id,
        runId: started.result.runId,
        segmentId: started.result.segmentId,
        userItemId: accepted.userItemId,
        input,
      });
      await expect(
        fixture.client.items.list({ scope: { type: "run", runId: started.result.runId } }),
      ).resolves.toMatchObject({
        data: expect.arrayContaining([
          expect.objectContaining({
            type: "userMessage",
            input: expect.arrayContaining([
              { type: "text", text: "Include the queued steering instruction." },
            ]),
          }),
        ]),
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("recovers the original Steer and keeps a second identical instruction distinct", async () => {
    const gate = createProviderGate("E2E_SHARED_STEER");
    fixture.providerGate = gate;
    const dispatchOpened = Promise.withResolvers<void>();
    const allowDispatch = Promise.withResolvers<void>();
    const mutationStorage = new MemoryMutationStorage();
    const openClient = (fetch?: typeof globalThis.fetch) =>
      createFlameClient(createHttpTransport({ baseUrl: fixture.baseUrl, fetch }), {
        capabilities: () => fixture.negotiated,
        mutationStorage,
      });
    const original = openClient(async (input, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "runs.steer") {
        dispatchOpened.resolve();
        await allowDispatch.promise;
      }
      return fetch(input, init);
    });
    let receiptAvailable = true;
    const recovering = openClient((input, init) => {
      if (
        !receiptAvailable &&
        new Headers(init?.headers).get(HTTP_HEADERS.method) === "runs.getAcceptance"
      ) {
        return Promise.resolve(new Response(null, { status: 503 }));
      }
      return fetch(input, init);
    });
    try {
      const session = await fixture.client.sessions.create({ title: "Shared Steer recovery" });
      const started = await fixture.client.runs.start({
        sessionId: asSessionId(session.id),
        input: [{ type: "text", text: "E2E_SHARED_STEER hold the model boundary." }],
      });
      await within(gate.arrived.promise, "the held model request");
      const runId = asRunId(started.result.runId);
      const steerText = "Apply the recovered instruction once.";
      const first = original.runs.steer(runId, asSegmentId(started.result.segmentId), [
        { type: "text", text: steerText },
      ]);
      const originalResult = first.then(
        (value) => ({ value }),
        (error: unknown) => ({ error }),
      );
      await within(dispatchOpened.promise, "the original Steer dispatch");
      const pending = (await recovering.runs.recoverCommands()).find(
        (command) => command.idempotencyKey === first.idempotencyKey,
      );
      if (pending?.operation !== "steer") throw new Error("expected the original Steer");
      expect(pending.observation.type).toBe("notRecorded");

      const retry = pending.retry();
      expect(retry.idempotencyKey).toBe(first.idempotencyKey);
      const accepted = await retry;
      expect(accepted.type).toBe("accepted");
      expect(mutationStorage.size).toBe(0);

      allowDispatch.resolve();
      expect(await originalResult).toEqual({ value: accepted });
      expect(mutationStorage.size).toBe(0);

      receiptAvailable = false;
      const stale = pending.retry();
      await expect(stale).rejects.toMatchObject({ name: "MutationLookupError" });
      const entriesAfterRefusedLookup = mutationStorage.size;
      receiptAvailable = true;
      const reobserved = stale.retry();
      expect(mutationStorage.size).toBe(0);
      await expect(reobserved).resolves.toEqual(accepted);
      expect(mutationStorage.size).toBe(0);
      expect(entriesAfterRefusedLookup).toBe(0);

      const second = original.runs.steer(runId, asSegmentId(started.result.segmentId), [
        { type: "text", text: steerText },
      ]);
      const another = await second;
      expect(second.idempotencyKey).not.toBe(first.idempotencyKey);
      expect(another.userItemId).not.toBe(accepted.userItemId);
      gate.release.resolve();
      const events = await collectRunEvents(originalOpeningEvents(started));
      const inputs = events.flatMap(({ event }) =>
        event.type === "item.completed" &&
        event.item.type === "userMessage" &&
        event.item.input.some((block) => block.type === "text" && block.text === steerText)
          ? [event.item.id]
          : [],
      );
      expect(inputs).toEqual([accepted.userItemId, another.userItemId]);
    } finally {
      allowDispatch.resolve();
      gate.release.resolve();
      fixture.providerGate = undefined;
      await Promise.all([original.close(), recovering.close()]);
    }
  }, 30_000);

  it("preserves an unconfirmed model outcome when cancellation closes its stream", async () => {
    const gate = createProviderGate("E2E_CANCEL");
    fixture.providerGate = gate;
    try {
      const session = await fixture.client.sessions.create({
        workspace: { path: fixture.root },
        title: "HTTP run cancellation",
      });
      const started = await fixture.client.runs.start({
        sessionId: asSessionId(session.id),
        input: [{ type: "text", text: "E2E_CANCEL hold the model request." }],
      });
      const runId = asRunId(started.result.runId);
      await within(gate.arrived.promise, "the cancel model request");

      await expect(
        fixture.client.runs.cancel(runId, "HTTP cancellation E2E"),
      ).rejects.toMatchObject({
        data: { type: "run_finished" },
      });
      await within(gate.closed.promise, "the canceled provider connection to close");

      const events = await within(
        collectRunEvents(originalOpeningEvents(started)),
        "the canceled run stream to finish",
      );
      expect(events.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: unconfirmedModelOutcome },
      });
      await expect(fixture.client.runs.get(runId)).resolves.toMatchObject({
        id: runId,
        status: "finished",
        outcome: unconfirmedModelOutcome,
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("forks a visible durable conversation at the selected run boundary", async () => {
    const source = await fixture.client.sessions.create({
      workspace: { path: fixture.root },
      title: "HTTP fork source",
    });
    const started = await fixture.client.runs.start({
      sessionId: asSessionId(source.id),
      input: [{ type: "text", text: "E2E_FORK preserve this visible turn." }],
    });
    const forkRunEvents = await collectRunEvents(originalOpeningEvents(started));
    expect(forkRunEvents.filter((event) => event.event.type === "item.completed")).toHaveLength(2);
    const sourceRuns = await fixture.client.runs
      .list({ sessionId: asSessionId(source.id) })
      .autoPagingToArray();
    const sourceItems = await fixture.client.items
      .list({ scope: { type: "session", sessionId: asSessionId(source.id) } })
      .autoPagingToArray();
    expect(sourceRuns).toHaveLength(1);
    expect(sourceRuns[0]?.metrics.steps).toBe(1);
    expect(sourceItems).toHaveLength(2);

    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["sessions.changed", "runs.changed"],
    });

    const fork = await fixture.client.sessions.fork({
      sessionId: asSessionId(source.id),
      fromRunId: asRunId(started.result.runId),
      title: "HTTP visible fork",
    });
    await nextSingleSessionChange(runtimeEvents, "sessions.changed", fork.id);
    await expect(
      nextSingleSessionChange(runtimeEvents, "runs.changed", fork.id),
    ).resolves.toMatchObject({
      runIds: [expect.not.stringMatching(started.result.runId)],
    });
    const forkRuns = await fixture.client.runs
      .list({ sessionId: asSessionId(fork.id) })
      .autoPagingToArray();
    expect(forkRuns).toHaveLength(1);
    expect(forkRuns[0]).toMatchObject({ sessionId: fork.id, status: "finished" });
    expect(forkRuns[0]?.id).not.toBe(started.result.runId);
    const forkItems = await fixture.client.items
      .list({ scope: { type: "session", sessionId: asSessionId(fork.id) } })
      .autoPagingToArray();
    expect(forkItems).toHaveLength(2);
    expect(forkItems).toEqual([
      expect.objectContaining({
        type: "userMessage",
        input: [{ type: "text", text: "E2E_FORK preserve this visible turn." }],
      }),
      expect.objectContaining({
        type: "agentMessage",
        content: [{ type: "text", text: "HTTP runtime lifecycle complete." }],
      }),
    ]);
    expect(forkItems.every((item) => item.runId === forkRuns[0]?.id)).toBe(true);
  }, 30_000);

  it("round-trips exports, rollback state and aggregate invalidations", async () => {
    const source = await fixture.client.sessions.create({
      workspace: { path: fixture.root },
      title: "HTTP transfer lifecycle",
    });
    const first = await fixture.client.runs.start({
      sessionId: asSessionId(source.id),
      input: [{ type: "text", text: "E2E_PLAN preserve this plan in the archive." }],
    });
    const firstEvents = await collectRunEvents(originalOpeningEvents(first));
    const livePlan = firstEvents.find(
      ({ event }) =>
        event.type === "item.completed" &&
        event.item.type === "toolCall" &&
        event.item.tool.name === "set_plan",
    );
    expect(livePlan).toMatchObject({ event: { item: { tool: { category: "task" } } } });
    const second = await fixture.client.runs.start({
      sessionId: asSessionId(source.id),
      input: [{ type: "text", text: "E2E_TRANSFER remove and restore this turn." }],
    });
    await collectRunEvents(originalOpeningEvents(second));

    const jsonExport = await fixture.client.sessions.export(asSessionId(source.id), "json");
    if (!jsonExport.artifact) throw new Error("JSON export omitted its session artifact");
    expect(jsonExport).toMatchObject({ format: "json" });
    expect(jsonExport).not.toHaveProperty("markdown");
    expect(jsonExport.artifact).toMatchObject({
      session: { id: source.id, title: "HTTP transfer lifecycle" },
      runs: [{ id: first.result.runId }, { id: second.result.runId }],
      plan: [
        { description: "Inspect the runtime contract", status: "completed" },
        { description: "Verify frontend reconciliation", status: "in_progress" },
      ],
    });
    expect(jsonExport.artifact.items.length).toBeGreaterThanOrEqual(5);
    const archivedPlan = jsonExport.artifact.items.find(
      (item) => item.type === "toolCall" && item.tool.name === "set_plan",
    );
    if (archivedPlan?.type !== "toolCall") throw new Error("the archive omitted the plan tool call");
    expect(archivedPlan.tool).not.toHaveProperty("category");

    const rejected = await fixture.postRPC(
      "sessions.import",
      {
        artifact: {
          ...jsonExport.artifact,
          items: jsonExport.artifact.items.map((item) =>
            item.id === archivedPlan.id
              ? { ...archivedPlan, tool: { ...archivedPlan.tool, category: "task" } }
              : item,
          ),
        },
      },
      {
        [HTTP_HEADERS.method]: "sessions.import",
        [HTTP_HEADERS.idempotencyKey]: crypto.randomUUID(),
      },
    );
    expect(parseJSON(await rejected.text())).toMatchObject({
      error: { data: { problem: { type: "invalid_params" } } },
    });

    const markdownExport = await fixture.client.sessions.export(asSessionId(source.id), "md");
    expect(markdownExport).toEqual({
      format: "md",
      markdown: expect.stringContaining("# HTTP transfer lifecycle"),
    });
    expect(markdownExport.markdown).toContain("E2E_PLAN preserve this plan in the archive.");
    expect(markdownExport.markdown).toContain("E2E_TRANSFER remove and restore this turn.");

    const aggregateTopics = [
      "sessions.changed",
      "runs.changed",
      "interrupts.changed",
      "goals.changed",
      "plan.changed",
    ] as const;
    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: [...aggregateTopics],
    });

    const rolledBack = await fixture.client.sessions.rollback({
      sessionId: asSessionId(source.id),
      toRunId: asRunId(first.result.runId),
      expectedLastRootRunId: second.result.runId,
      expectedWorkspacePath: source.workspace.ref.path,
      restoreType: "history",
    });
    expect(rolledBack.droppedRuns).toEqual([
      expect.objectContaining({
        run: expect.objectContaining({ id: second.result.runId }),
        userInput: [{ type: "text", text: "E2E_TRANSFER remove and restore this turn." }],
      }),
    ]);
    expect(
      (await collectSessionRuntimeEvents(runtimeEvents, aggregateTopics, source.id)).map(
        (event) => event.type,
      ),
    ).toEqual(aggregateTopics);
    const rolledRuns = await fixture.client.runs
      .list({ sessionId: asSessionId(source.id) })
      .autoPagingToArray();
    const rolledItems = await fixture.client.items
      .list({ scope: { type: "session", sessionId: asSessionId(source.id) } })
      .autoPagingToArray();
    expect(rolledRuns.map((run) => run.id)).toEqual([first.result.runId]);
    expect(rolledItems.every((item) => item.runId === first.result.runId)).toBe(true);
    await expect(fixture.client.plan.get(asSessionId(source.id))).resolves.toMatchObject({
      state: { steps: jsonExport.artifact.plan },
    });

    const imported = await fixture.client.sessions.import(jsonExport.artifact);
    expect(imported.session.id).toBe(source.id);
    expect(imported.session.revision).toBeGreaterThan(rolledBack.session.revision);
    expect(
      (await collectSessionRuntimeEvents(runtimeEvents, aggregateTopics, source.id)).map(
        (event) => event.type,
      ),
    ).toEqual(aggregateTopics);
    const restoredRuns = await fixture.client.runs
      .list({ sessionId: asSessionId(source.id) })
      .autoPagingToArray();
    const restoredItems = await fixture.client.items
      .list({ scope: { type: "session", sessionId: asSessionId(source.id) } })
      .autoPagingToArray();
    expect(restoredRuns.map((run) => run.id)).toEqual([second.result.runId, first.result.runId]);
    expect(restoredItems).toHaveLength(jsonExport.artifact.items.length);
    expect(restoredItems.find(({ id }) => id === archivedPlan.id)).toMatchObject({
      tool: { ...archivedPlan.tool, category: "task" },
    });
    await expect(fixture.client.plan.get(asSessionId(source.id))).resolves.toMatchObject({
      state: { steps: jsonExport.artifact.plan },
    });

    const continued = await fixture.client.runs.start({
      sessionId: asSessionId(source.id),
      input: [{ type: "text", text: "E2E_TRANSFER continue after import." }],
    });
    const continuedEvents = await collectRunEvents(originalOpeningEvents(continued));
    expect(continuedEvents.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "finished", outcome: { type: "completed" } },
    });
  }, 30_000);

  it("aggregates durable usage and records a provider-owned assessment", async () => {
    const session = await fixture.client.sessions.create({
      workspace: { path: fixture.root },
      title: "HTTP usage and feedback",
    });
    const started = await fixture.client.runs.start({
      sessionId: asSessionId(session.id),
      input: [{ type: "text", text: "E2E_USAGE produce metered output." }],
    });
    await collectRunEvents(originalOpeningEvents(started));
    await expect(fixture.client.runs.get(asRunId(started.result.runId))).resolves.toMatchObject({
      provider: "openai-compatible",
      model: "e2e-model",
      status: "finished",
    });
    const items = await fixture.client.items
      .list({ scope: { type: "run", runId: asRunId(started.result.runId) } })
      .autoPagingToArray();
    const agentItem = items.find((item) => item.type === "agentMessage");
    if (!agentItem) throw new Error("metered run omitted its agent item");

    const assessment = {
      criteria: { completeness: "partiallyMet", traceability: "met" },
      text: " HTTP feedback marker ",
    };
    await expect(
      fixture.client.feedback.create({
        sessionId: session.id,
        runId: started.result.runId,
        itemId: agentItem.id,
        payload: JSON.stringify(assessment),
      }),
    ).resolves.toBeUndefined();
    const evidence = await fixture.client.sessions.exportTrajectory({
      sessionId: session.id,
    });
    expect(evidence.trajectory.annotations).toEqual([
      expect.objectContaining({
        sessionId: session.id,
        runId: started.result.runId,
        itemId: agentItem.id,
        source: expect.objectContaining({ contractRef: "flame.feedback.v2" }),
        content: assessment,
      }),
    ]);

    const usage = await fixture.client.usage.session(asSessionId(session.id));
    expect(usage.byModel).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          key: "openai-compatible/e2e-model",
          coverage: expect.objectContaining({ calls: 1 }),
        }),
      ]),
    );
    expect(usage.total.inputTokens).toBeGreaterThan(0);
    expect(usage.total.outputTokens).toBeGreaterThan(0);

    const summary = await fixture.client.usage.summary({ sinceDays: 30 });
    expect(summary).toMatchObject({
      total: {
        inputTokens: expect.any(Number),
        outputTokens: expect.any(Number),
      },
      sessions: expect.any(Number),
      runs: expect.any(Number),
      byProvider: expect.arrayContaining([
        expect.objectContaining({
          key: "openai-compatible",
          coverage: expect.objectContaining({ calls: expect.any(Number) }),
        }),
      ]),
      byModel: expect.arrayContaining([
        expect.objectContaining({
          key: "openai-compatible/e2e-model",
          coverage: expect.objectContaining({ calls: expect.any(Number) }),
        }),
      ]),
    });
    expect(summary.total.inputTokens).toBeGreaterThan(0);
    expect(summary.total.outputTokens).toBeGreaterThan(0);
    expect(summary.sessions).toBeGreaterThan(0);
    expect(summary.runs).toBeGreaterThan(0);
    for (const { method, params } of [
      { method: "feedback.create", params: {} },
      { method: "usage.summary", params: { sinceDays: -1 } },
    ] satisfies Array<{ method: WireMethodName; params: unknown }>) {
      const response = await fetch(`${fixture.baseUrl}/v2/rpc`, {
        method: "POST",
        headers: {
          Accept: "application/json",
          "Content-Type": "application/json",
          ...(wireMethodRequiresIdempotency(method)
            ? { "Idempotency-Key": crypto.randomUUID() }
            : {}),
        },
        body: JSON.stringify({ jsonrpc: "2.0", id: method, method, params }),
      });
      expect(response.status).toBe(200);
      await expect(response.json()).resolves.toMatchObject({
        error: { data: { problem: { type: "invalid_params" } } },
      });
    }
  }, 30_000);
});
