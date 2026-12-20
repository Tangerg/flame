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
import { RPC_HTTP } from "@flame/runtime-client/wire";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { faultUnaryResponse } from "./transportFaults";
import { MemoryMutationStorage } from "./mutationStorage";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: capability conditions", () => {
  const fixture = useRuntimeFixture("capabilities", {
    packages: ["providers"],
    isolationUnavailable: true,
  });

  it("refuses unavailable isolation without mutating the Session and permits disabling it", async () => {
    expect(fixture.negotiated.features.isolation?.enabled).toBe(false);
    const created = await fixture.client.sessions.create({ title: "Original session" });
    const sessionId = asSessionId(created.card.session.id);
    const update = { sessionId, version: created.card.session.version, title: "Edited session" };
    await expect(
      fixture.client.sessions.update({ ...update, isolated: true }),
    ).rejects.toMatchObject({ data: { type: "isolation_unavailable" } });
    await expect(fixture.client.sessions.get(sessionId)).resolves.toEqual(created);
    const headers = { commandKey: crypto.randomUUID() };
    const accepted = await fixture.postRPC(
      "sessions.update",
      { ...update, isolated: false },
      headers,
    );
    expect(accepted.status).toBe(RPC_HTTP.callStatus);
    const reply = await accepted.json();
    expect(reply).toMatchObject({
      result: {
        receipt: { key: headers.commandKey },
        value: { id: sessionId, title: update.title, isolated: false, version: expect.any(String) },
      },
    });
    expect(reply).not.toMatchObject({
      result: { value: { version: created.card.session.version } },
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
      workspaceId: fixture.workspaceId,
    });
    const sessionId = asSessionId(original.card.session.id);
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
          sentKeys.push(rpcCommandKey(init?.body));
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
        version: original.card.session.version,
        workspaceId: await fixture.resolveWorkspaceId(destination),
      });
      await expect(command).rejects.toBeInstanceOf(RpcConnectionError);
      expect(sentKeys).toEqual([command.idempotencyKey]);
      const committed = await fixture.client.sessions.get(sessionId);
      expect(committed.card.session.version).not.toBe(original.card.session.version);
      expect(committed.card.session).toMatchObject({
        version: expect.any(String),
        workspaceId: await fixture.resolveWorkspaceId(destination),
      });
      await expect(fixture.workspacePath(committed.card.session.workspaceId)).resolves.toEqual(
        await realpath(destination),
      );
      await expect(command.retry()).resolves.toEqual(committed.card.session);
      expect(sentKeys).toEqual([command.idempotencyKey, command.idempotencyKey]);
    } finally {
      await client.close();
    }
  });

  it("requires the child Run opt-in when the descendant flag is true", async () => {
    const withoutDescendants = await fixture.postRPC("runs.list", { includeChildren: false });
    await expect(withoutDescendants.json()).resolves.toMatchObject({ result: { items: [] } });

    const withDescendants = await fixture.postRPC("runs.list", { includeChildren: true });
    await expect(withDescendants.json()).resolves.toMatchObject({
      error: {
        data: {
          problem: {
            type: "capability_unavailable",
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
    const sessionId = asSessionId(session.card.session.id);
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
            clientCapabilities: { features: { childRuns: { enabled: true } } },
          };
        },
      },
    );
    try {
      const refusal = {
        data: {
          type: "capability_unavailable",
          requiredCapabilities: [{ type: "feature", name: "childRuns" }],
        },
      };
      await expect(
        client.sessions.snapshot({ sessionId, includeChildren: true }),
      ).rejects.toMatchObject(refusal);
      await expect(
        client.queryJSON("sessions.snapshot", { sessionId, includeChildren: true }),
      ).rejects.toMatchObject(refusal);
      expect(dispatched).toBe(0);

      const snapshot = await client.queryJSON("sessions.snapshot", { sessionId });
      expect(JSON.parse(snapshot)).toMatchObject({
        info: { card: { session: { id: sessionId } } },
      });
      expect(dispatched).toBe(1);
      expect(metadataReads).toBe(3);
    } finally {
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  });

  it("settles a previously dispatched command using its recorded refusal", async () => {
    const created = await fixture.client.sessions.create({ title: "Initial revision" });
    const sessionId = asSessionId(created.card.session.id);
    const edited = await fixture.client.sessions.update({
      sessionId,
      version: created.card.session.version,
      title: "Latest revision",
    });
    const loss = faultUnaryResponse("sessions.update", "afterCommit");
    const client = fixture.createRuntimeClient(loss.fetch);
    try {
      const original = client.sessions.update({
        sessionId,
        version: created.card.session.version,
        title: "Stale edit",
      });
      await expect(original).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(loss.attempts()).toBe(1);
      await expect(original.retry()).rejects.toMatchObject({
        name: "RpcError",
        data: { type: "version_conflict" },
        recordedOutcome: true,
      });
      expect(loss.attempts()).toBe(2);
      expect((await fixture.client.sessions.get(sessionId)).card.session).toEqual(edited);
    } finally {
      await client.close();
    }
  });
});

describe.skipIf(process.platform !== "darwin")("Runtime replay after capability loss", () => {
  const fixture = useRuntimeFixture("capability-replay", { packages: ["providers"] });

  const restartRuntime = async (isolationUnavailable: boolean) => {
    await fixture.stopRuntimeProcess();
    await fixture.startRuntimeProcess({ isolationUnavailable });
  };

  it("recovers the committed isolation setting after Runtime loses isolation", async () => {
    expect(fixture.negotiated.features.isolation?.enabled).toBe(true);
    const created = await fixture.client.sessions.create({ title: "Before capability loss" });
    const sessionId = asSessionId(created.card.session.id);
    const params = {
      sessionId,
      version: created.card.session.version,
      title: "Committed before capability loss",
      isolated: true,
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
    expect(committed.card.session.version).not.toBe(created.card.session.version);
    expect(committed.card.session).toMatchObject({
      title: params.title,
      version: expect.any(String),
    });

    await restartRuntime(true);
    expect(fixture.negotiated.features.isolation?.enabled).toBe(false);
    const restricted = openClient();
    try {
      const replay = retryOriginal(restricted);
      expect(replay.idempotencyKey).toBe(original.idempotencyKey);
      await expect(replay).resolves.toEqual(committed.card.session);
      expect(mutationStorage.size).toBe(0);
    } finally {
      await restricted.close();
    }
  }, 30_000);
});
