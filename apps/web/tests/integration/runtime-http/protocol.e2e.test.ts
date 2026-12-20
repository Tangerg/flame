import { describe, expect, it, onTestFinished, vi } from "vitest";
import { createCancellation, isCancellationReason } from "dougong";
import { lifetimeAbortSignal } from "@/extensions/contributionScope";
import { watchRuntimeTopics } from "@flame/component-sdk";
import {
  createFlameClient,
  type FlameClient,
  JSONRPC_VERSION,
  MutationJournalCleanupError,
  MutationJournalOwnershipError,
  RpcCancellationError,
  RpcError,
  RpcProtocolError,
  RpcTransportError,
  asRunId,
  asSegmentId,
  asSessionId,
  createSidecarClient,
  createHttpTransport,
  createMutationSettler,
  mutationSettlementIsUnknown,
} from "@flame/runtime-client";
import {
  HTTP_ENDPOINTS,
  HTTP_HEADERS,
  MAXIMUM_IDEMPOTENCY_KEY_CHARACTERS,
  NOTIFICATIONS_RUNTIME_EVENT,
  PROTOCOL_VERSION,
  RPC_HTTP,
  type GetRunAcceptanceRequest,
  type RequestMeta,
  type RuntimeSubscribeRequest,
} from "@flame/runtime-client/wire";
import { createProviderGate } from "./fakeProvider";
import {
  collectRunEvents,
  collectSessionRuntimeEvents,
  nextSingleSessionChange,
  observeRuntimeEvent,
  watchRuntimeEvents,
  within,
} from "./observation";
import { faultStreamOpening, faultUnaryResponse } from "./transportFaults";
import { useRuntimeFixture } from "./fixture";
import { MemoryMutationStorage } from "./mutationStorage";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: protocol delivery", () => {
  const fixture = useRuntimeFixture("protocol", { packages: ["providers", "schedules"] });

  it("checks public information before sending saved credentials to a different revision", async () => {
    const paths: string[] = [];
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        expectedRuntimeStore: fixture.negotiated.scope,
        localToken: fixture.localToken,
        async fetch(input, init) {
          const path = new URL(String(input)).pathname;
          paths.push(path);
          const headers = new Headers(init?.headers);
          expect(headers.has(HTTP_HEADERS.authorization)).toBe(false);
          expect(headers.has(HTTP_HEADERS.scope)).toBe(false);
          const response = await fetch(input, init);
          const info = (await response.json()) as object;
          return Response.json({ ...info, revision: "unknown" }, { headers: response.headers });
        },
      }),
    );
    onTestFinished(() => client.close());
    await expect(client.sessions.list()).rejects.toBeInstanceOf(RpcProtocolError);
    expect(paths).toEqual([HTTP_ENDPOINTS.info.path]);
  });

  it("recovers a staged upload through a second authenticated connection", async () => {
    const config = {
      baseUrl: fixture.baseUrl,
      localToken: fixture.localToken,
      expectedRuntimeStore: fixture.negotiated.scope,
    };
    const original = createHttpTransport(config);
    const next = createHttpTransport(config);
    onTestFinished(async () => {
      await Promise.all([original.close(), next.close()]);
    });
    const upload = {
      key: crypto.randomUUID(),
      purpose: "restore" as const,
      name: "trial ②.json",
      mediaType: "application/json",
      data: new TextEncoder().encode('{"title":"snapshot"}'),
    };
    const first = await original.stageContent(upload);
    const retry = await next.stageContent(upload);
    expect(retry).toEqual(first);
    const lookup = await fixture.client.commands.get({ key: upload.key });
    expect(lookup).toMatchObject({
      state: "accepted",
      outcome: "done",
      receipt: first.receipt,
      decision: first,
    });
    expect(
      await fixture.client.commands.get({ key: upload.key, includeResult: false }),
    ).not.toHaveProperty("decision");
    expect(await next.readContent(first.value.ref)).toEqual(upload.data);
    await expect(next.stageContent({ ...upload, purpose: "attachment" })).rejects.toMatchObject({
      status: 409,
    });
  });

  it("keeps incoming notifications and ambiguous envelopes out of command delivery", async () => {
    const sessionIds = async () =>
      (await fixture.client.sessions.list().autoPagingToArray())
        .map(({ session: { id } }) => id)
        .sort();
    const existing = await sessionIds();
    const method = "sessions.create";
    const title = "No session from this envelope";
    const badRequest = 400;
    for (const params of [{ title }, { title, _meta: false }]) {
      const notification = JSON.stringify({ jsonrpc: JSONRPC_VERSION, method, params });
      const response = await fixture.postRPCDocument(notification);
      expect(response.status).toBe(badRequest);
      await expect(response.json()).resolves.toMatchObject({ status: badRequest });
    }

    const call = JSON.stringify({
      jsonrpc: JSONRPC_VERSION,
      id: method,
      method,
      params: { title },
    });
    const duplicateTitle = call.replace('"title":', '"title":"First value","title":');
    for (const ambiguous of [
      duplicateTitle,
      `${call} {}`,
      call.replace(`"id":"${method}"`, '"id":null'),
    ]) {
      const response = await fixture.postRPCDocument(ambiguous);
      expect(response.status).toBe(badRequest);
      await expect(response.json()).resolves.toMatchObject({ status: badRequest });
    }
    await expect(sessionIds()).resolves.toEqual(existing);
  });

  it("returns a correlated reply for command admission failures", async () => {
    const id = "rejected-call";
    for (const { method, params, type } of [
      { method: "runtime.unknown", params: {}, type: "method_not_found" },
      { method: "sessions.create", params: { _meta: false }, type: "invalid_params" },
    ]) {
      const response = await fixture.postRPCDocument(
        JSON.stringify({ jsonrpc: JSONRPC_VERSION, id, method, params }),
      );
      expect(response.status).toBe(RPC_HTTP.callStatus);
      await expect(response.json()).resolves.toMatchObject({
        id,
        error: { data: { problem: { type } } },
      });
    }
  });

  it("rejects a continuation in a complete provider catalog", async () => {
    const providers = await fixture.client.providers.list();
    expect(providers.items.length).toBeGreaterThan(0);

    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      const request = JSON.parse(String(init?.body)) as { method: string };
      if (request.method !== "providers.list") return response;

      const reply = (await response.json()) as { result: typeof providers };
      return Response.json({ ...reply, result: { ...reply.result, nextCursor: "unusable" } });
    });
    try {
      await expect(client.providers.list()).rejects.toBeInstanceOf(RpcProtocolError);
    } finally {
      await client.close();
    }
  });

  it("keeps a committed command unresolved if its receipt belongs to a different key", async () => {
    const title = crypto.randomUUID();
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      const request = JSON.parse(String(init?.body)) as { method: string };
      if (request.method !== "sessions.create") return response;
      const reply = (await response.json()) as { result: { receipt: { key: string } } };
      reply.result.receipt.key = crypto.randomUUID();
      return Response.json(reply, { headers: response.headers });
    });
    try {
      const command = client.sessions.create({ title });
      const failure = await command.catch((error: unknown) => error);
      expect(failure).toBeInstanceOf(RpcProtocolError);
      expect(mutationSettlementIsUnknown(failure)).toBe(true);
      const [created] = await sessionsTitled(title);
      expect(created).toBeDefined();
      await fixture.client.sessions.delete(
        await fixture.deletionTarget(asSessionId(created!.session.id)),
      );
    } finally {
      await client.close();
    }
  });

  it("rejects a mismatched unary reply without settling the request it names", async () => {
    const first = await fixture.client.sessions.create({ title: "Mismatched reply origin" });
    const second = await fixture.client.sessions.create({ title: "Matching reply origin" });
    const matchingId = Promise.withResolvers<string>();
    const releaseMatchingReply = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      const request = JSON.parse(String(init?.body)) as {
        id: string;
        params: { sessionId: string };
      };
      if (request.params.sessionId === second.card.session.id) {
        matchingId.resolve(request.id);
        await releaseMatchingReply.promise;
        return response;
      }
      const reply = (await response.json()) as object;
      return new Response(JSON.stringify({ ...reply, id: await matchingId.promise }), {
        status: response.status,
        headers: response.headers,
      });
    });
    try {
      const mismatched = client.sessions.get(asSessionId(first.card.session.id));
      const matching = client.sessions.get(asSessionId(second.card.session.id));
      await Promise.all([
        expect(within(mismatched, "the mismatched reply to be refused"))
          .rejects.toBeInstanceOf(RpcProtocolError)
          .finally(releaseMatchingReply.resolve),
        expect(within(matching, "the matching reply to settle")).resolves.toMatchObject({
          card: { session: { id: second.card.session.id } },
        }),
      ]);
    } finally {
      await client.close();
      await fixture.client.sessions.delete(
        await fixture.deletionTarget(asSessionId(first.card.session.id)),
      );
      await fixture.client.sessions.delete(
        await fixture.deletionTarget(asSessionId(second.card.session.id)),
      );
    }
  });

  it("rejects an undeclared field on a live unary RPC reply", async () => {
    const session = await fixture.client.sessions.create({ title: "Strict reply envelope" });
    const sessionId = asSessionId(session.card.session.id);
    let changeReply = true;
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      if (!changeReply) return response;
      changeReply = false;
      expect(response.headers.get(HTTP_HEADERS.contentType)).toContain(RPC_HTTP.documentMediaType);
      const reply = (await response.json()) as object;
      return new Response(JSON.stringify({ ...reply, undeclared: true }), {
        status: response.status,
        headers: response.headers,
      });
    });
    try {
      await expect(client.sessions.get(sessionId)).rejects.toBeInstanceOf(RpcProtocolError);
      await expect(client.sessions.get(sessionId)).resolves.toEqual(session);
    } finally {
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  });

  it("correlates an HTTP refusal with the Runtime response header", async () => {
    const unsupportedMediaType = 415;
    let original: { requestId: string; body: object } | undefined;
    const client = fixture.createRuntimeClient(async (input, init) => {
      if (original) return fetch(input, init);
      const headers = new Headers(init?.headers);
      headers.set(HTTP_HEADERS.contentType, "text/plain");
      const response = await fetch(input, { ...init, headers });
      expect(response.status).toBe(unsupportedMediaType);
      const requestId = response.headers.get(HTTP_HEADERS.requestId);
      if (!requestId) throw new Error("expected the Runtime to issue a request ID");
      const body = (await response.json()) as object;
      original = { requestId, body };
      return new Response(JSON.stringify({ ...body, requestId: "unrelated-http-request" }), {
        status: response.status,
        headers: response.headers,
      });
    });
    try {
      const failure = await client.runtime.describe().then(
        () => {
          throw new Error("expected the HTTP request to be refused");
        },
        (error: unknown) => error,
      );
      if (!original) throw new Error("expected a refusal from the running Runtime");
      expect(failure).toBeInstanceOf(RpcTransportError);
      expect(failure).toMatchObject({
        requestId: original.requestId,
        status: unsupportedMediaType,
      });
      expect(original.body).not.toHaveProperty("requestId");
      await expect(client.runtime.describe()).resolves.toMatchObject({
        revision: PROTOCOL_VERSION,
        scope: fixture.negotiated.scope,
      });
    } finally {
      await client.close();
    }
  });

  it("validates discovery, streaming notifications and session lifecycle", async () => {
    const sidecar = createSidecarClient({ baseUrl: fixture.baseUrl });
    const liveness = await sidecar.liveness();
    const readiness = await sidecar.readiness();
    const info = await sidecar.info();
    expect(liveness).toEqual({ live: true });
    expect(readiness).toEqual({ ready: true, state: "ready" });
    const discovery = await fixture.client.runtime.describe();
    expect(info).toEqual({ product: "flame", revision: PROTOCOL_VERSION, build: discovery.build });
    expect(fixture.serverInfo.instanceId).toBe(discovery.instanceId);
    expect(discovery.revision).toBe(PROTOCOL_VERSION);
    expect(discovery.scope).toMatch(/^idp_[0-9a-f]{32}$/);
    expect(discovery.scope).toBe(fixture.negotiated.scope);
    expect(discovery.streamingMethods).toContain("runtime.watch");

    const { events } = await watchRuntimeEvents(fixture.client, { topics: ["sessions.changed"] });

    const created = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP contract e2e",
    });
    const sessionId = asSessionId(created.card.session.id);
    expect(created.card.session.version.length).toBeGreaterThan(0);
    await collectSessionRuntimeEvents(events, ["sessions.changed"], sessionId);

    const fetched = await fixture.client.sessions.get(sessionId);
    expect(fetched).toEqual(created);
    const updated = await fixture.client.sessions.update({
      sessionId,
      version: created.card.session.version,
      title: "HTTP contract e2e updated",
    });
    expect(updated.version).not.toBe(created.card.session.version);

    const listed = await fixture.client.sessions.list();
    expect(listed.items.some((session) => session.session.id === created.card.session.id)).toBe(
      true,
    );

    await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    await expect(fixture.client.sessions.get(sessionId)).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.type === "session_not_found",
    );
  }, 30_000);

  it("waits for an admitted HTTP send when its fetch adapter closes the transport", async () => {
    const responded = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const shutdown = Promise.withResolvers<{
      closing: Promise<void>;
      reentered: Promise<void> | undefined;
    }>();
    const transport = createHttpTransport({
      expectedRuntimeStore: fixture.negotiated.scope,
      baseUrl: fixture.baseUrl,
      localToken: fixture.localToken,
      async fetch(input, init) {
        let reentered: Promise<void> | undefined;
        init?.signal?.addEventListener(
          "abort",
          () => {
            reentered = transport.close();
          },
          { once: true },
        );
        const closing = transport.close();
        shutdown.resolve({ closing, reentered });

        const response = await fetch(input, { ...init, signal: undefined });
        expect(response.ok).toBe(true);
        responded.resolve();
        await release.promise;
        return response;
      },
    });
    const send = Promise.allSettled([
      transport.send({
        jsonrpc: JSONRPC_VERSION,
        id: "closing-send",
        method: "runtime.describe",
        params: {},
      }),
    ]);
    try {
      const { closing, reentered } = await within(shutdown.promise, "the fetch adapter to close");
      const first = await within(
        Promise.race([closing.then(() => "closed"), responded.promise.then(() => "response")]),
        "the HTTP response while the transport is closing",
      );
      expect(first).toBe("response");
      expect(reentered).toBe(closing);
    } finally {
      release.resolve();
      await transport.close();
      await send;
    }
  });

  it("cancels an adapted HTTP event body on subscriber abort", async () => {
    const controller = new AbortController();
    const bodyCanceled = Promise.withResolvers<unknown>();
    const transport = createHttpTransport({
      expectedRuntimeStore: fixture.negotiated.scope,
      baseUrl: fixture.baseUrl,
      localToken: fixture.localToken,
      async fetch(input, init) {
        const response = await fetch(input, { ...init, signal: undefined });
        if (!response.body) throw new Error("expected the Runtime's event stream body");
        const upstream = response.body.getReader();
        let canceled = false;
        return new Response(
          new ReadableStream<Uint8Array>({
            async pull(output) {
              const chunk = await upstream.read();
              if (canceled) return;
              if (chunk.done) output.close();
              else output.enqueue(chunk.value);
            },
            async cancel(reason: unknown) {
              canceled = true;
              try {
                await upstream.cancel(reason);
                bodyCanceled.resolve(reason);
              } finally {
                upstream.releaseLock();
              }
            },
          }),
          { headers: response.headers, status: response.status },
        );
      },
    });
    try {
      await transport.send(
        {
          jsonrpc: JSONRPC_VERSION,
          id: "abort-body",
          method: "runtime.watch",
          params: { topics: ["sessions.changed"] },
        },
        controller.signal,
      );
      const stream = transport.recv()[Symbol.asyncIterator]();
      await expect(
        within(stream.next(), "the event stream acknowledgement"),
      ).resolves.toMatchObject({
        done: false,
        value: { type: "message", message: { id: "abort-body", result: {} } },
      });
      const reason = new Error("the subscriber left");
      controller.abort(reason);
      await expect(
        within(bodyCanceled.promise, "cancellation of the original HTTP body", 2_000),
      ).resolves.toBe(reason);
      await expect(
        within(stream.next(), "the aborted subscription to settle"),
      ).resolves.toMatchObject({
        done: false,
        value: { type: "streamEnd", requestRpcId: "abort-body", error: undefined },
      });
    } finally {
      controller.abort();
      await transport.close();
    }
  });

  it("refuses invalid topics before opening or joining a shared subscription", async () => {
    let openings = 0;
    const client = fixture.createRuntimeClient((input, init) => {
      openings++;
      return fetch(input, init);
    });
    const topic = "sessions.changed";
    try {
      await expect(client.runtimeEvents.subscribe({ topics: [] })).rejects.toBeInstanceOf(
        RpcProtocolError,
      );
      expect(openings).toBe(0);

      const subscription = await client.runtimeEvents.subscribe({ topics: [topic] });
      const events = subscription.events[Symbol.asyncIterator]();
      await expect(
        client.runtimeEvents.subscribe({ topics: [topic, topic] }),
      ).rejects.toBeInstanceOf(RpcProtocolError);
      expect(openings).toBe(1);
      await events.return?.();
    } finally {
      await client.close();
    }
  });

  it("ends a shared observation when an original Runtime event goes missing", async () => {
    const upstream = createHttpTransport({ baseUrl: fixture.baseUrl });
    const dropped = Promise.withResolvers<void>();
    let discarded = false;
    const client = createFlameClient(
      {
        ...upstream,
        async *recv() {
          for await (const event of upstream.recv()) {
            if (
              !discarded &&
              event.type === "message" &&
              "method" in event.message &&
              event.message.method === NOTIFICATIONS_RUNTIME_EVENT
            ) {
              discarded = true;
              event.consumed?.(Promise.resolve());
              dropped.resolve();
              continue;
            }
            yield event;
          }
        },
      },
      { capabilities: () => fixture.negotiated },
    );
    const createdIds: string[] = [];
    try {
      const subscription = await client.runtimeEvents.subscribe({ topics: ["sessions.changed"] });
      const events = subscription.events[Symbol.asyncIterator]();
      createdIds.push(
        (await fixture.client.sessions.create({ title: "Dropped invalidation" })).card.session.id,
      );
      await within(dropped.promise, "the dropped Runtime frame");
      createdIds.push(
        (await fixture.client.sessions.create({ title: "Following invalidation" })).card.session.id,
      );
      await expect(within(events.next(), "the sequence gap")).rejects.toBeInstanceOf(
        RpcProtocolError,
      );
    } finally {
      await client.close();
      for (const id of createdIds)
        await fixture.client.sessions.delete(await fixture.deletionTarget(asSessionId(id)));
    }
  });

  it("keeps session IDs independent across shared Runtime subscribers", async () => {
    const topic = "sessions.changed";
    const first = await watchRuntimeEvents(fixture.client, { topics: [topic] });
    const second = await watchRuntimeEvents(fixture.client, { topics: [topic] });
    const session = await fixture.client.sessions.create({ title: "two independent observers" });
    const change = await nextSingleSessionChange(first.events, topic, session.card.session.id);
    if (change.type !== topic || !change.sessionIds) throw new Error("missing Session IDs");
    change.sessionIds.pop();

    const buffered = await observeRuntimeEvent(second.events, "same Session change", (event) =>
      event.sequence === change.sequence ? event : undefined,
    );
    expect(buffered).toMatchObject({ type: topic, sessionIds: [session.card.session.id] });
  });

  it("releases a component subscription when the initial read throws", async () => {
    let openings = 0;
    const client = fixture.createRuntimeClient((input, init) => {
      openings++;
      return fetch(input, init);
    });
    const controller = new AbortController();
    const request: RuntimeSubscribeRequest = { topics: ["sessions.changed"] };
    const failure = new Error("initial read failed");
    try {
      await expect(
        watchRuntimeTopics(client, request, controller.signal, () => {
          throw failure;
        }),
      ).rejects.toBe(failure);
      const replacement = await watchRuntimeEvents(client, request);
      expect(openings).toBe(2);
      await replacement.close();
    } finally {
      controller.abort();
      await client.close();
    }
  });

  it("cancels a subscriber while another owns the shared opening", async () => {
    const arrived = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    let openings = 0;
    const client = fixture.createRuntimeClient(async (input, init) => {
      openings++;
      const response = await fetch(input, init);
      arrived.resolve();
      await release.promise;
      return response;
    });
    const request: RuntimeSubscribeRequest = { topics: ["sessions.changed"] };
    const staying = new AbortController();
    const leaving = new AbortController();
    const survivor = client.runtimeEvents.subscribe(request, staying.signal);
    try {
      await within(Promise.race([arrived.promise, survivor]), "shared Runtime opening");
      const canceled = client.runtimeEvents.subscribe(request, leaving.signal);
      const reason = new Error("the second subscriber left");
      leaving.abort(reason);
      await expect(within(canceled, "canceled subscriber", 1_000)).rejects.toBe(reason);
      expect(openings).toBe(1);

      release.resolve();
      const subscription = await within(survivor, "remaining subscriber");
      const events = subscription.events[Symbol.asyncIterator]();
      const session = await fixture.client.sessions.create({ title: "shared event survivor" });
      await collectSessionRuntimeEvents(events, request.topics, session.card.session.id);
      await events.return?.();

      const replacement = await within(
        client.runtimeEvents.subscribe(request, staying.signal),
        "replacement subscription",
      );
      expect(openings).toBe(2);
      await replacement.events[Symbol.asyncIterator]().return?.();
    } finally {
      release.resolve();
      staying.abort();
      await client.close();
    }
  });

  it.each(["abort", "return"] as const)(
    "stops buffered events after subscriber %s",
    async (stop) => {
      const request: RuntimeSubscribeRequest = { topics: ["sessions.changed"] };
      const departing = new AbortController();
      const observing = new AbortController();
      try {
        const buffered = await fixture.client.runtimeEvents.subscribe(request, departing.signal);
        const witness = await fixture.client.runtimeEvents.subscribe(request, observing.signal);
        const events = buffered.events[Symbol.asyncIterator]();
        const session = await fixture.client.sessions.create({
          title: "event pending for two observers",
        });
        await collectSessionRuntimeEvents(
          witness.events[Symbol.asyncIterator](),
          request.topics,
          session.card.session.id,
        );

        if (stop === "abort") departing.abort();
        else await events.return?.();
        await expect(events.next()).resolves.toEqual({ done: true, value: undefined });
      } finally {
        departing.abort();
        observing.abort();
      }
    },
  );

  it("refuses both Run targets even when the existing session ID is empty", async () => {
    const sessionId = asSessionId(crypto.randomUUID());
    const response = await fixture.postRPC(
      "runs.start",
      {
        sessionId: "",
        newSession: {
          sessionId,
          runId: asRunId(crypto.randomUUID()),
          title: "Ambiguous Run target",
        },
        input: [{ type: "text", text: "E2E_RUN complete without tools." }],
      },
      {
        Accept: `${RPC_HTTP.documentMediaType}, ${RPC_HTTP.streamMediaType}`,
        commandKey: "ambiguous-session-target",
      },
    );
    try {
      await expect(fixture.client.sessions.get(sessionId)).rejects.toMatchObject({
        data: { type: "session_not_found" },
      });
      expect(response.status).toBe(RPC_HTTP.callStatus);
      await expect(response.json()).resolves.toMatchObject({
        error: {
          data: {
            problem: {
              type: "invalid_params",
              errors: expect.arrayContaining([expect.objectContaining({ field: "sessionId" })]),
            },
          },
        },
      });
    } finally {
      if (!response.bodyUsed) await response.body?.cancel();
    }
  });

  const sessionsTitled = async (title: string) =>
    (await fixture.client.sessions.list().autoPagingToArray()).filter(
      (session) => session.session.title === title,
    );

  const expectCreated = async (reply: Response, title: string) => {
    expect(reply.status).toBe(RPC_HTTP.callStatus);
    const persisted = await sessionsTitled(title);
    expect(persisted).toHaveLength(1);
    const sessionId = asSessionId(persisted[0]!.session.id);
    await expect(reply.json()).resolves.toMatchObject({
      result: {
        state: "done",
        receipt: { method: "sessions.create", scope: fixture.negotiated.scope },
        value: { card: { session: { id: sessionId, title } } },
      },
    });
    onTestFinished(async () => {
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    });
    return sessionId;
  };

  it("rejects malformed command metadata before creating a Session", async () => {
    const title = "Admission " + crypto.randomUUID();
    const key = { commandKey: crypto.randomUUID() };
    const malformed: Record<string, string>[] = [
      { [HTTP_HEADERS.idempotencyKey]: crypto.randomUUID() },
      { ...key, [HTTP_HEADERS.scope]: "" },
    ];
    for (const headers of malformed) {
      const refused = await fixture.postRPC("sessions.create", { title }, headers);
      expect(refused.status).toBe(400);
      expect(refused.headers.get(HTTP_HEADERS.contentType)).toContain(RPC_HTTP.problemMediaType);
      await expect(refused.json()).resolves.toMatchObject({
        type: "urn:flame:transport:invalid_request",
      });
    }
    const stale = await fixture.postRPC(
      "sessions.create",
      { title },
      {
        ...key,
        [HTTP_HEADERS.scope]: "idp_00000000000000000000000000000000",
      },
    );
    expect(stale.status).toBe(409);
    await expect(stale.json()).resolves.toMatchObject({
      type: "urn:flame:transport:scope_mismatch",
    });
    const obsolete = await fixture.postRPC(
      "sessions.create",
      { title },
      { ...key, [HTTP_HEADERS.revision]: "unsupported" },
    );
    expect(obsolete.status).toBe(409);
    await expect(obsolete.json()).resolves.toMatchObject({
      type: "urn:flame:transport:revision_mismatch",
    });
    const empty = await fixture.postRPC(
      "sessions.create",
      { title, _meta: { protocolVersion: "" } },
      key,
    );
    expect(empty.status).toBe(RPC_HTTP.callStatus);
    await expect(empty.json()).resolves.toMatchObject({
      error: { data: { problem: { type: "invalid_params" } } },
    });
    await expect(sessionsTitled(title)).resolves.toEqual([]);

    const accepted = await fixture.postRPC("sessions.create", { title, _meta: {} }, key);
    await expectCreated(accepted, title);
  });

  it("defaults omitted metadata and export format but rejects an empty format", async () => {
    const title = "Session export defaults";
    const sessionId = await expectCreated(
      await fixture.postRPC("sessions.create", { title }, { commandKey: crypto.randomUUID() }),
      title,
    );
    const omitted = await fixture.postRPC("history.export", { sessionId });
    await expect(omitted.json()).resolves.toMatchObject({ result: { format: "json" } });
    const empty = await fixture.postRPC("history.export", { sessionId, format: "" });
    expect(empty.status).toBe(RPC_HTTP.callStatus);
    await expect(empty.json()).resolves.toMatchObject({
      error: { data: { problem: { type: "invalid_params", errors: [{ field: "format" }] } } },
    });
  });

  it("admits the same idempotency key through dispatch and receipt lookup", async () => {
    const namespace = fixture.negotiated.scope;
    const lookup = (key: string, operation: GetRunAcceptanceRequest["operation"] = "start") =>
      fixture.postRPC("runs.getAcceptance", { namespace, key, operation });
    const session = await fixture.client.sessions.create({ title: "Key admission" });
    const cancel = (key: string) =>
      fixture.postRPC(
        "runs.cancel",
        {
          sessionId: session.card.session.id,
          historyId: session.card.session.historyId,
          runId: asRunId(crypto.randomUUID()),
          condition: "unissued",
        },
        { commandKey: key },
      );

    const multibyteKey = "é".repeat(128);
    const dispatched = await cancel(multibyteKey);
    expect(dispatched.status).toBe(RPC_HTTP.callStatus);
    await expect(dispatched.json()).resolves.toMatchObject({
      error: { data: { problem: { type: "invalid_params" } } },
    });

    const refused = await lookup(multibyteKey);
    expect(refused.status).toBe(RPC_HTTP.callStatus);
    await expect(refused.json()).resolves.toMatchObject({
      error: { data: { problem: { type: "invalid_params", errors: [{ field: "key" }] } } },
    });
    const portableKey = "k".repeat(MAXIMUM_IDEMPOTENCY_KEY_CHARACTERS - 1) + "/";
    await expect((await lookup(portableKey)).json()).resolves.toMatchObject({
      result: { type: "notRecorded" },
    });
    await expect((await cancel(portableKey)).json()).resolves.toMatchObject({
      error: { data: { problem: { type: "condition_stale" } } },
    });
    await expect((await lookup(portableKey)).json()).resolves.toMatchObject({
      result: { type: "notRecorded" },
    });

    const transport = createHttpTransport({
      expectedRuntimeStore: fixture.negotiated.scope,
      baseUrl: fixture.baseUrl,
      localToken: fixture.localToken,
    });
    const gate = createProviderGate("E2E_RUN use the available key.");
    fixture.providerGate = gate;
    try {
      await transport.send(
        {
          jsonrpc: JSONRPC_VERSION,
          id: "key-admission",
          method: "runs.start",
          params: {
            sessionId: session.card.session.id,
            input: [{ type: "text", text: gate.marker }],
          },
        },
        undefined,
        { idempotencyKey: portableKey },
      );
      const opening = await transport.recv()[Symbol.asyncIterator]().next();
      const receipt = await fixture.client.runs.getAcceptance({
        namespace,
        key: portableKey,
        operation: "start",
      });
      if (receipt.type !== "accepted")
        throw new Error("the admitted Start has no recorded acceptance");
      expect(receipt.sessionId).toBe(session.card.session.id);
      expect(opening).toMatchObject({
        done: false,
        value: {
          type: "message",
          metadata: { eventStream: expect.anything() },
          message: {
            id: "key-admission",
            result: { runId: receipt.runId, segmentId: receipt.segmentId },
          },
        },
      });
      await expect((await lookup(portableKey, "respond")).json()).resolves.toMatchObject({
        error: { data: { problem: { type: "key_conflict" } } },
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      await transport.close();
    }
  });

  it.each([
    {
      label: "component values",
      changes: { serverChanges: { schedules: "restart" }, skillChanges: { demo: "" } },
      fields: ['serverChanges["schedules"]', 'skillChanges["demo"]'],
    },
    {
      label: "component names",
      changes: {
        valueChanges: { Input: { type: "clear" } },
        serverChanges: { Schedules: "enable" },
        skillChanges: { "Invalid Skill": "disable" },
      },
      fields: [
        'serverChanges["Schedules"]',
        'skillChanges["Invalid Skill"]',
        'valueChanges["Input"]',
      ],
    },
  ])(
    "leaves a plugin configuration key reusable after rejecting $label",
    async ({ changes, fields }) => {
      const installation = fixture.initialManagedInstallation("schedules");
      const release = { installationId: installation.id, digest: installation.selected.digest };
      const key = crypto.randomUUID();
      const configure = async (changes: object) => {
        const response = await fixture.postRPC(
          "plugins.configure",
          { ...release, valueChanges: {}, serverChanges: {}, skillChanges: {}, ...changes },
          { commandKey: key },
        );
        expect(response.status).toBe(RPC_HTTP.callStatus);
        return response.json();
      };

      const invalid = await configure(changes);
      await expect(configure({ serverChanges: { schedules: "enable" } })).resolves.toMatchObject({
        result: { state: "done", receipt: { key }, value: release },
      });
      expect(invalid).toMatchObject({
        error: {
          data: {
            problem: { type: "invalid_params", errors: fields.map((field) => ({ field })) },
          },
        },
      });
    },
  );

  it("converges unary mutations across pre-admission and post-commit disconnects", async () => {
    const requestMeta = (): RequestMeta => ({
      clientInfo: { name: "runtime-http-cutpoint-e2e", version: "1" },
      clientCapabilities: { features: {}, interruptTypes: ["approval", "question"] },
    });
    const { events } = await watchRuntimeEvents(fixture.client, { topics: ["sessions.changed"] });
    const createdIds: string[] = [];

    try {
      for (const cutpoint of ["beforeCommit", "afterCommit"] as const) {
        const fault = faultUnaryResponse("sessions.create", cutpoint);
        const faultClient = createFlameClient(
          createHttpTransport({ baseUrl: fixture.baseUrl, fetch: fault.fetch }),
          {
            capabilities: () => fixture.negotiated,
            requestMeta,
          },
        );
        try {
          const original = faultClient.sessions.create({
            workspaceId: fixture.workspaceId,
            title: `HTTP ${cutpoint} replay`,
          });
          await expect(original).rejects.toSatisfy(mutationSettlementIsUnknown);
          expect(fault.attempts()).toBe(1);
          const created = await original.retry();
          createdIds.push(created.card.session.id);
          expect(fault.attempts()).toBe(2);
          await expect(
            fixture.client.sessions.get(asSessionId(created.card.session.id)),
          ).resolves.toEqual(created);
          await nextSingleSessionChange(events, "sessions.changed", created.card.session.id);
        } finally {
          await faultClient.close();
        }
      }

      const sessions = await fixture.client.sessions.list().autoPagingToArray();
      for (const id of createdIds) {
        expect(sessions.filter((session) => session.session.id === id)).toHaveLength(1);
      }

      const deletedId = createdIds.pop();
      if (!deletedId) throw new Error("post-commit Session was not created");
      const fault = faultUnaryResponse("sessions.delete", "afterCommit");
      const faultClient = createFlameClient(
        createHttpTransport({ baseUrl: fixture.baseUrl, fetch: fault.fetch }),
        {
          capabilities: () => fixture.negotiated,
          requestMeta,
        },
      );
      try {
        const original = faultClient.sessions.delete(
          await fixture.deletionTarget(asSessionId(deletedId)),
        );
        await expect(original).rejects.toSatisfy(mutationSettlementIsUnknown);
        expect(fault.attempts()).toBe(1);
        await original.retry();
        expect(fault.attempts()).toBe(2);
      } finally {
        await faultClient.close();
      }
      await nextSingleSessionChange(events, "sessions.changed", deletedId);
      await expect(fixture.client.sessions.get(asSessionId(deletedId))).rejects.toSatisfy(
        (error: unknown) => error instanceof RpcError && error.data.type === "session_not_found",
      );
    } finally {
      for (const id of createdIds)
        await fixture.client.sessions.delete(await fixture.deletionTarget(asSessionId(id)));
    }
  }, 30_000);

  it("starts a fresh identical command and recovers the original by its retained identity", async () => {
    const method = "sessions.create";
    const title = "Separate same-input Session commands";
    const params = { workspaceId: fixture.workspaceId, title };
    const mutationStorage = new MemoryMutationStorage();
    let clientName = "original-configuration-client";
    const options = {
      capabilities: () => fixture.negotiated,
      mutationStorage,
      requestMeta: (): RequestMeta => ({
        clientInfo: { name: clientName, version: "1" },
      }),
    };
    const lost = faultUnaryResponse(method, "afterCommit");
    const original = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        fetch: (url, init) => {
          if (lost.attempts() > 0) throw new Error("disconnected before original command recovery");
          return lost.fetch(url, init);
        },
      }),
      options,
    );
    let deliveries = 0;
    const cold = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        fetch: (url, init) => {
          if (new Headers(init?.headers).get(HTTP_HEADERS.method) === method) deliveries++;
          return globalThis.fetch(url, init);
        },
      }),
      options,
    );
    try {
      const committed = original.sessions.create(params);
      await expect(committed).rejects.toSatisfy(mutationSettlementIsUnknown);
      await original.close();
      const [accepted] = (await fixture.client.sessions.list().autoPagingToArray()).filter(
        (session) => session.session.title === title,
      );
      if (!accepted) throw new Error("the original Session was not committed");

      const fresh = cold.sessions.create(params);
      expect((await fresh).card.session.id).not.toBe(accepted.session.id);
      expect(fresh.idempotencyKey).not.toBe(committed.idempotencyKey);
      const [pending] = cold.runtime.pendingCommands();
      expect(pending).toMatchObject({ method, idempotencyKey: committed.idempotencyKey });
      if (!pending || pending.method !== method) throw new Error("expected the retained command");

      clientName = "replacement-configuration-client";
      expect(() =>
        cold.runtime.retryCommand(method, pending, { ...params, title: "changed" }),
      ).toThrow(MutationJournalOwnershipError);
      expect(deliveries).toBe(1);
      await expect(cold.runtime.retryCommand(method, pending, params)).resolves.toEqual(
        await fixture.client.sessions.get(asSessionId(accepted.session.id)),
      );
      expect(cold.runtime.pendingCommands()).toEqual([]);
      expect(() => cold.runtime.retryCommand(method, pending, params)).toThrow(
        MutationJournalOwnershipError,
      );
      expect(deliveries).toBe(2);
    } finally {
      await Promise.all([original.close(), cold.close()]);
      for (const session of await fixture.client.sessions.list().autoPagingToArray()) {
        if (session.session.title === title)
          await fixture.client.sessions.delete(
            await fixture.deletionTarget(asSessionId(session.session.id)),
          );
      }
    }
  }, 30_000);

  it("keeps a fresh observation distinct from an unresolved command with identical input", async () => {
    const method = "sessions.create";
    const title = "Equal inputs in independent mutation observations";
    const params = { workspaceId: fixture.workspaceId, title };
    const fault = faultUnaryResponse(method, "afterCommit");
    let loseResponse = true;
    const client = fixture.createRuntimeClient((url, init) => {
      if (
        loseResponse &&
        fault.attempts() > 0 &&
        new Headers(init?.headers).get(HTTP_HEADERS.method) === method
      )
        throw new Error("disconnected before the first mutation could be reobserved");
      return fault.fetch(url, init);
    });
    const settler = createMutationSettler();
    const open = (signal: AbortSignal) => client.sessions.create(params, signal);
    const sessions = async () =>
      (await fixture.client.sessions.list().autoPagingToArray()).filter(
        (session) => session.session.title === title,
      );
    try {
      await expect(settler.settle(open)).rejects.toSatisfy(mutationSettlementIsUnknown);
      const [original] = await sessions();
      const [pending] = client.runtime.pendingCommands();
      if (!original || pending?.method !== method) throw new Error("original command is missing");

      loseResponse = false;
      const fresh = await settler.settle(open);
      expect(fresh.card.session.id).not.toBe(original.session.id);
      expect(client.runtime.pendingCommands()).toEqual([pending]);
      await expect(
        settler.settle((signal) => client.runtime.retryCommand(method, pending, params, signal)),
      ).resolves.toEqual(await fixture.client.sessions.get(asSessionId(original.session.id)));
      expect(client.runtime.pendingCommands()).toEqual([]);
      expect(await sessions()).toHaveLength(2);
    } finally {
      settler.dispose();
      await client.close();
      for (const session of await sessions())
        await fixture.client.sessions.delete(
          await fixture.deletionTarget(asSessionId(session.session.id)),
        );
    }
  }, 30_000);

  it("retains an accepted command at its deadline until an explicit retry", async () => {
    const method = "sessions.create";
    const title = "One Session across a mutation observation deadline";
    let deliveries = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== method || ++deliveries !== 1)
        return response;
      await response.arrayBuffer();
      const signal = init?.signal;
      if (!signal) throw new Error("the command attempt omitted a cancellation signal");
      signal.throwIfAborted();
      return new Promise<Response>((_, reject) => {
        signal.addEventListener("abort", () => reject(signal.reason), { once: true });
      });
    });
    const settler = createMutationSettler();
    const sessions = async () =>
      (await fixture.client.sessions.list().autoPagingToArray()).filter(
        ({ session: { title: value } }) => value === title,
      );
    try {
      await expect(
        settler.settle(
          (signal) => client.sessions.create({ title, workspaceId: fixture.workspaceId }, signal),
          { timeoutMs: 2_000 },
        ),
      ).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(deliveries).toBe(1);
      expect(await sessions()).toHaveLength(1);
      const [pending] = client.runtime.pendingCommands();
      if (pending?.method !== method) throw new Error("missing original Session command");
      const session = await client.runtime.retryCommand(method, pending, {
        title,
        workspaceId: fixture.workspaceId,
      });
      expect(deliveries).toBe(2);
      expect(await sessions()).toEqual([session.card]);
      expect(client.runtime.pendingCommands()).toEqual([]);
    } finally {
      settler.dispose();
      await client.close();
      for (const session of await sessions())
        await fixture.client.sessions.delete(
          await fixture.deletionTarget(asSessionId(session.session.id)),
        );
    }
  }, 30_000);

  it("retries journal cleanup without dispatching a confirmed command again", async () => {
    const title = "Confirmed Session with retained local journal entry";
    const mutationStorage = new MemoryMutationStorage();
    const unavailable = new Error("injected refusal to remove the local journal entry");
    const removal = vi.spyOn(mutationStorage, "remove").mockImplementation(() => {
      throw unavailable;
    });
    const diagnostics: MutationJournalCleanupError[] = [];
    let deliveries = 0;
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        fetch: (url, init) => {
          if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "sessions.create")
            deliveries++;
          return globalThis.fetch(url, init);
        },
      }),
      {
        capabilities: () => fixture.negotiated,
        mutationStorage,
        onMutationJournalCleanupFailure: (failure: MutationJournalCleanupError) => {
          diagnostics.push(failure);
        },
      },
    );
    try {
      const mutation = client.sessions.create({ title });
      const result = await mutation;
      expect(diagnostics).toHaveLength(1);
      const [failure] = diagnostics;
      if (!failure) throw new Error("missing journal cleanup diagnostic");
      expect(failure.cause).toHaveProperty("cause", unavailable);
      expect(deliveries).toBe(1);
      expect(mutationStorage.size).toBe(1);
      expect(client.runtime.pendingCommands()).toEqual([]);
      const [accepted] = (await fixture.client.sessions.list().autoPagingToArray()).filter(
        (session) => session.session.title === title,
      );
      if (!accepted) throw new Error("the Session was not committed");
      expect(result.card).toEqual(accepted);
      expect(failure.confirmation).toEqual({ type: "accepted", result });

      await expect(mutation.retry()).resolves.toEqual(result);
      expect(diagnostics).toHaveLength(2);
      expect(deliveries).toBe(1);
      expect(() => failure.retryCleanup()).toThrow(MutationJournalCleanupError);

      removal.mockRestore();
      await expect(mutation.retry()).resolves.toEqual(result);
      failure.retryCleanup();
      expect(deliveries).toBe(1);
      expect(mutationStorage.size).toBe(0);
    } finally {
      removal.mockRestore();
      await client.close();
      for (const session of await fixture.client.sessions.list().autoPagingToArray()) {
        if (session.session.title === title)
          await fixture.client.sessions.delete(
            await fixture.deletionTarget(asSessionId(session.session.id)),
          );
      }
    }
  }, 30_000);

  it("keeps the cancellation cause and the original dispatched command", async () => {
    const responded = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const controller = createCancellation();
    const mutationStorage = new MemoryMutationStorage();
    const title = "Session committed before its observer canceled";
    let attempts = 0;
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        fetch: async (url, init) => {
          const response = await fetch(url, init);
          if (
            new Headers(init?.headers).get(HTTP_HEADERS.method) === "sessions.create" &&
            ++attempts === 1
          ) {
            responded.resolve();
            await release.promise;
          }
          return response;
        },
      }),
      { capabilities: () => fixture.negotiated, mutationStorage },
    );
    const command = client.sessions.create({ title }, lifetimeAbortSignal(controller.signal));
    const outcome = command.catch((error: unknown) => error);
    const createdSessions = async () =>
      (await fixture.client.sessions.list().autoPagingToArray()).filter(
        (session) => session.session.title === title,
      );
    try {
      await within(responded.promise, "the committed Session creation response");
      const reason = new Error("the Session creation observer closed");
      controller.abort(reason);
      await expect(command).rejects.toBeInstanceOf(RpcCancellationError);
      const error = await outcome;
      expect(error).toHaveProperty("cause", reason);
      expect(isCancellationReason(controller.signal, error)).toBe(true);
      expect(client.runtime.pendingCommands()).toContainEqual(
        expect.objectContaining({
          method: "sessions.create",
          idempotencyKey: command.idempotencyKey,
        }),
      );

      const [created] = await createdSessions();
      expect(created).toBeDefined();
      release.resolve();
      await expect(command.retry({})).resolves.toEqual(
        await fixture.client.sessions.get(asSessionId(created!.session.id)),
      );
      await expect(createdSessions()).resolves.toEqual([created]);
      expect(mutationStorage.size).toBe(0);
      expect(attempts).toBe(2);
    } finally {
      release.resolve();
      await client.close();
      for (const session of await createdSessions())
        await fixture.client.sessions.delete(
          await fixture.deletionTarget(asSessionId(session.session.id)),
        );
    }
  }, 30_000);

  it("withdraws an unsent mutation and keeps its confirmed retry settled", async () => {
    const mutationStorage = new MemoryMutationStorage();
    let dispatched = 0;
    let available = true;
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        fetch: (url, init) => {
          if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "sessions.create") {
            dispatched++;
            if (!available) return Promise.resolve(new Response(null, { status: 503 }));
          }
          return fetch(url, init);
        },
      }),
      { capabilities: () => fixture.negotiated, mutationStorage },
    );
    let sessionId: ReturnType<typeof asSessionId> | undefined;
    try {
      const controller = new AbortController();
      const command = client.sessions.create(
        { title: "Confirmed before disconnect" },
        controller.signal,
      );
      const reason = new Error("the Session creation was canceled before dispatch");
      controller.abort(reason);
      await expect(command).rejects.toBeInstanceOf(RpcCancellationError);
      await expect(command).rejects.toHaveProperty("cause", reason);
      expect(mutationStorage.size).toBe(0);
      expect(dispatched).toBe(0);

      const resumed = command.retry({});
      expect(resumed.idempotencyKey).toBe(command.idempotencyKey);
      const created = await resumed;
      sessionId = asSessionId(created.card.session.id);
      expect(mutationStorage.size).toBe(0);

      available = false;
      const retry = command.retry();
      expect(retry.idempotencyKey).toBe(command.idempotencyKey);
      const observation = await retry.then(
        (result) => ({ result }),
        (error: unknown) => ({ error }),
      );
      expect(mutationStorage.size).toBe(0);
      expect(dispatched).toBe(1);
      expect(observation).toEqual({ result: created });
      await expect(fixture.client.sessions.get(sessionId)).resolves.toEqual(created);
    } finally {
      await client.close();
      if (sessionId) await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  });

  it("reattaches one committed Run after its streaming acknowledgement is lost", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP streaming replay cutpoint",
    });
    const gate = createProviderGate("E2E_RUN_REPLAY_CUTPOINT");
    fixture.providerGate = gate;
    const fault = faultStreamOpening("runs.start");
    const faultClient = createFlameClient(
      createHttpTransport({ baseUrl: fixture.baseUrl, fetch: fault.fetch }),
      {
        capabilities: () => fixture.negotiated,
        requestMeta: (): RequestMeta => ({
          clientInfo: { name: "runtime-http-stream-cutpoint-e2e", version: "1" },
          clientCapabilities: { features: {}, interruptTypes: ["approval", "question"] },
        }),
      },
    );

    try {
      const opening = faultClient.runs.start({
        sessionId: asSessionId(session.card.session.id),
        input: [{ type: "text", text: "E2E_RUN_REPLAY_CUTPOINT finish exactly once." }],
      });
      await within(gate.arrived.promise, "the replay-cutpoint model request");
      const started = await opening;
      expect(fault.attempts()).toBe(1);
      expect(started.observation).toEqual({ type: "snapshot", sessionId: session.card.session.id });
      const tail = await fixture.client.runs.subscribe({
        runId: asRunId(started.result.runId),
        segmentId: asSegmentId(started.result.segmentId),
        snapshot: {},
      });
      expect(tail.result.snapshot?.runs).toContainEqual(
        expect.objectContaining({
          id: started.result.runId,
          activeSegmentId: started.result.segmentId,
        }),
      );

      gate.release.resolve();
      const events = await collectRunEvents(tail.events);
      expect(events.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: { kind: "completed" } },
      });
      const runs = await fixture.client.runs
        .list({ sessionId: asSessionId(session.card.session.id) })
        .autoPagingToArray();
      expect(runs).toHaveLength(1);
      expect(runs[0]).toMatchObject({
        id: started.result.runId,
        sessionId: session.card.session.id,
        status: "finished",
        outcome: { kind: "completed" },
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      await faultClient.close();
      await fixture.client.sessions.delete(
        await fixture.deletionTarget(asSessionId(session.card.session.id)),
      );
    }
  }, 30_000);

  it("recovers a cold opening without turning the same input into a retry", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "cold accepted opening",
    });
    const mutationStorage = new MemoryMutationStorage();
    let now = Date.now();
    const clock = vi.spyOn(Date, "now").mockImplementation(() => now);
    const requestMeta = (): RequestMeta => ({
      clientInfo: { name: "cold-opening-e2e", version: "1" },
      clientCapabilities: { features: {}, interruptTypes: ["approval", "question"] },
    });
    const gate = createProviderGate("E2E_RUN_REPLAY_CUTPOINT");
    fixture.providerGate = gate;
    const fault = faultStreamOpening("runs.start");
    const lostLookup: typeof fetch = async (input, init) => {
      const body =
        typeof init?.body === "string" ? (JSON.parse(init.body) as { method: string }) : undefined;
      if (body?.method === "runs.getAcceptance")
        return new Response("lookup unavailable", { status: 503 });
      return fault.fetch(input, init);
    };
    const first = createFlameClient(
      createHttpTransport({ baseUrl: fixture.baseUrl, fetch: lostLookup }),
      {
        requestMeta,
        capabilities: () => fixture.negotiated,
        mutationStorage,
      },
    );
    let cold: FlameClient | undefined;
    let coldLookupAvailable = true;
    let coldLookups = 0;
    const params = {
      sessionId: asSessionId(session.card.session.id),
      input: [{ type: "text" as const, text: "E2E_RUN_REPLAY_CUTPOINT cold receipt." }],
    };
    try {
      const pending = first.runs.start(params);
      await expect(pending).rejects.toMatchObject({ name: "MutationLookupError" });
      await within(gate.arrived.promise, "the cold opening model request");
      expect(mutationStorage.size).toBe(1);
      const evidence = mutationStorage.snapshot();
      await first.close();
      now += fixture.negotiated.limits.receiptMs;
      cold = createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          fetch: (url, init) => {
            if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "runs.getAcceptance") {
              coldLookups++;
              if (!coldLookupAvailable) return Promise.resolve(new Response(null, { status: 503 }));
            }
            return fetch(url, init);
          },
        }),
        { requestMeta, capabilities: () => fixture.negotiated, mutationStorage },
      );
      const [storageKey] = mutationStorage.keys();
      if (storageKey === undefined) throw new Error("expected the original journal key");
      const record = mutationStorage.get(storageKey);
      if (!record || typeof record !== "object" || Array.isArray(record))
        throw new Error("expected the original journal record");
      mutationStorage.set(storageKey, { ...record, command: null });
      const damagedRecovery = await cold.runs.recoverCommands().then(
        (commands) => ({ commands }),
        (error: unknown) => ({ error }),
      );
      const damagedRecord = mutationStorage.get(storageKey);
      mutationStorage.set(storageKey, record);
      const commands = await cold.runs.recoverCommands();
      expect(commands).toHaveLength(1);
      const [recorded] = commands;
      if (recorded?.operation !== "start" || recorded.observation.type !== "recorded")
        throw new Error("expected the original Run opening receipt");
      expect(recorded).toMatchObject({
        idempotencyKey: pending.idempotencyKey,
        observation: {
          type: "recorded",
          acceptance: { type: "accepted", sessionId: session.card.session.id },
        },
      });
      expect(mutationStorage.snapshot()).toEqual(evidence);
      const recovered = recorded.retry();
      expect(recovered.idempotencyKey).toBe(pending.idempotencyKey);
      const opening = await recovered;
      expect(opening.observation).toEqual({ type: "snapshot", sessionId: session.card.session.id });
      expect(fault.attempts()).toBe(1);
      const receipt = await cold.runs.getAcceptance({
        namespace: fixture.negotiated.scope,
        key: pending.idempotencyKey,
        operation: "start",
      });
      expect(receipt).toMatchObject({ type: "accepted", ...opening.result });
      const tail = await cold.runs.subscribe({
        runId: asRunId(opening.result.runId),
        segmentId: asSegmentId(opening.result.segmentId),
        snapshot: {},
      });
      expect(tail.result.snapshot?.runs).toContainEqual(
        expect.objectContaining({
          id: opening.result.runId,
          activeSegmentId: opening.result.segmentId,
        }),
      );
      gate.release.resolve();
      const events = await collectRunEvents(tail.events);
      expect(events.at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { status: "finished", outcome: { kind: "completed" } },
      });
      expect(
        await fixture.client.runs.list({ sessionId: params.sessionId }).autoPagingToArray(),
      ).toHaveLength(1);
      expect(damagedRecovery).toMatchObject({ error: { name: "MutationJournalStorageError" } });
      expect(damagedRecord).toMatchObject({ command: null });

      const fresh = cold.runs.start(params);
      const second = await fresh;
      expect(fresh.idempotencyKey).not.toBe(pending.idempotencyKey);
      expect(second.result.runId).not.toBe(opening.result.runId);
      if (second.observation.type !== "stream") throw new Error("expected the new Run stream");
      expect((await collectRunEvents(second.observation.events)).at(-1)?.event).toMatchObject({
        type: "segment.finished",
        run: { id: second.result.runId, status: "finished" },
      });
      expect(mutationStorage.snapshot()).toEqual(evidence);
      recorded.observation.acknowledge();

      coldLookupAvailable = false;
      const observedLookups = coldLookups;
      const replay = await recorded.retry().then(
        (result) => ({ result }),
        (error: unknown) => ({ error }),
      );
      expect(mutationStorage.size).toBe(0);
      expect(coldLookups).toBe(observedLookups);
      expect(replay).toEqual({ result: opening });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      await first.close();
      await cold?.close();
      clock.mockRestore();
      await fixture.client.sessions.delete(await fixture.deletionTarget(params.sessionId));
    }
  }, 30_000);
});
