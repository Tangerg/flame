import { parseMcpImport } from "../../../../../plugins/mcp/component/import";
import {
  candidate as mcpCandidate,
  directoryTarget,
  serverKey,
  serverSettings,
} from "../../../../../plugins/mcp/component/model";
import { IMPORT, MCPSettings, editorKey } from "../../../../../plugins/mcp/component/settings";
import { CLEAR, MCPServerEdit } from "../../../../../plugins/mcp/component/draft";
import { createServer as createHttpServer } from "node:http";
import { describe, expect, it } from "vitest";
import { RpcError, asSessionId, type FlameClient } from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { liveMCPToolName } from "./fakeProvider";
import {
  collectRunEvents,
  deleteUserMCPServers,
  nextUserMCPChange,
  readMCPDirectoryTarget,
  originalOpeningEvents,
  waitForUserMCPConnection,
  watchRuntimeEvents,
  within,
} from "./observation";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";

function settingsContext(runtime: FlameClient, signal: AbortSignal) {
  return {
    runtime,
    component: { installationId: "mcp", digest: "settings-test", componentId: "mcp" },
    signal,
    track<P extends Promise<unknown>>(operation: (signal: AbortSignal) => P): P {
      signal.throwIfAborted();
      return operation(signal);
    },
  };
}

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: MCP", () => {
  const fixture = useRuntimeFixture("mcp", { packages: ["mcp", "providers"] });

  it("keeps MCP edits and delete confirmations bound to the observed configuration", async () => {
    const name = "http-e2e-stale-configuration";
    const original = {
      name,
      enabled: false,
      description: "Original MCP configuration",
      connection: { type: "stdio", command: "runtime-http-e2e-mcp" },
      handshakeSeconds: 7,
    } as const;
    const client = fixture.client;
    const other = fixture.createSharedClient();
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const readServer = async () => {
      const { items } = await client.mcp.list();
      const server = items.find(({ id }) => id.origin.type === "user" && id.name === name);
      if (!server) throw new Error(`Missing MCP server ${name}`);
      return serverSettings(server);
    };
    try {
      await client.mcp.create(original);
      const selected = await readServer();
      const target = directoryTarget(selected);
      if (!target) throw new Error(`Missing directory revision for MCP server ${name}`);
      const key = editorKey(selected.id);
      const staleDraft = MCPServerEdit.of(selected).with("description", "Earlier MCP edit");
      settings.edit(context, key, staleDraft);

      const latestDescription = "MCP configuration saved by another client";
      await other.mcp.update({ ...target, description: latestDescription });
      await expect(client.mcp.update({ ...target, enabled: true })).rejects.toMatchObject({
        data: { type: "version_conflict" },
      });
      await expect(settings.save(context, staleDraft)).resolves.toBe(false);
      expect(settings.getSnapshot().drafts.get(key)).toBe(staleDraft);
      expect(settings.getSnapshot().feedback.get(key)).toMatchObject({
        kind: "error",
        error: { data: { type: "version_conflict" } },
      });
      await expect(readServer()).resolves.toMatchObject({
        description: latestDescription,
        enabled: false,
        handshakeSeconds: 7,
      });

      settings.discardDraft(context, key);
      expect(settings.getSnapshot().drafts.has(key)).toBe(false);
      const savedDescription = "Edit after reopening";
      const refreshedDraft = MCPServerEdit.of(await readServer())
        .with("description", savedDescription)
        .with("timeoutSec", "");
      await expect(settings.save(context, refreshedDraft)).resolves.toBe(true);
      await expect(readServer()).resolves.toMatchObject({
        description: savedDescription,
        handshakeSeconds: 0,
      });

      const confirmedDelete = await readMCPDirectoryTarget(client, name);
      await other.mcp.delete(confirmedDelete);
      await other.mcp.create({ ...original, description: savedDescription });
      const replacement = await readMCPDirectoryTarget(other, name);
      expect(replacement.server).toEqual(confirmedDelete.server);
      expect(replacement.expectedRevision).not.toBe(confirmedDelete.expectedRevision);
      await expect(settings.remove(context, confirmedDelete)).resolves.toBe(false);
      expect(settings.getSnapshot().feedback.get(key)).toMatchObject({
        kind: "error",
        error: { data: { type: "version_conflict" } },
      });
      await expect(readMCPDirectoryTarget(client, name)).resolves.toEqual(replacement);
    } finally {
      lifetime.abort();
      try {
        await deleteUserMCPServers(other, name);
      } finally {
        await other.close();
      }
    }
  }, 30_000);

  it("keeps argument boundaries and changes saved environment values explicitly", async () => {
    const name = "http-e2e-configuration-rows";
    const client = fixture.client;
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const readServer = async () => {
      const { items } = await client.mcp.list();
      const server = items.find(({ id }) => id.origin.type === "user" && id.name === name);
      if (!server) throw new Error(`Missing MCP server ${name}`);
      return serverSettings(server);
    };

    try {
      await client.mcp.create({
        name,
        enabled: false,
        handshakeSeconds: 0,
        connection: {
          type: "stdio",
          command: "runtime-http-e2e-mcp",
          args: ["first value"],
          env: { type: "set", value: { OLD_NAME: "saved value" } },
        },
      });

      const descriptionOnly = MCPServerEdit.of(await readServer()).with("description", "Updated");
      await expect(settings.save(context, descriptionOnly)).resolves.toBe(true);
      expect(Object.keys((await readServer()).envMasked ?? {})).toEqual(["OLD_NAME"]);

      const argv = ["with spaces", "", "--flag"];
      const changed = MCPServerEdit.of(await readServer()).with(
        "args",
        argv.map((value, id) => ({ id, value })),
      );
      expect(changed.isValid).toBe(false);
      const replacement = changed.with("environment", {
        disposition: "replace",
        value: [{ id: 0, name: "NEW_NAME", value: "new value" }],
      });
      await expect(settings.save(context, replacement)).resolves.toBe(true);
      const saved = await readServer();
      expect(saved.args).toEqual(argv);
      expect(Object.keys(saved.envMasked ?? {})).toEqual(["NEW_NAME"]);

      const cleared = MCPServerEdit.of(saved).with("environment", CLEAR);
      await expect(settings.save(context, cleared)).resolves.toBe(true);
      expect(Object.keys((await readServer()).envMasked ?? {})).toEqual([]);
    } finally {
      lifetime.abort();
      await deleteUserMCPServers(client, name);
    }
  }, 30_000);

  it("reconciles disabled MCP configuration through mcp.changed", async () => {
    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["mcp.changed"],
    });
    const server = "http-e2e-disabled";
    const serverId = { origin: { type: "user" as const }, name: server };

    await expect(
      fixture.client.mcp.create({
        connection: { type: "stdio", command: "runtime-http-e2e-mcp" },
        description: "Disabled MCP E2E fixture",
        enabled: false,
        handshakeSeconds: 0,
        name: server,
      }),
    ).resolves.toBeUndefined();
    await expect(nextUserMCPChange(runtimeEvents, server)).resolves.toMatchObject({
      servers: expect.arrayContaining([serverId]),
    });
    expect(
      (await fixture.client.mcp.list()).items.filter((entry) => entry.id.origin.type === "user"),
    ).toEqual([expect.objectContaining({ id: serverId, status: { type: "disabled" } })]);

    const updated = fixture.client.mcp.update({
      ...(await readMCPDirectoryTarget(fixture.client, server)),
      description: "Updated disabled MCP E2E fixture",
    });
    await expect(updated).resolves.toBeUndefined();
    await expect(nextUserMCPChange(runtimeEvents, server)).resolves.toMatchObject({
      servers: expect.arrayContaining([serverId]),
    });

    const latestDescription = "Newer disabled MCP E2E fixture";
    await fixture.client.mcp.update({
      ...(await readMCPDirectoryTarget(fixture.client, server)),
      description: latestDescription,
    });
    await expect(nextUserMCPChange(runtimeEvents, server)).resolves.toMatchObject({
      servers: expect.arrayContaining([serverId]),
    });
    await expect(updated.retry()).resolves.toBeUndefined();
    expect(
      (await fixture.client.mcp.list()).items.find((entry) => entry.id.name === server),
    ).toMatchObject({ id: serverId, description: latestDescription, status: { type: "disabled" } });

    await fixture.client.mcp.delete(await readMCPDirectoryTarget(fixture.client, server));
    await expect(nextUserMCPChange(runtimeEvents, server)).resolves.toMatchObject({
      servers: expect.arrayContaining([serverId]),
    });
    expect(
      (await fixture.client.mcp.list()).items.filter((entry) => entry.id.origin.type === "user"),
    ).toEqual([]);
  }, 30_000);

  it("reads the latest MCP directory even when opening live updates fails", async () => {
    const name = "http-e2e-during-subscription";
    const opening = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (input, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "runtime.watch") {
        opening.resolve();
        await release.promise;
        throw new Error("lost the event stream while opening");
      }
      return fetch(input, init);
    });
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const settled = Promise.withResolvers<void>();
    const unsubscribe = settings.subscribe(() => {
      const { servers, observationFailure } = settings.getSnapshot();
      if (observationFailure && servers.phase !== "loading") settled.resolve();
    });
    const stop = settings.observe(context);
    try {
      await within(opening.promise, "opening live MCP updates");
      await fixture.client.mcp.create({
        name,
        enabled: false,
        connection: { type: "stdio", command: "runtime-http-e2e-mcp" },
        handshakeSeconds: 0,
      });
      release.resolve();
      await within(settled.promise, "the directory snapshot and observation failure");
      const { servers, observationFailure } = settings.getSnapshot();
      expect(observationFailure).toBeDefined();
      expect(servers.phase).toBe("ready");
      expect(servers.data?.find((entry) => entry.id.name === name)).toMatchObject({
        enabled: false,
      });
    } finally {
      release.resolve();
      stop();
      unsubscribe();
      lifetime.abort();
      await client.close();
      await deleteUserMCPServers(fixture.client, name);
    }
  });

  it("handshakes imported MCP servers and reads authorization from the owner", async () => {
    const requests: string[] = [];
    const authorization: (string | undefined)[] = [];
    const headers: (string | string[] | undefined)[] = [];
    let handshake: Promise<void> | undefined;
    const remote = createHttpServer(async (request, response) => {
      if (request.method !== "POST") {
        response.writeHead(405).end();
        return;
      }
      const chunks: Buffer[] = [];
      for await (const chunk of request) chunks.push(Buffer.from(chunk));
      const message = JSON.parse(Buffer.concat(chunks).toString()) as {
        method: string;
        id?: string | number;
        params: { protocolVersion: string };
      };
      requests.push(message.method);
      authorization.push(request.headers.authorization);
      headers.push(request.headers["x-import"]);
      if (message.id === undefined) {
        response.writeHead(202).end();
        return;
      }
      if (message.method !== "initialize" && message.method !== "tools/list") {
        response.writeHead(400).end();
        return;
      }
      if (message.method === "initialize" && handshake) await handshake;
      const result =
        message.method === "initialize"
          ? {
              protocolVersion: message.params.protocolVersion,
              capabilities: { tools: {} },
              serverInfo: { name: "import-fixture", version: "1" },
            }
          : { tools: [] };
      response.writeHead(200, { "Content-Type": "application/json" });
      response.end(JSON.stringify({ jsonrpc: "2.0", id: message.id, result }));
    });
    await new Promise<void>((resolve) => remote.listen(0, "127.0.0.1", resolve));
    const address = remote.address();
    if (address === null || typeof address === "string") throw new Error("missing fixture address");
    try {
      const imported = parseMcpImport(
        JSON.stringify({
          mcpServers: {
            "import-stdio": {
              type: "stdio",
              command: process.execPath,
              args: [fixture.mcpFixturePath],
            },
            "import-http": {
              type: "streamableHttp",
              url: `http://127.0.0.1:${address.port}/mcp`,
              headers: { AuThOrIzAtIoN: "Bearer import-fixture", "X-Import": "exact" },
            },
          },
        }),
      );
      for (const input of imported) {
        await expect(fixture.client!.mcp.test(mcpCandidate(input))).resolves.toEqual({
          outcome: "reachable",
        });
      }
      expect(requests).toContain("initialize");
      expect(requests).toContain("tools/list");
      expect(new Set(authorization)).toEqual(new Set(["Bearer import-fixture"]));
      expect(new Set(headers)).toEqual(new Set(["exact"]));

      const withStaticAuth = imported
        .map(mcpCandidate)
        .find((input) => input.name === "import-http");
      if (!withStaticAuth) throw new Error("missing imported Streamable HTTP server");
      const staticServer = { origin: { type: "user" as const }, name: withStaticAuth.name };
      await fixture.client.mcp.create(withStaticAuth);
      const staticStatus = async () =>
        (await fixture.client.mcp.list()).items.find(
          (entry) => entry.id.name === staticServer.name,
        );
      await expect.poll(staticStatus).toMatchObject({ status: { type: "connected" } });
      await expect(fixture.client.mcp.authorizationAttempts.create(staticServer)).rejects.toSatisfy(
        (error: unknown) => error instanceof RpcError && error.data.type === "invalid_params",
      );
      await expect(staticStatus()).resolves.toMatchObject({ status: { type: "connected" } });

      const serverId = { origin: { type: "user" as const }, name: "http-e2e-authorization" };
      await fixture.client.mcp.create({
        name: serverId.name,
        enabled: true,
        connection: { type: "streamableHttp", url: `http://127.0.0.1:${address.port}/mcp` },
        handshakeSeconds: 0,
      });
      const changes = await watchRuntimeEvents(fixture.client, { topics: ["mcp.changed"] });
      const start = fixture.client.mcp.authorizationAttempts.create(serverId);
      const reference = await start;
      expect(reference).toEqual({ attemptId: expect.any(String) });
      const read = () => fixture.client.mcp.authorizationAttempts.get(reference.attemptId);
      let settled = await read();
      while (settled.status.type === "pending") {
        await nextUserMCPChange(changes.events, serverId.name);
        settled = await read();
      }
      expect(settled).toMatchObject({
        id: reference.attemptId,
        server: serverId,
        status: { type: "succeeded" },
      });
      await changes.close();
      await expect(start.retry()).resolves.toEqual(reference);
      await expect(read()).resolves.toEqual(settled);

      const release = Promise.withResolvers<void>();
      handshake = release.promise;
      const lifetime = new AbortController();
      let loseStatus = false;
      const client = fixture.createRuntimeClient(async (input, init) => {
        const response = await fetch(input, init);
        if (
          loseStatus &&
          new Headers(init?.headers).get(HTTP_HEADERS.method) === "mcp.authorization"
        ) {
          await response.body?.cancel();
          throw new Error("lost authorization status reply");
        }
        return response;
      });
      const context = settingsContext(client, lifetime.signal);
      const settings = new MCPSettings({ ...context, runtimeIdentity: client });
      const pending = Promise.withResolvers<void>();
      const failedRead = Promise.withResolvers<void>();
      const succeeded = Promise.withResolvers<void>();
      const unsubscribe = settings.subscribe(() => {
        const observation = settings.getSnapshot().authorizations.get(serverKey(serverId));
        if (observation?.read.phase === "failed") failedRead.resolve();
        if (observation?.read.data?.status.type === "pending") pending.resolve();
        if (observation?.read.data?.status.type === "succeeded") succeeded.resolve();
      });
      const stop = settings.observe(context);
      try {
        await settings.authorize(context, serverId);
        await within(pending.promise, "settings observed the pending authorization");
        loseStatus = true;
        settings.refresh(context);
        await within(failedRead.promise, "settings reported the lost status reply");
        loseStatus = false;
        release.resolve();
        await within(succeeded.promise, "settings observed the committed authorization");
      } finally {
        release.resolve();
        lifetime.abort();
        stop();
        unsubscribe();
        await client.close();
      }
    } finally {
      remote.closeAllConnections();
      await new Promise<void>((resolve, reject) =>
        remote.close((error) => (error ? reject(error) : resolve())),
      );
    }
  }, 30_000);

  it.each([
    {
      title: "drops a discarded Add probe result",
      discard: true,
    },
    {
      title: "cancels Add probe after URL edit",
      discard: false,
    },
  ])(
    "$title",
    async ({ discard }) => {
      const received = Promise.withResolvers<void>();
      const release = Promise.withResolvers<void>();
      const remote = createHttpServer(async (request, response) => {
        if (request.method !== "POST") {
          response.writeHead(405).end();
          return;
        }
        const chunks: Buffer[] = [];
        for await (const chunk of request) chunks.push(Buffer.from(chunk));
        const message = JSON.parse(Buffer.concat(chunks).toString()) as {
          method: string;
          id?: string | number;
          params: { protocolVersion: string };
        };
        if (message.id === undefined) {
          response.writeHead(202).end();
          return;
        }
        if (message.method !== "initialize" && message.method !== "tools/list") {
          response.writeHead(400).end();
          return;
        }
        if (message.method === "initialize" && request.url === "/slow") {
          received.resolve();
          await release.promise;
          if (response.destroyed) return;
        }
        const result =
          message.method === "initialize"
            ? {
                protocolVersion: message.params.protocolVersion,
                capabilities: { tools: {} },
                serverInfo: { name: "draft-probe-fixture", version: "1" },
              }
            : { tools: [] };
        response.writeHead(200, { "Content-Type": "application/json" });
        response.end(JSON.stringify({ jsonrpc: "2.0", id: message.id, result }));
      });

      const lifetime = new AbortController();
      let probe: Promise<void> | undefined;
      await new Promise<void>((resolve) => remote.listen(0, "127.0.0.1", resolve));
      try {
        const address = remote.address();
        if (address === null || typeof address === "string")
          throw new Error("missing fixture address");
        const client = fixture.client;
        const context = settingsContext(client, lifetime.signal);
        const settings = new MCPSettings({ ...context, runtimeIdentity: client });
        const key = editorKey();
        const baseUrl = `http://127.0.0.1:${address.port}`;
        const draft = MCPServerEdit.of()
          .with("name", "http-e2e-draft-probe")
          .with("transport", "streamableHttp")
          .with("url", `${baseUrl}/slow`);
        settings.edit(context, key, draft);
        probe = settings.test(context, key, draft);
        await within(received.promise, "the MCP Add draft handshake request");
        expect(settings.getSnapshot().probing.has(key)).toBe(true);

        const nextDraft = discard
          ? draft.with("description", "A fresh MCP Add draft")
          : draft.with("url", `${baseUrl}/mcp`);
        if (discard) {
          settings.discardDraft(context, key);
          release.resolve();
          await within(probe, "the discarded MCP Add draft probe");
        } else {
          settings.edit(context, key, nextDraft);
          await within(probe, "the replaced MCP Add draft probe before its server responds");
        }
        const { drafts, probing, feedback } = settings.getSnapshot();
        expect(probing.has(key)).toBe(false);
        expect(feedback.get(key)).toBeUndefined();
        if (discard) {
          expect(drafts.has(key)).toBe(false);
          settings.edit(context, key, nextDraft);
        } else {
          expect(drafts.get(key)).toBe(nextDraft);
        }

        probe = settings.test(context, key, nextDraft);
        await within(probe, "the fresh MCP Add draft probe");
        expect(settings.getSnapshot().feedback.get(key)).toEqual({
          kind: "tested",
          outcome: "reachable",
        });
      } finally {
        release.resolve();
        lifetime.abort();
        remote.closeAllConnections();
        await Promise.all([
          probe,
          new Promise<void>((resolve, reject) =>
            remote.close((error) => (error ? reject(error) : resolve())),
          ),
        ]);
      }
    },
    30_000,
  );

  it("probes, connects, lists and reconnects a real stdio MCP server", async () => {
    const server = "http-e2e-stdio";
    const serverId = { origin: { type: "user" as const }, name: server };
    const candidate = {
      connection: {
        type: "stdio" as const,
        command: process.execPath,
        args: [fixture.mcpFixturePath],
      },
      description: "Live MCP E2E fixture",
      enabled: true,
      handshakeSeconds: 0,
      name: server,
    };

    await expect(fixture.client.mcp.test(candidate)).resolves.toEqual({ outcome: "reachable" });

    const connection = await watchRuntimeEvents(fixture.client, { topics: ["mcp.changed"] });
    await expect(fixture.client.mcp.create(candidate)).resolves.toBeUndefined();

    await expect(
      waitForUserMCPConnection(fixture.client, connection.events, server),
    ).resolves.toMatchObject({
      id: serverId,
      status: { type: "connected", toolCount: 1 },
    });
    await connection.close();

    const pingTools = await fixture.awaitMCPTools(serverId, (tools) =>
      tools.some((tool) => tool.name === "ping"),
    );
    const ping = pingTools.find((tool) => tool.name === "ping")!;
    await fixture.client.rules.put({
      rulesVersion: (await fixture.client.rules.list()).version,
      spec: { tool: ping.identity, scope: "global", subject: { kind: "all" }, decision: "allow" },
    });
    await expect(fixture.client.rules.list()).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({
          tool: ping.identity,
          scope: "global",
          subject: { kind: "all" },
          decision: "allow",
          stale: false,
        }),
      ]),
    });
    await fixture.client.mcp.setToolExposure({ server: serverId, name: "ping", disabled: true });
    await expect(fixture.client.mcp.toolExposure(serverId)).resolves.toEqual({
      server: serverId,
      disabledTools: ["ping"],
    });
    await fixture.client.mcp.setToolExposure({ server: serverId, name: "ping", disabled: false });
    await expect(fixture.client.mcp.toolExposure(serverId)).resolves.toEqual({
      server: serverId,
      disabledTools: [],
    });

    const allTools = await fixture.client.mcp.listTools();
    expect(allTools.items.filter((entry) => entry.server.origin.type === "user")).toMatchObject([
      {
        server: serverId,
        name: "ping",
        description: "Returns pong for Runtime HTTP E2E.",
        inputSchema: { type: "object", properties: {}, additionalProperties: false },
      },
    ]);
    await expect(fixture.client.mcp.listTools(serverId)).resolves.toMatchObject({
      items: [expect.objectContaining({ server: serverId, name: "ping" })],
    });

    const runSession = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP live MCP tool",
    });
    const mcpRun = await fixture.client.runs.start({
      sessionId: asSessionId(runSession.card.session.id),
      input: [{ type: "text", text: "E2E_MCP_TOOL invoke the live ping capability." }],
    });
    const mcpRunEvents = await collectRunEvents(originalOpeningEvents(mcpRun));
    expect(mcpRunEvents).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          event: expect.objectContaining({
            type: "item.completed",
            item: expect.objectContaining({
              type: "toolCall",
              tool: expect.objectContaining({ name: liveMCPToolName }),
            }),
          }),
        }),
      ]),
    );
    await expect(
      fixture.client.items.list({ scope: { type: "run", runId: mcpRun.result.runId } }),
    ).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({
          type: "agentMessage",
          content: [{ type: "text", text: "MCP pong observed." }],
        }),
      ]),
    });

    await expect(fixture.client.mcp.authorizationAttempts.create(serverId)).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.type === "invalid_params",
    );
    await expect(
      fixture.client.mcp.authorizationAttempts.get("mcpauth_ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
    ).rejects.toSatisfy(
      (error: unknown) =>
        error instanceof RpcError && error.data.type === "mcp_authorization_attempt_not_found",
    );

    const reconnection = await watchRuntimeEvents(fixture.client, { topics: ["mcp.changed"] });
    await fixture.client.mcp.reconnect(serverId);
    await waitForUserMCPConnection(fixture.client, reconnection.events, server);
    await reconnection.close();
    await expect(fixture.client.mcp.listTools(serverId)).resolves.toMatchObject({
      items: [expect.objectContaining({ server: serverId, name: "ping" })],
    });

    const deletion = await watchRuntimeEvents(fixture.client, { topics: ["mcp.changed"] });
    await fixture.client.mcp.delete(await readMCPDirectoryTarget(fixture.client, server));
    await expect(nextUserMCPChange(deletion.events, server)).resolves.toMatchObject({
      servers: expect.arrayContaining([serverId]),
    });
    await expect(fixture.client.mcp.listTools(serverId)).resolves.toMatchObject({ items: [] });
  }, 30_000);

  it("keeps the current tool visibility when an older acknowledgement arrives", async () => {
    const server = { origin: { type: "user" as const }, name: "http-e2e-mcp-settings" };
    await fixture.client.mcp.create({
      name: server.name,
      connection: { type: "stdio", command: process.execPath, args: [fixture.mcpFixturePath] },
      enabled: true,
      handshakeSeconds: 0,
    });
    await fixture.awaitMCPTools(server, (tools) => tools.some((tool) => tool.name === "ping"));

    const committed = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "mcp.setExposure") {
        committed.resolve();
        await release.promise;
      }
      return response;
    });
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const visibility = () => settings.getSnapshot().exposure.get(serverKey(server));
    const hiding = settings.setExposure(context, server, "ping", true);
    const observed: string[][] = [];
    const stopObserving = settings.subscribe(() => {
      const view = visibility();
      if (view?.phase === "ready") observed.push(view.data);
    });
    try {
      await within(committed.promise, "tool visibility acknowledgement");
      await expect(fixture.client.mcp.toolExposure(server)).resolves.toMatchObject({
        disabledTools: ["ping"],
      });
      await fixture.client.mcp.setToolExposure({ server, name: "ping", disabled: false });
      settings.readTools(context, server);
      await expect.poll(visibility).toEqual({ phase: "ready", data: [] });

      release.resolve();
      await expect(hiding).resolves.toBe(true);
      expect(observed).not.toContainEqual(["ping"]);
    } finally {
      release.resolve();
      await hiding;
      stopObserving();
      lifetime.abort();
      await client.close();
      await deleteUserMCPServers(fixture.client, server.name);
    }
  }, 30_000);

  it("pauses an MCP import between writes and reconciles only a dispatched command", async () => {
    const first = "import-first-accepted";
    const second = "import-second-retry";
    const firstAccepted = Promise.withResolvers<void>();
    const releaseFirst = Promise.withResolvers<void>();
    const attempts: { name: string; key: string | null }[] = [];
    let loseSecond = true;
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      const headers = new Headers(init?.headers);
      if (headers.get(HTTP_HEADERS.method) !== "mcp.create") return response;
      if (typeof init?.body !== "string") throw new Error("missing MCP create request");
      const { params } = JSON.parse(init.body) as { params: { name: string } };
      const { name } = params;
      attempts.push({ name, key: rpcCommandKey(init?.body) });
      if (name === first) {
        firstAccepted.resolve();
        await releaseFirst.promise;
      }
      if (name === second && loseSecond) {
        await response.body?.cancel();
        throw new Error("lost MCP create acknowledgement");
      }
      return response;
    });
    const lifetime = new AbortController();
    const firstView = new AbortController();
    const context = settingsContext(client, firstView.signal);
    const settings = new MCPSettings({
      component: context.component,
      runtimeIdentity: client,
      signal: lifetime.signal,
    });
    const connection = { type: "stdio", command: process.execPath, args: [fixture.mcpFixturePath] };
    settings.setImportText(
      context,
      JSON.stringify({ mcpServers: { [first]: connection, [second]: connection } }),
    );
    const importing = settings.importServers(context);
    try {
      await within(firstAccepted.promise, "first import acknowledgement");
      firstView.abort();
      releaseFirst.resolve();
      await expect(importing).resolves.toBe(false);
      expect(settings.getSnapshot().importProgress).toEqual({ completed: 1, total: 2 });
      expect(settings.getSnapshot().commands.has(IMPORT)).toBe(false);
      expect(attempts.map(({ name }) => name)).toEqual([first]);

      const reopened = settingsContext(client, lifetime.signal);
      await expect(settings.importServers(reopened)).resolves.toBe(false);
      expect(settings.getSnapshot().commands.get(IMPORT)?.phase).toBe("unknown");
      expect(settings.getSnapshot().importProgress).toEqual({ completed: 1, total: 2 });
      const original = attempts.find(({ name }) => name === second)?.key;
      expect(original).toEqual(expect.any(String));

      loseSecond = false;
      await expect(settings.recover(reopened, IMPORT)).resolves.toBe(true);
      expect(settings.getSnapshot().importProgress).toEqual({ completed: 2, total: 2 });
      expect(attempts.filter(({ name }) => name === first)).toHaveLength(1);
      const resumedKeys = attempts.filter(({ name }) => name === second).map(({ key }) => key);
      expect(new Set(resumedKeys)).toEqual(new Set([original]));
      await expect(settings.importServers(reopened)).resolves.toBe(false);
      const directory = await fixture.client.mcp.list();
      const imported = directory.items
        .filter(({ id }) => id.name === first || id.name === second)
        .map(({ id }) => id.name)
        .sort();
      expect(imported).toEqual([first, second]);
    } finally {
      releaseFirst.resolve();
      await importing;
      lifetime.abort();
      await client.close();
      await deleteUserMCPServers(fixture.client, first, second);
    }
  }, 30_000);

  it("revokes auto-approval without deleting a newer denial", async () => {
    const server = { origin: { type: "user" as const }, name: "http-e2e-mcp-rule" };
    await fixture.client.mcp.create({
      name: server.name,
      connection: { type: "stdio", command: process.execPath, args: [fixture.mcpFixturePath] },
      enabled: true,
      handshakeSeconds: 0,
    });
    await fixture.awaitMCPTools(server, (tools) => tools.some((tool) => tool.name === "ping"));
    const tool = (await fixture.client.mcp.listTools(server)).items.find(
      (tool) => tool.name === "ping",
    )!;
    const setRule = async (decision: "allow" | "deny", ruleId?: string) =>
      fixture.client.rules.put({
        ruleId,
        rulesVersion: (await fixture.client.rules.list()).version,
        spec: { tool: tool.identity, scope: "global", subject: { kind: "all" }, decision },
      });
    await setRule("allow");
    const requested = Promise.withResolvers<void>();
    const dispatch = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (input, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "rules.remove") {
        requested.resolve();
        await dispatch.promise;
      }
      return fetch(input, init);
    });
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const readAllow = async () => {
      settings.readTools(context, server);
      settings.readRules(context);
      await expect.poll(() => settings.autoApproveRule(server, "ping")?.decision).toBe("allow");
      await expect.poll(() => settings.getSnapshot().rules.phase).toBe("ready");
      const observed = settings.autoApproveRule(server, "ping");
      if (!observed) throw new Error("auto-approval rule was not visible");
      return observed.id;
    };
    const readRule = async (id: string) =>
      (await fixture.client.rules.list()).items.find((rule) => rule.id === id);
    let revoking: Promise<boolean> | undefined;
    try {
      const id = await readAllow();
      revoking = settings.setAutoApprove(context, server, "ping", false);
      await within(requested.promise, "auto-approval revocation request");
      await setRule("deny", id);
      await expect(readRule(id)).resolves.toMatchObject({ decision: "deny" });
      dispatch.resolve();
      await expect(revoking).resolves.toBe(false);
      await expect(readRule(id)).resolves.toMatchObject({ decision: "deny" });

      await setRule("allow", id);
      expect(await readAllow()).toBe(id);
      await expect(settings.setAutoApprove(context, server, "ping", false)).resolves.toBe(true);
      await expect(readRule(id)).resolves.toBeUndefined();
    } finally {
      dispatch.resolve();
      await revoking;
      lifetime.abort();
      await client.close();
      await deleteUserMCPServers(fixture.client, server.name);
    }
  }, 30_000);
});
