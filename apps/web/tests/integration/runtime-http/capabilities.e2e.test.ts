import { mkdir, realpath } from "node:fs/promises";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { mutationSettlementIsUnknown } from "@flame/runtime-client";
import {
  asSessionId,
  createFlameClient,
  createHttpTransport,
  RpcConnectionError,
} from "@flame/runtime-client";
import { HTTP_HEADERS, PROTOCOL_VERSION, RPC_HTTP } from "@flame/runtime-client/wire";
import { useRuntimeFixture } from "./fixture";
import { faultUnaryResponse } from "./transportFaults";
import { MemoryMutationStorage } from "./mutationStorage";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: capability conditions", () => {
  const fixture = useRuntimeFixture("capabilities", { isolationUnavailable: true });

  it("requires isolation for an explicit false patch before reserving its key", async () => {
    expect(fixture.negotiated?.features.isolation?.enabled).toBe(false);
    const created = await fixture.client.sessions.create({ title: "Original session" });
    const sessionId = asSessionId(created.id);
    const headers = { [HTTP_HEADERS.idempotencyKey]: crypto.randomUUID() };
    const update = { sessionId, expectedRevision: created.revision, title: "Edited session" };

    let dispatched = 0;
    const client = fixture.createRuntimeClient((...args) => {
      dispatched++;
      return fetch(...args);
    });
    try {
      expect(() => client.sessions.update({ ...update, isolated: false })).toThrow(
        expect.objectContaining({
          data: {
            type: "capability_not_negotiated",
            requiredCapabilities: [{ type: "feature", name: "isolation" }],
          },
        }),
      );
      expect(dispatched).toBe(0);
    } finally {
      await client.close();
    }

    const denied = await fixture.postRPC(
      "sessions.update",
      { ...update, isolated: false },
      headers,
    );
    await expect(fixture.client.sessions.get(sessionId)).resolves.toEqual(created);
    expect(denied.status).toBe(RPC_HTTP.callStatus);
    await expect(denied.json()).resolves.toMatchObject({
      error: {
        data: {
          problem: {
            type: "capability_not_negotiated",
            requiredCapabilities: [{ type: "feature", name: "isolation" }],
          },
        },
      },
    });

    const accepted = await fixture.postRPC("sessions.update", update, headers);
    expect(accepted.status).toBe(RPC_HTTP.callStatus);
    await expect(accepted.json()).resolves.toMatchObject({
      result: { id: sessionId, revision: created.revision + 1, title: update.title },
    });
  });

  it("replays a committed relocation after the client's discovery changes", async () => {
    const discovery = fixture.negotiated;
    if (!discovery) throw new Error("Runtime discovery is unavailable");
    const relocation = discovery.features.relocate;
    if (!relocation?.enabled) throw new Error("Runtime capability relocation is unavailable");
    const destination = join(fixture.root, "relocated-session");
    await mkdir(destination);
    const original = await fixture.client.sessions.create({
      title: "original workspace",
      workspace: { path: fixture.root },
    });
    const sessionId = asSessionId(original.id);
    const unavailable = {
      ...discovery,
      features: { ...discovery.features, relocate: { ...relocation, enabled: false } },
    };
    const loss = faultUnaryResponse("sessions.update", "afterCommit");
    let capabilities = discovery;
    const sentKeys: Array<string | null> = [];
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        fetch: async (input, init) => {
          sentKeys.push(new Headers(init?.headers).get(HTTP_HEADERS.idempotencyKey));
          const response = await loss.fetch(input, init);
          capabilities = unavailable;
          return response;
        },
      }),
      { capabilities: () => capabilities },
    );
    try {
      const command = client.sessions.update({
        sessionId,
        expectedRevision: original.revision,
        workspace: { path: destination },
      });
      await expect(command).rejects.toBeInstanceOf(RpcConnectionError);
      expect(sentKeys).toEqual([command.idempotencyKey]);
      const committed = await fixture.client.sessions.get(sessionId);
      expect(committed).toMatchObject({
        revision: original.revision + 1,
        workspace: { ref: { path: await realpath(destination) } },
      });
      await expect(command.retry()).resolves.toEqual(committed);
      expect(sentKeys).toEqual([command.idempotencyKey, command.idempotencyKey]);
    } finally {
      await client.close();
    }
  });

  it("requires the child Run opt-in when the descendant flag is true", async () => {
    const withoutDescendants = await fixture.postRPC("runs.list", { includeDescendants: false });
    await expect(withoutDescendants.json()).resolves.toMatchObject({ result: { data: [] } });

    const withDescendants = await fixture.postRPC("runs.list", { includeDescendants: true });
    await expect(withDescendants.json()).resolves.toMatchObject({
      error: {
        data: {
          problem: {
            type: "capability_not_negotiated",
            requiredCapabilities: [{ type: "feature", name: "childRuns" }],
          },
        },
      },
    });
  });

  it("applies the same capability admission to typed and exact JSON queries", async () => {
    const discovery = fixture.negotiated;
    const childRuns = discovery?.features.childRuns;
    if (!discovery || !childRuns?.enabled) throw new Error("expected live child Run support");
    const session = await fixture.client.sessions.create({ title: "Exact query admission" });
    const sessionId = asSessionId(session.id);
    let dispatched = 0;
    let metadataReads = 0;
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        fetch: (...args) => {
          dispatched++;
          return fetch(...args);
        },
      }),
      {
        capabilities: () => ({
          ...discovery,
          features: { ...discovery.features, childRuns: { ...childRuns, enabled: false } },
        }),
        requestMeta: () => {
          metadataReads++;
          return {
            protocolVersion: PROTOCOL_VERSION,
            clientCapabilities: { features: { childRuns: { enabled: true } } },
          };
        },
      },
    );
    try {
      const refusal = {
        data: {
          type: "capability_not_negotiated",
          requiredCapabilities: [{ type: "feature", name: "childRuns" }],
        },
      };
      await expect(client.sessions.snapshot({ sessionId, includeDescendants: true })).rejects.toMatchObject(refusal);
      await expect(
        client.queryJSON("sessions.snapshot", { sessionId, includeDescendants: true }),
      ).rejects.toMatchObject(refusal);
      expect(dispatched).toBe(0);

      const snapshot = await client.queryJSON("sessions.snapshot", { sessionId });
      expect(JSON.parse(snapshot)).toMatchObject({ session: { id: sessionId } });
      expect(dispatched).toBe(1);
      expect(metadataReads).toBe(3);
    } finally {
      await client.close();
      await fixture.client.sessions.delete(sessionId);
    }
  });

  it("settles a previously dispatched command using its recorded refusal", async () => {
    const created = await fixture.client.sessions.create({ title: "Initial revision" });
    const sessionId = asSessionId(created.id);
    const edited = await fixture.client.sessions.update({
      sessionId,
      expectedRevision: created.revision,
      title: "Latest revision",
    });
    const loss = faultUnaryResponse("sessions.update", "afterCommit");
    const client = fixture.createRuntimeClient(loss.fetch);
    try {
      const original = client.sessions.update({
        sessionId,
        expectedRevision: created.revision,
        title: "Stale edit",
      });
      await expect(original).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(loss.attempts()).toBe(1);
      await expect(original.retry()).rejects.toMatchObject({
        name: "RpcError",
        data: { type: "revision_conflict" },
        recordedOutcome: true,
      });
      expect(loss.attempts()).toBe(2);
      await expect(fixture.client.sessions.get(sessionId)).resolves.toEqual(edited);
    } finally {
      await client.close();
    }
  });
});

describe.skipIf(process.platform !== "darwin")("Runtime replay after capability loss", () => {
  const fixture = useRuntimeFixture("capability-replay");

  const restartRuntime = async (isolationUnavailable: boolean) => {
    await fixture.client.close();
    await fixture.stopRuntimeProcess();
    await fixture.startRuntimeProcess({ isolationUnavailable });
    fixture.client = fixture.createRuntimeClient();
    fixture.negotiated = (await fixture.client.runtime.discover()).capabilities;
  };

  it("retains the original command when Runtime refuses a replay before checking its receipt", async () => {
    expect(fixture.negotiated?.features.isolation?.enabled).toBe(true);
    const created = await fixture.client.sessions.create({ title: "Before capability loss" });
    const sessionId = asSessionId(created.id);
    const params = {
      sessionId,
      expectedRevision: created.revision,
      title: "Committed before capability loss",
      isolated: false,
    };
    const mutationStorage = new MemoryMutationStorage();
    const openClient = (fetch?: typeof globalThis.fetch) =>
      createFlameClient(createHttpTransport({ baseUrl: fixture.baseUrl, fetch }), {
        capabilities: () => fixture.negotiated,
        mutationStorage,
      });
    const first = openClient(async (...args) => {
      const response = await fetch(...args);
      await response.arrayBuffer();
      throw new Error("connection lost after receiving the Runtime response");
    });
    const original = first.sessions.update(params);
    const retryOriginal = (client: ReturnType<typeof openClient>) => {
      const pending = client.runtime
        .pendingCommands()
        .find(
          ({ idempotencyKey, method }) =>
            idempotencyKey === original.idempotencyKey && method === "sessions.update",
        );
      if (!pending) throw new Error("the original Session update was not retained");
      return client.runtime.retryCommand("sessions.update", pending, params);
    };
    try {
      await expect(original).rejects.toBeInstanceOf(RpcConnectionError);
      expect(mutationStorage.size).toBe(1);
    } finally {
      await first.close();
    }
    const committed = await fixture.client.sessions.get(sessionId);
    expect(committed).toMatchObject({ title: params.title, revision: created.revision + 1 });

    await restartRuntime(true);
    expect(fixture.negotiated?.features.isolation?.enabled).toBe(false);
    const restricted = openClient();
    try {
      const replay = retryOriginal(restricted);
      expect(replay.idempotencyKey).toBe(original.idempotencyKey);
      await expect(replay).rejects.toMatchObject({
        name: "MutationLookupError",
        cause: { data: { type: "capability_not_negotiated" }, recordedOutcome: false },
      });
      expect(mutationStorage.size).toBe(1);
    } finally {
      await restricted.close();
    }

    await restartRuntime(false);
    const restored = openClient();
    try {
      const replay = retryOriginal(restored);
      expect(replay.idempotencyKey).toBe(original.idempotencyKey);
      await expect(replay).resolves.toEqual(committed);
      expect(mutationStorage.size).toBe(0);
    } finally {
      await restored.close();
    }
  }, 30_000);
});
