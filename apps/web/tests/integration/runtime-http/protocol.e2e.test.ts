import { isJSONObject } from "@frame/sdk/json";
import { installationTarget } from "@/features/plugins/adapters/packages";
import { mkdtemp, rename } from "node:fs/promises";
import { runtimeServiceInspector } from "@/features/connection/adapters/runtimeServiceInspector";
import { join } from "node:path";
import { describe, expect, it, onTestFinished, vi } from "vitest";
import { isCancellationReason } from "dougong";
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
  asSessionId,
  createSidecarClient,
  createHttpTransport,
  contentDigest,
  createMutationSettler,
  mutationSettlementIsUnknown,
} from "@flame/runtime-client";
import {
  HTTP_ENDPOINTS,
  HTTP_HEADERS,
  MAXIMUM_IDEMPOTENCY_KEY_CHARACTERS,
  MINIMUM_IDEMPOTENCY_KEY_CHARACTERS,
  RUNTIME_WATCH_EVENT,
  PROTOCOL_VERSION,
  RPC_HTTP,
  type WatchRuntimeRequest,
} from "@flame/runtime-client/wire";
import { createProviderGate } from "./fakeProvider";
import {
  awaitRun,
  collectSessionChanges,
  nextSingleSessionChange,
  observeInvalidation,
  watchCatalog,
  within,
} from "./observation";
import { faultUnaryResponse } from "./transportFaults";
import { useRuntimeFixture } from "./fixture";
import { MemoryMutationStorage } from "./mutationStorage";

describe("Go Runtime ↔ HTTP ↔ clients: store admission", () => {
  // Moving the store also withdraws the runner socket. Keep provider process
  // recovery outside this comparison of the shared admission boundary.
  const fixture = useRuntimeFixture("store-admission", { packages: [] });

  it("agrees on global admission across readiness, Web, SDK and CLI when the store moves", async () => {
    const sidecar = createSidecarClient({ baseUrl: fixture.baseUrl });
    const inspector = runtimeServiceInspector({
      endpoint: fixture.baseUrl,
      client: fixture.client,
      sidecar,
    });
    const signal = new AbortController().signal;
    const original = await inspector.inspect(signal);
    const moved = join(fixture.suiteRoot, "displaced-store");
    await rename(fixture.runtimeStore, moved);
    try {
      expect(await sidecar.liveness()).toEqual({ live: true });
      expect(await sidecar.readiness()).toEqual({ ready: false, state: "blocked" });
      const refusal = { data: { code: "unavailable" } };
      await expect(inspector.inspect(signal)).rejects.toMatchObject(refusal);
      await expect(fixture.client.sessions.list()).rejects.toMatchObject(refusal);
      await expect(fixture.client.sessions.create({ title: "must not run" })).rejects.toMatchObject(
        {
          data: { code: "unavailable", recorded: false },
        },
      );
      const command = fixture.startCLI(["sessions", "ls", "--json"]);
      try {
        const result = await within(command.done, "CLI admission refusal");
        expect(result.code).not.toBe(0);
        expect(result.stderr + result.stdout).toMatch(/unavailable/i);
      } finally {
        if (command.child.exitCode === null) command.child.kill("SIGKILL");
        await command.done;
      }
    } finally {
      await rename(moved, fixture.runtimeStore);
    }
    const restored = await inspector.inspect(signal);
    expect(restored.processGeneration).toBe(original.processGeneration);
    expect(restored.service.health).toBe("ready");
    expect((await fixture.client.sessions.list({ search: "must not run" })).items).toEqual([]);
  });
});

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: protocol delivery", () => {
  const fixture = useRuntimeFixture("protocol", { packages: ["providers", "schedules"] });

  it("distinguishes an invalid plugin installation from one without retained uses", async () => {
    const plugins = fixture.client.plugins;
    for (const installationId of [
      "00000000-0000-0000-0000-000000000000",
      "00000000-0000-0000-0000-00000000000F",
      "00000000000000000000000000000001",
    ]) {
      await expect(async () => plugins.retention({ installationId })).rejects.toBeInstanceOf(
        RpcProtocolError,
      );
      const response = await fixture.postRPC("plugins.retention", { installationId });
      await expect(response.json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params", field: "/installationId" } },
      });
    }
    const installationId = "00000000-0000-0000-0000-000000000001";
    await expect(plugins.retention({ installationId }).autoPagingToArray()).resolves.toEqual([]);
  });

  it("rejects an empty filter or history identity instead of reading another scope", async () => {
    const {
      card: { session },
    } = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const query = { workspaceId: fixture.workspaceId };
    const listed = await fixture.client.sessions.list(query).autoPagingToArray();
    expect(listed.some(({ session: owner }) => owner.id === session.id)).toBe(true);
    for (const [method, params, field] of [
      ["sessions.list", { workspaceId: "" }, "/workspaceId"],
      ["runs.list", { sessionId: "" }, "/sessionId"],
      ["usage.report", { projectId: "" }, "/projectId"],
      ["items.get", { sessionId: session.id, historyId: "", itemId: "item_missing" }, "/historyId"],
    ] as const) {
      const reply = await fixture.postRPC(method, params);
      await expect(reply.json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params", field } },
      });
    }
    const stale = await fixture.postRPC("items.get", {
      sessionId: session.id,
      historyId: "replaced",
      itemId: "item_missing",
    });
    await expect(stale.json()).resolves.toMatchObject({
      error: { data: { code: "history_changed" } },
    });
  });

  it("requires a valid discovery before trusting a saved scope", async () => {
    const traffic: string[] = [];
    let incomplete = true;
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        expectedScope: fixture.discovery.scope,
        localToken: fixture.localToken,
        async fetch(input, init) {
          const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
          traffic.push(method ?? new URL(String(input)).pathname);
          const response = await fetch(input, init);
          if (!incomplete || method !== "runtime.describe") return response;
          incomplete = false;
          const reply = (await response.json()) as { result: Record<string, unknown> };
          delete reply.result.limits;
          return Response.json(reply, { headers: response.headers });
        },
      }),
    );
    onTestFinished(() => client.close());
    await expect(client.runtime.describe()).rejects.toBeInstanceOf(RpcProtocolError);
    await client.sessions.list();
    expect(traffic).toEqual([
      HTTP_ENDPOINTS.info.path,
      "runtime.describe",
      HTTP_ENDPOINTS.info.path,
      "runtime.describe",
      "sessions.list",
    ]);
  });

  it("authenticates the store before reading content with just a saved scope", async () => {
    const data = new TextEncoder().encode("content on the original store");
    const { value } = await fixture.client.content.stage({
      purpose: "attachment",
      mediaType: "text/plain",
      data,
    });
    const calls: string[] = [];
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        expectedScope: fixture.discovery.scope,
        localToken: fixture.localToken,
        async fetch(input, init) {
          const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
          calls.push(method ?? new URL(String(input)).pathname);
          return fetch(input, init);
        },
      }),
    );
    onTestFinished(() => client.close());
    await expect(client.content.read(value)).resolves.toEqual(data);
    expect(calls.slice(0, 2)).toEqual([HTTP_ENDPOINTS.info.path, "runtime.describe"]);
    await client.sessions.list();
    expect(calls.filter((call) => call === "runtime.describe")).toHaveLength(1);
  });

  it("inspects one public build for each Web connection check", async () => {
    let publicReads = 0;
    let changed = false;
    const config = {
      baseUrl: fixture.baseUrl,
      async fetch(input, init) {
        const response = await fetch(input, init);
        if (new URL(String(input)).pathname !== HTTP_ENDPOINTS.info.path) return response;
        publicReads++;
        if (!changed) return response;
        const info = (await response.json()) as object;
        return Response.json({ ...info, build: "different-build" }, { headers: response.headers });
      },
    } satisfies { baseUrl: string; fetch: typeof fetch };
    const client = createFlameClient(
      createHttpTransport({ ...config, localToken: fixture.localToken }),
    );
    onTestFinished(() => client.close());
    const sidecar = createSidecarClient(config);
    const inspector = runtimeServiceInspector({
      endpoint: config.baseUrl,
      client,
      sidecar,
    });
    const signal = new AbortController().signal;
    const inspection = await inspector.inspect(signal);
    expect(inspection.service.server).toEqual({ name: "flame", version: fixture.discovery.build });
    expect(publicReads).toBe(1);
    changed = true;
    await expect(inspector.inspect(signal)).rejects.toBeInstanceOf(RpcProtocolError);
    expect(publicReads).toBe(2);
  });

  it("checks public information before sending saved credentials to a different revision", async () => {
    const paths: string[] = [];
    const connect = () =>
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        expectedScope: fixture.discovery.scope,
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
      });
    const client = createFlameClient(connect());
    onTestFinished(() => client.close());
    const refused = { data: { code: "revision_mismatch", recorded: false } };
    await expect(client.sessions.list()).rejects.toMatchObject(refused);
    expect(paths).toEqual([HTTP_ENDPOINTS.info.path]);

    const storage = new MemoryMutationStorage();
    const upload = createFlameClient(connect(), {
      mutationStorage: storage,
      capabilities: () => fixture.discovery,
    });
    onTestFinished(() => upload.close());
    await expect(
      upload.content.stage({
        purpose: "restore",
        mediaType: "application/json",
        data: new TextEncoder().encode("{}"),
      }),
    ).rejects.toMatchObject(refused);
    expect(paths).toEqual([HTTP_ENDPOINTS.info.path, HTTP_ENDPOINTS.info.path]);
    expect(upload.content.pending()).toEqual([]);
    expect(storage.size).toBe(0);
  });

  it("binds original keys to explicit field presence without binding object order", async () => {
    const commandKey = crypto.randomUUID();
    const title = "Presence is part of command identity";
    const create = async (params: unknown) =>
      (await fixture.postRPC("sessions.create", params, { commandKey })).json();
    const original = await create({ title, workspaceId: fixture.workspaceId });
    expect(original).toMatchObject({ result: { state: "done", receipt: { key: commandKey } } });
    expect(await create({ workspaceId: fixture.workspaceId, title })).toEqual(original);
    for (const isolated of [false, true]) {
      expect(await create({ title, workspaceId: fixture.workspaceId, isolated })).toMatchObject({
        error: { data: { code: "key_conflict" } },
      });
    }
    const lookup = await fixture.client.commands.get({ key: commandKey });
    expect(original).toHaveProperty("result", lookup.decision);
  });

  it("recovers a staged upload through a second authenticated connection", async () => {
    const config = {
      baseUrl: fixture.baseUrl,
      localToken: fixture.localToken,
      expectedScope: fixture.discovery.scope,
    };
    const original = createHttpTransport(config);
    const next = createHttpTransport(config);
    onTestFinished(async () => {
      await Promise.all([original.close(), next.close()]);
    });
    const data = new TextEncoder().encode('{"title":"snapshot"}');
    const upload = {
      scope: fixture.discovery.scope,
      sha256: await contentDigest(data),
      key: crypto.randomUUID(),
      purpose: "restore" as const,
      name: "trial ②.json",
      mediaType: "application/json",
      data,
    };
    const first = await original.content.stage(upload);
    const retry = await next.content.stage(upload);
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
    expect(await next.content.read(first.value)).toEqual(upload.data);
    const conflict = next.content.stage({ ...upload, purpose: "attachment" });
    await expect(conflict).rejects.toMatchObject({
      status: 409,
      problem: { failure: { code: "key_conflict", recorded: true } },
    });
    await expect(conflict).rejects.not.toSatisfy(mutationSettlementIsUnknown);

    let retiredKey: string | undefined;
    const late = fixture.createRuntimeClient(async (url, init) => {
      const key = new Headers(init?.headers).get(HTTP_HEADERS.idempotencyKey);
      if (key) {
        retiredKey = key;
        await fixture.client.commands.retire({ key });
      }
      return fetch(url, init);
    });
    onTestFinished(() => late.close());
    const retired = late.content.stage({ purpose: "restore", data, mediaType: upload.mediaType });
    await expect(retired).rejects.toMatchObject({
      status: 409,
      problem: { failure: { code: "command_retired", recorded: true } },
    });
    await expect(retired).rejects.not.toSatisfy(mutationSettlementIsUnknown);
    expect(late.content.pending()).toEqual([]);
    if (!retiredKey) throw new Error("the upload was never dispatched");
    expect(await fixture.client.commands.get({ key: retiredKey })).toMatchObject({
      state: "retired",
    });
  });

  it("locates an upload without persisting its bytes and reads a retained response past the replay window", async () => {
    const storage = new MemoryMutationStorage();
    let now = Date.now();
    const clock = vi.spyOn(Date, "now").mockImplementation(() => now);
    const dispatched: string[] = [];
    let accepted: unknown;
    let drop = true;
    const connect = () =>
      createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken: fixture.localToken,
          fetch: async (url, init) => {
            const response = await fetch(url, init);
            const key = new Headers(init?.headers).get(HTTP_HEADERS.idempotencyKey);
            if (!key) return response;
            dispatched.push(key);
            if (drop) {
              drop = false;
              accepted = await response.json();
              throw new Error("upload acknowledgement lost after staging");
            }
            return response;
          },
        }),
        { mutationStorage: storage, capabilities: () => fixture.discovery },
      );
    const first = connect();
    let cold: FlameClient | undefined;
    const plaintext = "Private archive source material";
    const upload = {
      purpose: "restore" as const,
      mediaType: "application/json",
      name: "private-archive-label.json",
      data: new TextEncoder().encode(plaintext),
    };
    try {
      await expect(first.content.stage(upload)).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(dispatched).toHaveLength(1);
      expect(storage.size).toBe(1);
      const stored = JSON.stringify(storage.snapshot());
      expect(stored).not.toContain(plaintext);
      expect(stored).not.toContain(upload.name);
      expect(stored).not.toContain(Buffer.from(upload.data).toString("base64"));
      await first.close();
      now += fixture.discovery.limits.receiptMs + 100;
      cold = connect();
      expect(cold.content.pending()).toEqual([
        { namespace: fixture.discovery.scope, idempotencyKey: dispatched[0] },
      ]);
      const recovered = await cold.content.stage({ ...upload, data: upload.data.slice() });
      expect(recovered).toEqual(accepted);
      expect(dispatched).toHaveLength(1);
      expect(storage.size).toBe(0);
      const distinct = await cold.content.stage({ ...upload, name: "another.json" });
      expect(distinct.receipt.key).not.toBe(dispatched[0]);
      expect(dispatched).toHaveLength(2);
    } finally {
      clock.mockRestore();
      await cold?.close();
      await first.close();
    }
  }, 30000);

  it("keeps incoming notifications and ambiguous envelopes out of command delivery", async () => {
    const sessionIds = async () =>
      (await fixture.client.sessions.list().autoPagingToArray())
        .map(({ session: { id } }) => id)
        .sort();
    const existing = await sessionIds();
    const method = "sessions.create";
    const title = "No session from this envelope";
    const expectFailure = async (
      document: string,
      code: "parse_error" | "invalid_request",
      id: string | null = null,
    ) => {
      const response = await fixture.postRPCDocument(document);
      expect(response.status).toBe(RPC_HTTP.callStatus);
      await expect(response.json()).resolves.toMatchObject({
        jsonrpc: JSONRPC_VERSION,
        id,
        error: {
          code: code === "parse_error" ? -32700 : -32600,
          data: { code, recovery: "fix", requestId: response.headers.get(HTTP_HEADERS.requestId) },
        },
      });
    };
    for (const params of [{ title }, { title, _meta: false }]) {
      await expectFailure(
        JSON.stringify({ jsonrpc: JSONRPC_VERSION, method, params }),
        "invalid_request",
      );
    }

    const call = JSON.stringify({
      jsonrpc: JSONRPC_VERSION,
      id: method,
      method,
      params: { title },
    });
    const duplicateTitle = call.replace('"title":', '"title":"First value","title":');
    await expectFailure(duplicateTitle, "parse_error");
    await expectFailure(`${call} {}`, "parse_error");
    await expectFailure(call.replace(`"id":"${method}"`, '"id":null'), "invalid_request");
    await expectFailure(`[${call}]`, "invalid_request");
    await expectFailure(
      JSON.stringify({ jsonrpc: JSONRPC_VERSION, id: method, method, params: [] }),
      "invalid_request",
      method,
    );
    await expectFailure(
      JSON.stringify({
        jsonrpc: JSONRPC_VERSION,
        id: method,
        method,
        params: {},
        unexpected: true,
      }),
      "invalid_request",
      method,
    );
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
        error: { data: { code: type } },
      });
    }
  });

  it("rejects an undeclared continuation field in a provider page", async () => {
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

  it("requires a coherent original decision and a valid method result before clearing a lost response", async () => {
    const title = crypto.randomUUID();
    const fault = faultUnaryResponse("sessions.create", "afterCommit");
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fault.fetch(input, init);
      if (
        new Headers(init?.headers).get(HTTP_HEADERS.method) !== "commands.get" ||
        fault.lookups().length > 2
      ) {
        return response;
      }
      const reply = (await response.json()) as {
        result: { decision: { receipt: { requestId: string }; value: unknown } };
      };
      if (fault.lookups().length === 1) {
        reply.result.decision.receipt.requestId = crypto.randomUUID();
      } else {
        reply.result.decision.value = { unrelated: true };
      }
      return Response.json(reply, { headers: response.headers });
    });
    try {
      const command = client.sessions.create({ title });
      await expect(command).rejects.toSatisfy(mutationSettlementIsUnknown);
      for (const _ of ["wrong receipt", "invalid value"]) {
        await expect(command.retry()).rejects.toBeInstanceOf(RpcProtocolError);
        expect(client.runtime.pendingCommands()).toMatchObject([
          { idempotencyKey: command.idempotencyKey },
        ]);
      }
      const recovered = await command.retry();
      expect(await sessionsTitled(title)).toEqual([recovered.card]);
      expect(fault.lookups()).toEqual(Array(3).fill(command.idempotencyKey));
      expect(fault.attempts()).toBe(1);
      expect(client.runtime.pendingCommands()).toEqual([]);
    } finally {
      await client.close();
      for (const item of await sessionsTitled(title)) {
        await fixture.client.sessions.delete(
          await fixture.deletionTarget(asSessionId(item.session.id)),
        );
      }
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
      if (original || new URL(String(input)).pathname !== HTTP_ENDPOINTS.rpc.path) {
        return fetch(input, init);
      }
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
      expect(original.body).toMatchObject({
        requestId: original.requestId,
        failure: { code: "unsupported_media", recovery: "fix", recorded: false },
      });
      expect(failure).toHaveProperty("problem", undefined);
      await expect(client.runtime.describe()).resolves.toMatchObject({
        revision: PROTOCOL_VERSION,
        scope: fixture.discovery.scope,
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
    expect(fixture.discovery.instanceId).toBe(discovery.instanceId);
    expect(discovery.revision).toBe(PROTOCOL_VERSION);
    expect(discovery.scope).toMatch(/^idp_[0-9a-f]{32}$/);
    expect(discovery.scope).toBe(fixture.discovery.scope);
    expect(discovery.methods).toContain("runtime.watch");
    expect(discovery.methods).not.toContain("host.invalidate");
    expect(discovery.actor).toEqual({ kind: "owner", id: "local" });
    expect(discovery.workspaceAccess).toMatchObject({
      mode: "hostOwner",
      defaultWorkspaceId: fixture.workspaceId,
    });
    expect(discovery.store).toEqual(fixture.discovery.store);
    expect(discovery.store.generation).not.toBe(discovery.instanceId);
    expect(discovery).not.toHaveProperty("home");

    const { events } = await watchCatalog(fixture.client, { topics: [{ name: "sessions" }] });

    const created = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP contract e2e",
    });
    const sessionId = asSessionId(created.card.session.id);
    expect(created.card.session.version.length).toBeGreaterThan(0);
    await collectSessionChanges(events, ["sessions"], sessionId);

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
      (error: unknown) => error instanceof RpcError && error.data.code === "not_found",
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
      expectedScope: fixture.discovery.scope,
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
      expectedScope: fixture.discovery.scope,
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
              if (chunk.done) {
                output.close();
              } else {
                output.enqueue(chunk.value);
              }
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
          params: { topics: [{ name: "sessions" }] },
        },
        controller.signal,
        { scope: fixture.discovery.scope },
      );
      const stream = transport.recv()[Symbol.asyncIterator]();
      await expect(
        within(stream.next(), "the event stream acknowledgement"),
      ).resolves.toMatchObject({
        done: false,
        value: {
          type: "message",
          message: {
            id: "abort-body",
            result: { topics: [{ name: "sessions" }], readyAt: expect.any(String) },
          },
        },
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
    const topic = { name: "sessions" } as const;
    try {
      for (const topics of [
        [],
        [{ name: "workspace" }],
        [{ name: "sessions", paths: ["."] }],
        [{ name: "contribution" }],
        [{ name: "sessions", sessionId: "" }],
        [{ name: "sessions", projectId: "" }],
        [{ name: "sessions", workspaceId: "" }],
        [{ name: "workspace", workspaceId: fixture.workspaceId, watchId: "" }],
        Array.from({ length: 33 }, (_, index) => ({
          name: "sessions" as const,
          projectId: String(index),
        })),
      ] satisfies WatchRuntimeRequest["topics"][]) {
        await expect(client.runtime.watch({ topics })).rejects.toBeInstanceOf(RpcProtocolError);
      }
      expect(openings).toBe(0);

      const rejected = await fixture.postRPC("runtime.watch", {
        topics: [{ name: "sessions", sessionId: "" }],
      });
      expect(rejected.headers.get(HTTP_HEADERS.contentType)).toContain(RPC_HTTP.documentMediaType);
      await expect(rejected.json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params", field: "/topics/0/sessionId" } },
      });

      const subscription = await client.runtime.watch({ topics: [topic] });
      const events = subscription.events[Symbol.asyncIterator]();
      await expect(client.runtime.watch({ topics: [topic, topic] })).rejects.toBeInstanceOf(
        RpcProtocolError,
      );
      expect(openings).toBe(1);
      await events.return?.();
    } finally {
      await client.close();
    }
  });

  it("intersects session, project and workspace scopes and refuses invalid watch plans", async () => {
    const client = fixture.client;
    const { id: projectId } = await client.projects.create({ name: "Catalog intersection" });
    const {
      card: { session },
    } = await client.sessions.create({
      workspaceId: fixture.workspaceId,
      projectId,
      title: "Catalog scope",
    });
    const sessionId = asSessionId(session.id);
    const topic = {
      name: "sessions",
      sessionId,
      workspaceId: fixture.workspaceId,
      projectId,
    } as const;
    for (const topics of [
      [{ name: "workspace", workspaceId: fixture.workspaceId, paths: ["../outside"] }],
      [
        { name: "workspace", workspaceId: fixture.workspaceId, watchId: "same" },
        { name: "workspace", workspaceId: fixture.workspaceId, watchId: "same", paths: ["."] },
      ],
    ] satisfies WatchRuntimeRequest["topics"][]) {
      await expect(client.runtime.watch({ topics })).rejects.toMatchObject({
        data: { code: "topic_invalid" },
      });
    }
    const { events } = await watchCatalog(client, { topics: [topic] });
    await client.sessions.create({
      workspaceId: fixture.workspaceId,
      projectId,
      title: "Outside session scope",
    });
    await client.sessions.update({
      sessionId,
      version: session.version,
      title: "Inside session scope",
    });
    await expect(within(events.next(), "first scoped session change")).resolves.toMatchObject({
      done: false,
      value: { invalidate: { topic, ref: { type: "Session", id: sessionId } } },
    });
  });
  it("refreshes the scopes a Session leaves without disclosing its new binding", async () => {
    const { client } = fixture;
    const oldProject = await client.projects.create({ name: "Departing" });
    const newProject = await client.projects.create({ name: "Receiving" });
    const oldFolder = fixture.workspaceId;
    const newFolder = await fixture.resolveWorkspaceId(await mkdtemp(join(fixture.root, "move-")));
    const {
      card: { session },
    } = await client.sessions.create({
      workspaceId: oldFolder,
      projectId: oldProject.id,
    });
    const departed = [
      { name: "sessions", projectId: oldProject.id },
      { name: "sessions", workspaceId: oldFolder },
    ] as const;
    const receiving = [
      { name: "sessions", projectId: newProject.id },
      { name: "sessions", workspaceId: newFolder },
      { name: "sessions" },
    ] as const;
    const { events } = await watchCatalog(client, {
      topics: [
        ...departed,
        ...receiving,
        { name: "sessions", projectId: oldProject.id, workspaceId: newFolder },
        { name: "projects", projectId: oldProject.id },
      ],
    });
    await client.sessions.update({
      sessionId: asSessionId(session.id),
      version: session.version,
      projectId: newProject.id,
      workspaceId: newFolder,
    });
    await client.projects.update({
      projectId: oldProject.id,
      version: oldProject.version,
      name: "After the move",
    });
    const observed: { topic: unknown; ref: unknown }[] = [];
    await observeInvalidation(events, "project change after moving a Session", ({ topic, ref }) => {
      if (topic.name === "projects") return true;
      if (ref?.type !== "Project") observed.push({ topic, ref });
    });
    const expected = [
      ...departed.map((topic) => ({ topic, ref: undefined })),
      ...receiving.map((topic) => ({ topic, ref: { type: "Session", id: session.id } })),
    ];
    expect(observed).toHaveLength(expected.length);
    expect(observed).toEqual(expect.arrayContaining(expected));
    expect((await client.sessions.list({ projectId: oldProject.id })).items).toEqual([]);
    expect((await client.sessions.list({ projectId: newProject.id })).items).toMatchObject([
      { session: { id: session.id, workspaceId: newFolder } },
    ]);
  });

  it.each(["gap", "unrequested", "mixed", "empty"] as const)(
    "handles a %s catalog notification on an active subscription",
    async (mode) => {
      const upstream = createHttpTransport({
        baseUrl: fixture.baseUrl,
        localToken: fixture.localToken,
      });
      const request: WatchRuntimeRequest = { topics: [{ name: "sessions" }] };
      let replaced = false;
      const client = createFlameClient(
        {
          ...upstream,
          async *recv() {
            for await (const event of upstream.recv()) {
              if (
                !replaced &&
                event.type === "message" &&
                "method" in event.message &&
                event.message.method === RUNTIME_WATCH_EVENT &&
                "params" in event.message &&
                isJSONObject(event.message.params) &&
                "invalidate" in event.message.params
              ) {
                replaced = true;
                const topics = mode === "unrequested" ? [{ name: "models" }] : request.topics;
                const params = mode === "mixed" ? event.message.params : {};
                yield {
                  ...event,
                  message: {
                    jsonrpc: JSONRPC_VERSION,
                    method: RUNTIME_WATCH_EVENT,
                    params:
                      mode === "empty" ? {} : { ...params, resync: { topics, reason: "gap" } },
                  },
                };
              } else {
                yield event;
              }
            }
          },
        },
        { capabilities: () => fixture.discovery },
      );
      const ids: string[] = [];
      try {
        const subscription = await client.runtime.watch(request);
        expect(subscription.result.topics).toEqual(request.topics);
        const events = subscription.events[Symbol.asyncIterator]();
        ids.push(
          (await fixture.client.sessions.create({ title: "Replaced invalidation" })).card.session
            .id,
        );
        const result = within(events.next(), "catalog resync");
        if (mode !== "gap") {
          await expect(result).rejects.toBeInstanceOf(RpcProtocolError);
          return;
        }
        await expect(result).resolves.toEqual({
          done: false,
          value: { resync: { topics: request.topics, reason: "gap" } },
        });
        const next = (await fixture.client.sessions.create({ title: "Following invalidation" }))
          .card.session.id;
        ids.push(next);
        await nextSingleSessionChange(events, "sessions", next);
      } finally {
        await client.close();
        for (const id of ids) {
          await fixture.client.sessions.delete(await fixture.deletionTarget(asSessionId(id)));
        }
      }
    },
  );

  it("keeps session IDs independent across shared Runtime subscribers", async () => {
    const topic = { name: "sessions" } as const;
    const first = await watchCatalog(fixture.client, { topics: [topic] });
    const second = await watchCatalog(fixture.client, { topics: [topic] });
    const session = await fixture.client.sessions.create({ title: "two independent observers" });
    const change = await nextSingleSessionChange(first.events, topic.name, session.card.session.id);
    if (!change.ref) throw new Error("missing session reference");
    change.ref.id = "mutated";
    const buffered = await observeInvalidation(second.events, "same Session change", (event) =>
      event.at === change.at ? event : undefined,
    );
    expect(buffered).toMatchObject({
      topic,
      ref: { type: "Session", id: session.card.session.id },
    });
  });

  it("keeps a component on the project it subscribed to across a lost connection", async () => {
    const project = await fixture.client.projects.create({ name: "Watched project" });
    const other = await fixture.client.projects.create({ name: "Another project" });
    const topic = { name: "projects" as const, projectId: project.id };
    let interrupt = true;
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      if (interrupt && new Headers(init?.headers).get(HTTP_HEADERS.method) === "runtime.watch") {
        interrupt = false;
        await response.body?.cancel();
        throw new TypeError("lost the opening acknowledgement");
      }
      return response;
    });
    const controller = new AbortController();
    const ready = Promise.withResolvers<void>();
    const changed = Promise.withResolvers<string | undefined>();
    const watch = watchRuntimeTopics(
      client,
      { topics: [topic] },
      controller.signal,
      (event) => {
        if (!event) {
          ready.resolve();
        } else if (event.invalidate) {
          changed.resolve(event.invalidate.topic.projectId);
        }
      },
      () => {
        topic.projectId = other.id;
      },
    );
    try {
      await within(Promise.race([ready.promise, watch]), "component reconnected");
      expect(topic.projectId).toBe(other.id);
      for (const { id, version, name } of [other, project]) {
        await fixture.client.projects.update({ projectId: id, version, name: name + " renamed" });
      }
      await expect(
        within(Promise.race([changed.promise, watch]), "observed project"),
      ).resolves.toBe(project.id);
    } finally {
      controller.abort();
      await watch;
      await client.close();
    }
  });

  it("releases a component subscription when the initial read throws", async () => {
    let openings = 0;
    const client = fixture.createRuntimeClient((input, init) => {
      openings++;
      return fetch(input, init);
    });
    const controller = new AbortController();
    const request: WatchRuntimeRequest = { topics: [{ name: "sessions" }] };
    const failure = new Error("initial read failed");
    try {
      await expect(
        watchRuntimeTopics(client, request, controller.signal, () => {
          throw failure;
        }),
      ).rejects.toBe(failure);
      const replacement = await watchCatalog(client, request);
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
    const request: WatchRuntimeRequest = { topics: [{ name: "sessions" }] };
    const staying = new AbortController();
    const leaving = new AbortController();
    const survivor = client.runtime.watch(request, staying.signal);
    try {
      await within(Promise.race([arrived.promise, survivor]), "shared Runtime opening");
      const canceled = client.runtime.watch(request, leaving.signal);
      const reason = new Error("the second subscriber left");
      leaving.abort(reason);
      await expect(within(canceled, "canceled subscriber", 1_000)).rejects.toBe(reason);
      expect(openings).toBe(1);

      release.resolve();
      const subscription = await within(survivor, "remaining subscriber");
      const events = subscription.events[Symbol.asyncIterator]();
      const session = await fixture.client.sessions.create({ title: "shared event survivor" });
      await collectSessionChanges(
        events,
        request.topics.map((t) => t.name),
        session.card.session.id,
      );
      await events.return?.();

      const replacement = await within(
        client.runtime.watch(request, staying.signal),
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
      const request: WatchRuntimeRequest = { topics: [{ name: "sessions" }] };
      const departing = new AbortController();
      const observing = new AbortController();
      try {
        const buffered = await fixture.client.runtime.watch(request, departing.signal);
        const witness = await fixture.client.runtime.watch(request, observing.signal);
        const events = buffered.events[Symbol.asyncIterator]();
        const session = await fixture.client.sessions.create({
          title: "event pending for two observers",
        });
        await collectSessionChanges(
          witness.events[Symbol.asyncIterator](),
          request.topics.map((t) => t.name),
          session.card.session.id,
        );

        if (stop === "abort") {
          departing.abort();
        } else {
          await events.return?.();
        }
        await expect(events.next()).resolves.toEqual({ done: true, value: undefined });
      } finally {
        departing.abort();
        observing.abort();
      }
    },
  );

  it("rejects a new Run target containing an existing Session identity before admission", async () => {
    const title = "Ambiguous Run target";
    const reply = await fixture.postRPC(
      "runs.start",
      {
        target: { kind: "new", opening: { title }, sessionId: "" },
        input: [{ kind: "text", text: "E2E_RUN never admitted." }],
      },
      { commandKey: crypto.randomUUID() },
    );
    expect(reply.status).toBe(RPC_HTTP.callStatus);
    await expect(reply.json()).resolves.toMatchObject({
      error: { data: { code: "invalid_params" } },
    });
    expect(await sessionsTitled(title)).toEqual([]);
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
        receipt: { method: "sessions.create", scope: fixture.discovery.scope },
        value: { card: { session: { id: sessionId, title } } },
      },
    });
    onTestFinished(async () => {
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    });
    return sessionId;
  };

  it("rejects old revisions at unary, stream and content entrances before issuing a receipt", async () => {
    const data = new TextEncoder().encode("staged text");
    const { value } = await fixture.client.content.stage({
      purpose: "attachment",
      name: "original.txt",
      mediaType: "text/plain",
      data,
    });
    const headers = {
      [HTTP_HEADERS.authorization]: "Bearer " + fixture.localToken,
      [HTTP_HEADERS.scope]: fixture.discovery.scope,
      [HTTP_HEADERS.revision]: "unsupported",
    };
    const commandKey = crypto.randomUUID();
    const uploadKey = crypto.randomUUID();
    const title = "Old revision " + crypto.randomUUID();
    const { readContent, stageContent } = HTTP_ENDPOINTS;
    const refusal = async (reply: Response) => {
      expect(reply.status).toBe(409);
      expect(reply.headers.get(HTTP_HEADERS.revision)).toBe(PROTOCOL_VERSION);
      await expect(reply.json()).resolves.toMatchObject({
        failure: { code: "revision_mismatch", recovery: "upgrade", recorded: false },
        supportedRevision: PROTOCOL_VERSION,
      });
    };
    await refusal(await fixture.postRPC("runtime.describe", {}, headers));
    await refusal(await fixture.postRPC("sessions.create", { title }, { ...headers, commandKey }));
    await refusal(
      await fixture.postRPC("runtime.watch", { topics: [{ name: "sessions" }] }, headers),
    );
    await refusal(
      await fetch(new URL(stageContent.path, fixture.baseUrl), {
        method: stageContent.method,
        body: data,
        headers: {
          ...headers,
          [HTTP_HEADERS.idempotencyKey]: uploadKey,
          [HTTP_HEADERS.purpose]: "attachment",
          [HTTP_HEADERS.sha256]: await contentDigest(data),
          [HTTP_HEADERS.filename]: "other.txt",
          [HTTP_HEADERS.contentType]: "text/plain",
          Accept: RPC_HTTP.documentMediaType,
        },
      }),
    );
    await refusal(
      await fetch(new URL(readContent.path.replace("{ref}", value.ref), fixture.baseUrl), {
        method: readContent.method,
        headers: { ...headers, Range: "bytes=0-1" },
      }),
    );
    for (const key of [commandKey, uploadKey]) {
      expect((await fixture.client.commands.get({ key })).state).toBe("absent");
    }
    expect((await fixture.client.sessions.list({ search: title })).items).toEqual([]);
    expect(await fixture.client.content.read(value)).toEqual(data);
  });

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
        requestId: refused.headers.get(HTTP_HEADERS.requestId),
        failure: { code: "invalid_request", recovery: "fix", recorded: false },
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
      failure: { code: "scope_mismatch", recovery: "refresh", recorded: false },
    });
    const empty = await fixture.postRPC(
      "sessions.create",
      { title, _meta: { protocolVersion: "" } },
      key,
    );
    expect(empty.status).toBe(RPC_HTTP.callStatus);
    await expect(empty.json()).resolves.toMatchObject({
      error: { data: { code: "invalid_params" } },
    });
    await expect(sessionsTitled(title)).resolves.toEqual([]);

    const unknown = await fixture.postRPC("sessions.create", { title, _meta: {} }, key);
    await expect(unknown.json()).resolves.toMatchObject({
      error: { data: { code: "invalid_params" } },
    });
    const accepted = await fixture.postRPC("sessions.create", { title }, key);
    await expectCreated(accepted, title);
  });

  it("rejects an empty Project patch before admission, but accepts an explicit equal value", async () => {
    const {
      id: projectId,
      version,
      name,
    } = await fixture.client.projects.create({ name: "Patch" });
    const key = crypto.randomUUID();
    const update = async (patch: object) =>
      (
        await fixture.postRPC(
          "projects.update",
          { projectId, version, ...patch },
          { commandKey: key },
        )
      ).json();
    await expect(update({})).resolves.toMatchObject({
      error: { data: { code: "invalid_params", recorded: false } },
    });
    expect(await fixture.client.commands.get({ key })).toEqual({ key, state: "absent" });
    await expect(update({ name })).resolves.toMatchObject({
      result: { state: "done", receipt: { key }, value: { id: projectId, name, version } },
    });
  });

  it("requires explicit history and export format", async () => {
    const {
      card: { session },
    } = await fixture.client.sessions.create({ title: "Session export" });
    const key = { sessionId: session.id, historyId: session.historyId };
    for (const params of [
      key,
      { ...key, format: "" },
      { sessionId: session.id, format: "archive" },
    ]) {
      const response = await fixture.postRPC("history.export", params, {
        commandKey: crypto.randomUUID(),
      });
      expect(response.status).toBe(RPC_HTTP.callStatus);
      await expect(response.json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params" } },
      });
    }
  });
  it("retains the same exported Content reference across delivery, replay and status-only lookup", async () => {
    const {
      card: { session },
    } = await fixture.client.sessions.create({ title: "Export receipt" });
    const key = crypto.randomUUID();
    const send = async () =>
      (
        await fixture.postRPC(
          "history.export",
          {
            sessionId: session.id,
            historyId: session.historyId,
            format: "archive",
          },
          { commandKey: key },
        )
      ).json();
    const original = await send();
    const lookup = await fixture.client.commands.get({ key });
    if (lookup.state !== "accepted" || lookup.decision?.state !== "done" || !lookup.receipt) {
      throw new Error("export was not decided");
    }
    expect(original).toHaveProperty("result", lookup.decision);
    expect(lookup.receipt.refs).toEqual([{ type: "Content", id: expect.any(String) }]);
    expect(original).toHaveProperty("result.value.file.ref", lookup.receipt.refs[0]?.id);
    await expect(send()).resolves.toEqual(original);
    const status = await fixture.client.commands.get({ key, includeResult: false });
    expect(status).toHaveProperty("receipt", lookup.receipt);
    expect(status).not.toHaveProperty("decision");
  });

  it("enforces the advertised wait budget without changing a command's intent", async () => {
    const key = crypto.randomUUID();
    const title = crypto.randomUUID();
    const max = fixture.discovery.limits.waitMs;
    const create = (waitMs: unknown) =>
      fixture
        .postRPC("sessions.create", { title, _command: { key, waitMs } })
        .then((reply) => reply.json());
    for (const wait of [-1, max + 1, 1.5, null, "1"]) {
      await expect(create(wait)).resolves.toMatchObject({
        error: { data: { code: "invalid_params" } },
      });
      await expect(
        (await fixture.postRPC("commands.get", { key, waitMs: wait })).json(),
      ).resolves.toMatchObject({ error: { data: { code: "invalid_params" } } });
    }
    expect(await fixture.client.commands.get({ key })).toEqual({ key, state: "absent" });
    try {
      const original: unknown = await create(0);
      expect(original).toMatchObject({
        result: { state: "done", receipt: { key, method: "sessions.create" } },
      });
      await expect(create(max)).resolves.toEqual(original);
      expect(await sessionsTitled(title)).toHaveLength(1);
    } finally {
      for (const row of await sessionsTitled(title)) {
        await fixture.client.sessions.delete(
          await fixture.deletionTarget(asSessionId(row.session.id)),
        );
      }
    }
  });

  it("admits the same idempotency key through dispatch and receipt lookup", async () => {
    const lookup = (key: string) => fixture.postRPC("commands.get", { key });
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
      error: { data: { code: "invalid_params" } },
    });

    const refused = await lookup(multibyteKey);
    expect(refused.status).toBe(RPC_HTTP.callStatus);
    await expect(refused.json()).resolves.toMatchObject({
      error: { data: { code: "invalid_params", field: "/key" } },
    });
    for (const invalid of [
      "k".repeat(MINIMUM_IDEMPOTENCY_KEY_CHARACTERS - 1),
      "k".repeat(MAXIMUM_IDEMPOTENCY_KEY_CHARACTERS + 1),
      "k".repeat(30) + "/",
    ]) {
      await expect((await lookup(invalid)).json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params" } },
      });
      await expect((await cancel(invalid)).json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params" } },
      });
    }
    const portableKey = "k".repeat(MAXIMUM_IDEMPOTENCY_KEY_CHARACTERS - 2) + "-_";
    await expect((await lookup(portableKey)).json()).resolves.toMatchObject({
      result: { state: "absent" },
    });
    await expect((await cancel(portableKey)).json()).resolves.toMatchObject({
      error: { data: { code: "condition_stale", recorded: false } },
    });
    await expect((await lookup(portableKey)).json()).resolves.toMatchObject({
      result: { state: "absent" },
    });

    const transport = createHttpTransport({
      expectedScope: fixture.discovery.scope,
      baseUrl: fixture.baseUrl,
      localToken: fixture.localToken,
    });
    const gate = createProviderGate("E2E_RUN use the available key.");
    fixture.providerGate = gate;
    try {
      const reply = transport.recv()[Symbol.asyncIterator]().next();
      await transport.send(
        {
          jsonrpc: JSONRPC_VERSION,
          id: "key-admission",
          method: "runs.start",
          params: {
            target: await fixture.startTarget(asSessionId(session.card.session.id)),
            input: [{ kind: "text", text: gate.marker }],
          },
        },
        undefined,
        { command: { key: portableKey }, scope: fixture.discovery.scope },
      );
      const opening = await reply;
      const lookupResult = await fixture.client.commands.get({ key: portableKey });
      expect(lookupResult).toMatchObject({
        state: "accepted",
        receipt: { key: portableKey, method: "runs.start" },
        decision: { state: "done", value: { sessionId: session.card.session.id } },
      });
      expect(opening).toMatchObject({
        done: false,
        value: {
          type: "message",
          message: { id: "key-admission", result: lookupResult.decision?.value },
        },
      });
      const conflict = await fixture.postRPC(
        "sessions.create",
        { title: "key conflict" },
        { commandKey: portableKey },
      );
      await expect(conflict.json()).resolves.toMatchObject({
        error: { data: { code: "key_conflict" } },
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      await transport.close();
    }
  });

  it.each([
    {
      label: "skill state",
      changes: { skills: { demo: "" } },
      violation: { field: "/skills/demo" },
    },
    {
      label: "component names",
      changes: {
        inputs: { Input: { op: "clear" } },
        skills: { "Invalid Skill": false },
      },
      violation: {
        field: "/inputs/Input",
        message: expect.stringContaining("/skills/Invalid Skill:"),
      },
    },
  ])(
    "leaves a plugin configuration key reusable after rejecting $label",
    async ({ changes, violation }) => {
      const installation = await fixture.packageNamed("flame.providers");
      const key = crypto.randomUUID();
      const configure = async (changes: object) => {
        const response = await fixture.postRPC(
          "plugins.configure",
          { ...installationTarget(installation), ...changes },
          { commandKey: key },
        );
        expect(response.status).toBe(RPC_HTTP.callStatus);
        return response.json();
      };

      const invalid = await configure(changes);
      expect(invalid).toMatchObject({
        error: { data: { code: "invalid_params", ...violation } },
      });
      expect(await fixture.client.commands.get({ key })).toEqual({ key, state: "absent" });
      const valid = { inputs: { "azure-deployments": { op: "clear" } } };
      await expect(configure(valid)).resolves.toMatchObject({
        result: {
          state: "done",
          receipt: { key },
          value: { id: installation.id, selected: { digest: installation.selected.digest } },
        },
      });
    },
  );

  it("converges unary mutations across pre-admission and post-commit disconnects", async () => {
    const { events } = await watchCatalog(fixture.client, { topics: [{ name: "sessions" }] });
    const createdIds: string[] = [];

    try {
      for (const cutpoint of ["beforeCommit", "afterCommit"] as const) {
        const fault = faultUnaryResponse("sessions.create", cutpoint);
        const faultClient = createFlameClient(
          createHttpTransport({
            baseUrl: fixture.baseUrl,
            localToken: fixture.localToken,
            fetch: fault.fetch,
          }),
          {
            capabilities: () => fixture.discovery,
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
          expect(fault.lookups()).toEqual([original.idempotencyKey]);
          expect(fault.attempts()).toBe(cutpoint === "beforeCommit" ? 2 : 1);
          await expect(
            fixture.client.sessions.get(asSessionId(created.card.session.id)),
          ).resolves.toEqual(created);
          await nextSingleSessionChange(events, "sessions", created.card.session.id);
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
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken: fixture.localToken,
          fetch: fault.fetch,
        }),
        {
          capabilities: () => fixture.discovery,
        },
      );
      try {
        const original = faultClient.sessions.delete(
          await fixture.deletionTarget(asSessionId(deletedId)),
        );
        await expect(original).rejects.toSatisfy(mutationSettlementIsUnknown);
        expect(fault.attempts()).toBe(1);
        await original.retry();
        expect(fault.lookups()).toEqual([original.idempotencyKey]);
        expect(fault.attempts()).toBe(1);
      } finally {
        await faultClient.close();
      }
      await nextSingleSessionChange(events, "sessions", deletedId);
      await expect(fixture.client.sessions.get(asSessionId(deletedId))).rejects.toSatisfy(
        (error: unknown) => error instanceof RpcError && error.data.code === "not_found",
      );
    } finally {
      for (const id of createdIds) {
        await fixture.client.sessions.delete(await fixture.deletionTarget(asSessionId(id)));
      }
    }
  }, 30_000);

  it("starts a fresh identical command and recovers the original by its retained identity", async () => {
    const method = "sessions.create";
    const title = "Separate same-input Session commands";
    const params = { workspaceId: fixture.workspaceId, title };
    const mutationStorage = new MemoryMutationStorage();

    const options = {
      capabilities: () => fixture.discovery,
      mutationStorage,
    };
    const lost = faultUnaryResponse(method, "afterCommit");
    const original = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        localToken: fixture.localToken,
        fetch: (url, init) => {
          if (lost.attempts() > 0) throw new Error("disconnected before original command recovery");
          return lost.fetch(url, init);
        },
      }),
      options,
    );
    const deliveries: (string | null)[] = [];
    const cold = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        localToken: fixture.localToken,
        fetch: (url, init) => {
          deliveries.push(new Headers(init?.headers).get(HTTP_HEADERS.method));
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

      expect(() =>
        cold.runtime.retryCommand(method, pending, { ...params, title: "changed" }),
      ).toThrow(MutationJournalOwnershipError);
      expect(deliveries).toEqual([method]);
      await expect(cold.runtime.retryCommand(method, pending, params)).resolves.toEqual(
        await fixture.client.sessions.get(asSessionId(accepted.session.id)),
      );
      expect(cold.runtime.pendingCommands()).toEqual([]);
      expect(() => cold.runtime.retryCommand(method, pending, params)).toThrow(
        MutationJournalOwnershipError,
      );
      expect(deliveries).toEqual([method, "commands.get"]);
    } finally {
      await Promise.all([original.close(), cold.close()]);
      for (const session of await fixture.client.sessions.list().autoPagingToArray()) {
        if (session.session.title === title) {
          await fixture.client.sessions.delete(
            await fixture.deletionTarget(asSessionId(session.session.id)),
          );
        }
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
        [method, "commands.get"].includes(new Headers(init?.headers).get(HTTP_HEADERS.method) ?? "")
      ) {
        throw new Error("disconnected before the first mutation could be reobserved");
      }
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
      for (const session of await sessions()) {
        await fixture.client.sessions.delete(
          await fixture.deletionTarget(asSessionId(session.session.id)),
        );
      }
    }
  }, 30_000);

  it("retains an accepted command at its deadline until an explicit retry", async () => {
    const method = "sessions.create";
    const title = "One Session across a mutation observation deadline";
    const deliveries: (string | null)[] = [];
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      const current = new Headers(init?.headers).get(HTTP_HEADERS.method);
      deliveries.push(current);
      if (current !== method || deliveries.length !== 1) return response;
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
      expect(deliveries).toEqual([method]);
      expect(await sessions()).toHaveLength(1);
      const [pending] = client.runtime.pendingCommands();
      if (pending?.method !== method) throw new Error("missing original Session command");
      const session = await client.runtime.retryCommand(method, pending, {
        title,
        workspaceId: fixture.workspaceId,
      });
      expect(deliveries).toEqual([method, "commands.get"]);
      expect(await sessions()).toEqual([session.card]);
      expect(client.runtime.pendingCommands()).toEqual([]);
    } finally {
      settler.dispose();
      await client.close();
      for (const session of await sessions()) {
        await fixture.client.sessions.delete(
          await fixture.deletionTarget(asSessionId(session.session.id)),
        );
      }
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
        localToken: fixture.localToken,
        fetch: (url, init) => {
          if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "sessions.create") {
            deliveries++;
          }
          return globalThis.fetch(url, init);
        },
      }),
      {
        capabilities: () => fixture.discovery,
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
        if (session.session.title === title) {
          await fixture.client.sessions.delete(
            await fixture.deletionTarget(asSessionId(session.session.id)),
          );
        }
      }
    }
  }, 30_000);

  it("keeps the cancellation cause and the original dispatched command", async () => {
    const responded = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const controller = new AbortController();
    const mutationStorage = new MemoryMutationStorage();
    const title = "Session committed before its observer canceled";
    let attempts = 0;
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        localToken: fixture.localToken,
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
      { capabilities: () => fixture.discovery, mutationStorage },
    );
    const command = client.sessions.create({ title }, controller.signal);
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
      expect(attempts).toBe(1);
    } finally {
      release.resolve();
      await client.close();
      for (const session of await createdSessions()) {
        await fixture.client.sessions.delete(
          await fixture.deletionTarget(asSessionId(session.session.id)),
        );
      }
    }
  }, 30_000);

  it("withdraws an unsent mutation and keeps its confirmed retry settled", async () => {
    const mutationStorage = new MemoryMutationStorage();
    let dispatched = 0;
    let available = true;
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        localToken: fixture.localToken,
        fetch: (url, init) => {
          if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "sessions.create") {
            dispatched++;
            if (!available) return Promise.resolve(new Response(null, { status: 503 }));
          }
          return fetch(url, init);
        },
      }),
      { capabilities: () => fixture.discovery, mutationStorage },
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

  it("reattaches one committed Run after its command acknowledgement is lost", async () => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP command replay cutpoint",
    });
    const gate = createProviderGate("E2E_RUN_REPLAY_CUTPOINT");
    fixture.providerGate = gate;
    const fault = faultUnaryResponse("runs.start", "afterCommit");
    const faultClient = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        localToken: fixture.localToken,
        fetch: fault.fetch,
      }),
      {
        capabilities: () => fixture.discovery,
      },
    );

    try {
      const opening = faultClient.runs.start({
        target: await fixture.startTarget(asSessionId(session.card.session.id)),
        input: [{ kind: "text", text: "E2E_RUN_REPLAY_CUTPOINT finish exactly once." }],
      });
      await within(gate.arrived.promise, "the replay-cutpoint model request");
      const started = await opening;
      expect(fault.attempts()).toBe(1);
      expect(
        (await fixture.client.sessions.snapshot({ sessionId: started.sessionId })).info.card
          .activeRootId,
      ).toBe(started.runId);
      gate.release.resolve();
      await expect(awaitRun(fixture.client, started)).resolves.toMatchObject({
        status: "finished",
        outcome: { kind: "completed" },
      });
      const runs = await fixture.client.runs
        .list({ sessionId: asSessionId(session.card.session.id) })
        .autoPagingToArray();
      expect(runs).toHaveLength(1);
      expect(runs[0]).toMatchObject({
        id: started.runId,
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

    const gate = createProviderGate("E2E_RUN_REPLAY_CUTPOINT");
    fixture.providerGate = gate;
    const fault = faultUnaryResponse("runs.start", "afterCommit");
    const lostLookup: typeof fetch = async (input, init) => {
      const body =
        typeof init?.body === "string" ? (JSON.parse(init.body) as { method: string }) : undefined;
      if (body?.method === "commands.get") {
        return new Response("lookup unavailable", { status: 503 });
      }
      return fault.fetch(input, init);
    };
    const first = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        localToken: fixture.localToken,
        fetch: lostLookup,
      }),
      {
        capabilities: () => fixture.discovery,
        mutationStorage,
      },
    );
    let cold: FlameClient | undefined;
    let coldLookupAvailable = true;
    let coldLookups = 0;
    const sessionId = asSessionId(session.card.session.id);
    const params = {
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text" as const, text: "E2E_RUN_REPLAY_CUTPOINT cold receipt." }],
    };
    try {
      const pending = first.runs.start(params);
      await expect(pending).rejects.toMatchObject({ name: "MutationLookupError" });
      await within(gate.arrived.promise, "the cold opening model request");
      expect(mutationStorage.size).toBe(1);
      const evidence = mutationStorage.snapshot();
      await first.close();
      now += fixture.discovery.limits.receiptMs;
      cold = createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken: fixture.localToken,
          fetch: (url, init) => {
            if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "commands.get") {
              coldLookups++;
              if (!coldLookupAvailable) return Promise.resolve(new Response(null, { status: 503 }));
            }
            return fetch(url, init);
          },
        }),
        { capabilities: () => fixture.discovery, mutationStorage },
      );
      const [storageKey] = mutationStorage.keys();
      if (storageKey === undefined) throw new Error("expected the original journal key");
      const record = mutationStorage.get(storageKey);
      if (!record || typeof record !== "object" || Array.isArray(record)) {
        throw new Error("expected the original journal record");
      }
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
      if (recorded?.operation !== "start" || recorded.observation.type !== "recorded") {
        throw new Error("expected the original Run opening receipt");
      }
      expect(recorded).toMatchObject({
        idempotencyKey: pending.idempotencyKey,
        observation: {
          type: "recorded",
          receipt: { method: "runs.start", key: pending.idempotencyKey },
        },
      });
      expect(mutationStorage.snapshot()).toEqual(evidence);
      const recovered = recorded.retry();
      expect(recovered.idempotencyKey).toBe(pending.idempotencyKey);
      const opening = await recovered;
      expect(fault.attempts()).toBe(1);
      const lookup = await cold.commands.get({ key: pending.idempotencyKey });
      expect(lookup).toMatchObject({ state: "accepted", decision: { value: opening } });
      const view = await cold.sessions.snapshot({ sessionId });
      expect(view.info.card.activeRootId).toBe(opening.runId);
      gate.release.resolve();
      await expect(awaitRun(cold, opening)).resolves.toMatchObject({
        status: "finished",
        outcome: { kind: "completed" },
      });
      expect(await fixture.client.runs.list({ sessionId }).autoPagingToArray()).toHaveLength(1);
      expect(damagedRecovery).toMatchObject({ error: { name: "MutationJournalStorageError" } });
      expect(damagedRecord).toMatchObject({ command: null });

      const fresh = cold.runs.start({ ...params, target: await fixture.startTarget(sessionId) });
      const second = await fresh;
      expect(fresh.idempotencyKey).not.toBe(pending.idempotencyKey);
      expect(second.runId).not.toBe(opening.runId);
      await expect(awaitRun(cold, second)).resolves.toMatchObject({
        id: second.runId,
        status: "finished",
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
    }
  }, 30_000);
});
