import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { parseMcpImport } from "../../../../../plugins/mcp/component/import";
import { directoryTarget } from "../../../../../plugins/mcp/component/model";
import { IMPORT, MCPSettings, editorKey } from "../../../../../plugins/mcp/component/settings";
import { MCPServerEdit } from "../../../../../plugins/mcp/component/draft";
import { createServer as createHttpServer, type IncomingMessage } from "node:http";
import { describe, expect, it } from "vitest";
import { RpcError, asSessionId, type FlameClient } from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";

import {
  awaitRun,
  deleteUserMCPServers,
  nextUserMCPChange,
  nextInvalidation,
  onlyApproval,
  response,
  sessionKey,
  waitingSet,
  catalogBeforeSessionChange,
  readMCPServerTarget,
  waitForUserMCPConnection,
  watchCatalog,
  within,
  runKey,
} from "./observation";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";

function settingsContext(runtime: FlameClient, signal: AbortSignal) {
  return {
    runtimeIdentity: runtime,
    runtime,
    component: { installationId: "mcp", release: "settings-test", componentId: "mcp" },
    signal,
    track<P extends Promise<unknown>>(operation: (signal: AbortSignal) => P): P {
      signal.throwIfAborted();
      return operation(signal);
    },
  };
}

/** An MCP server without tools. Each message is admitted before it is answered. */
async function serveMCP(admit: (request: IncomingMessage, method: string) => Promise<void> | void) {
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
    await admit(request, message.method);
    if (response.destroyed) return;
    if (message.id === undefined) {
      response.writeHead(202).end();
      return;
    }
    if (message.method !== "initialize" && message.method !== "tools/list") {
      response.writeHead(400).end();
      return;
    }
    const result =
      message.method === "initialize"
        ? {
            protocolVersion: message.params.protocolVersion,
            capabilities: { tools: {} },
            serverInfo: { name: "remote-fixture", version: "1" },
          }
        : { tools: [] };
    response.writeHead(200, { "Content-Type": "application/json" });
    response.end(JSON.stringify({ jsonrpc: "2.0", id: message.id, result }));
  });
  await new Promise<void>((resolve) => remote.listen(0, "127.0.0.1", resolve));
  const address = remote.address();
  if (address === null || typeof address === "string") throw new Error("missing fixture address");
  return {
    url: `http://127.0.0.1:${address.port}`,
    async close() {
      remote.closeAllConnections();
      await new Promise<void>((resolve, reject) =>
        remote.close((error) => (error ? reject(error) : resolve())),
      );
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
      connection: await fixture.stdio(),
      handshakeMs: 7350,
    } as const;
    const client = fixture.client;
    const other = fixture.createRuntimeClient();
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const readServer = async () => {
      const { items } = await client.mcp.servers();
      const server = items.find((entry) => entry.origin === "user" && entry.name === name);
      if (!server) throw new Error(`Missing MCP server ${name}`);
      return server;
    };
    try {
      await client.mcp.create(original);
      const selected = await readServer();
      const target = directoryTarget(selected);
      const key = editorKey(selected.id);
      const savedDescription = "Edit that met another one";
      const edit = MCPServerEdit.of(selected).with({ description: savedDescription });
      settings.edit(context, key, edit);

      await other.mcp.update({ ...target, handshakeMs: 30000 });
      await expect(client.mcp.update({ ...target, enabled: true })).rejects.toMatchObject({
        data: { code: "version_conflict" },
      });
      await expect(settings.save(context, edit)).resolves.toBe(false);
      expect(settings.getSnapshot().feedback.get(key)).toMatchObject({
        kind: "error",
        error: { data: { code: "version_conflict" } },
      });
      await expect(readServer()).resolves.toMatchObject({
        description: original.description,
        enabled: false,
        handshakeMs: 30000,
      });

      // The refused edit goes on from what the other client saved.
      const current = () => settings.getSnapshot().drafts.get(key)!;
      await expect.poll(() => current().original?.version).not.toBe(selected.version);
      await expect(settings.save(context, current())).resolves.toBe(true);
      await expect(readServer()).resolves.toMatchObject({
        description: savedDescription,
        handshakeMs: 30000,
      });

      const confirmedDelete = await readMCPServerTarget(client, name);
      await other.mcp.delete(confirmedDelete);
      await other.mcp.create({ ...original, description: savedDescription });
      const replacement = await readMCPServerTarget(other, name);
      expect(replacement.serverId).toEqual(confirmedDelete.serverId);
      expect(replacement.version).not.toBe(confirmedDelete.version);
      await expect(settings.remove(context, confirmedDelete)).resolves.toBe(false);
      expect(settings.getSnapshot().feedback.get(key)).toMatchObject({
        kind: "error",
        error: { data: { code: "version_conflict" } },
      });
      await expect(readMCPServerTarget(client, name)).resolves.toEqual(replacement);
    } finally {
      lifetime.abort();
      try {
        await deleteUserMCPServers(other, name);
      } finally {
        await other.close();
      }
    }
  }, 30_000);

  it("binds MCP launch permissions and secrets to the exact destination", async () => {
    const { client } = fixture;
    const connection = await fixture.stdio();
    const draft = { name: "destination-guard", enabled: false, handshakeMs: 8001 };
    await expect(
      client.mcp.create({
        ...draft,
        connection: { ...connection, executable: { ...connection.executable, version: "changed" } },
      }),
    ).rejects.toMatchObject({ data: { code: "launch_forbidden" } });
    const headers = { "X-Example": { op: "set", value: "header-only" } } as const;
    const endpoint = { transport: "http", url: "https://example.invalid/mcp" } as const;
    await expect(
      client.mcp.create({
        ...draft,
        connection: {
          ...endpoint,
          headers: { ...headers, "x-example": { op: "set", value: "second" } },
        },
      }),
    ).rejects.toMatchObject({ data: { code: "secret_invalid" } });
    const created = await client.mcp.create({ ...draft, connection: { ...endpoint, headers } });
    try {
      const changed = { transport: "http", url: "https://example.invalid/other" } as const;
      const target = directoryTarget(created);
      await expect(client.mcp.update({ ...target, connection: changed })).rejects.toMatchObject({
        data: { code: "secret_invalid" },
      });
      await expect(client.mcp.update({ ...target, connection })).rejects.toMatchObject({
        data: { code: "secret_invalid" },
      });
      await expect(client.mcp.servers({ serverId: created.id })).resolves.toEqual({
        items: [created],
      });
      const saved = await client.mcp.update({
        ...target,
        connection: { ...changed, headers: { "x-example": { op: "clear" } } },
      });
      expect(saved.connection).toMatchObject(changed);
      expect(saved.connection).not.toHaveProperty("headers");
      expect(JSON.stringify(created)).not.toContain("header-only");
    } finally {
      await deleteUserMCPServers(client, draft.name);
    }
  });

  it("keeps every stored header that an edit leaves alone", async () => {
    const name = "http-e2e-stored-headers";
    const received: IncomingMessage["headers"][] = [];
    const remote = await serveMCP((request) => void received.push(request.headers));
    const { client } = fixture;
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const sent = async () => {
      received.length = 0;
      const target = await readMCPServerTarget(client, name);
      await expect(client.mcp.test(target)).resolves.toMatchObject({ state: "reachable" });
      const {
        authorization,
        "x-first": first,
        "x-second": second,
        "x-third": third,
      } = received[0]!;
      return { authorization, first, second, third };
    };
    try {
      const connection = { transport: "http", url: `${remote.url}/mcp` } as const;
      const created = await client.mcp.create({
        name,
        enabled: false,
        handshakeMs: 30000,
        connection: {
          ...connection,
          authorization: { op: "set", value: "Bearer stored" },
          headers: { "X-First": { op: "set", value: "1" }, "X-Second": { op: "set", value: "2" } },
        },
      });
      const key = editorKey(created.id);
      const opened = MCPServerEdit.of(created);
      const edit = opened.with({
        headers: opened.fields.headers.map((row) =>
          row.name === "x-second" ? { ...row, value: "changed" } : row,
        ),
      });
      settings.edit(context, key, edit);
      await client.mcp.update({
        ...directoryTarget(created),
        connection: { ...connection, headers: { "x-third": { op: "set", value: "3" } } },
      });
      await expect(settings.save(context, edit)).resolves.toBe(false);
      const current = () => settings.getSnapshot().drafts.get(key)!;
      await expect.poll(() => current().original?.version).not.toBe(created.version);
      await expect(settings.save(context, current())).resolves.toBe(true);
      await expect(sent()).resolves.toEqual({
        authorization: "Bearer stored",
        first: "1",
        second: "changed",
        third: "3",
      });

      const saved = (await client.mcp.servers({ serverId: created.id })).items[0]!;
      const reopened = MCPServerEdit.of(saved);
      const removal = reopened.with({
        authorization: "",
        headers: reopened.fields.headers.filter((row) => row.name !== "x-first"),
      });
      await expect(settings.save(context, removal)).resolves.toBe(true);
      await expect(sent()).resolves.toEqual({ second: "changed", third: "3" });
    } finally {
      lifetime.abort();
      await remote.close();
      await deleteUserMCPServers(client, name);
    }
  }, 30_000);

  it("keeps argument boundaries and changes saved environment values explicitly", async () => {
    const name = "http-e2e-configuration-rows";
    const client = fixture.client;
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const readServer = async () => {
      const { items } = await client.mcp.servers();
      const server = items.find((entry) => entry.origin === "user" && entry.name === name);
      if (!server) throw new Error(`Missing MCP server ${name}`);
      return server;
    };

    try {
      await client.mcp.create({
        name,
        enabled: false,
        handshakeMs: 30000,
        connection: {
          ...(await fixture.stdio(["first value"])),
          env: { OLD_NAME: { op: "set", value: "saved value" } },
        },
      });

      const descriptionOnly = MCPServerEdit.of(await readServer()).with({
        description: "Updated",
      });
      await expect(settings.save(context, descriptionOnly)).resolves.toBe(true);
      expect((await readServer()).connection).toMatchObject({
        env: { OLD_NAME: { configured: true } },
      });

      const evidence = join(fixture.root, "launch-arguments.json");
      const values = ["with spaces", "", "  ", "--flag"];
      const argv = [fixture.mcpFixturePath, `--record-launch=${evidence}`, ...values];
      const args = argv.map((value, id) => ({ id, value }));
      const changed = MCPServerEdit.of(await readServer()).with({ args });
      expect(changed.isValid).toBe(false);
      const replacement = changed.with({
        environment: [
          { id: 0, name: "NEW_NAME", value: "new value" },
          { id: 1, name: "EMPTY_NAME", value: "" },
          { id: 2, name: "SPACE_NAME", value: "  " },
        ],
      });
      await expect(settings.save(context, replacement)).resolves.toBe(true);
      const saved = await readServer();
      if (saved.connection.transport !== "stdio") throw new Error("lost stdio transport");
      expect(saved.connection.args).toBeUndefined();
      expect(JSON.stringify(saved)).not.toContain("with spaces");
      expect(JSON.stringify(saved)).not.toContain("new value");
      expect(Object.keys(saved.connection.env ?? {}).sort()).toEqual([
        "EMPTY_NAME",
        "NEW_NAME",
        "SPACE_NAME",
      ]);
      await expect(client.mcp.test(directoryTarget(saved))).resolves.toMatchObject({
        state: "reachable",
      });
      expect(JSON.parse(await readFile(evidence, "utf8"))).toEqual({
        args: values,
        value: "new value",
        empty: "",
        space: "  ",
      });

      const clearing = MCPServerEdit.of(saved).with({ environment: [] });
      expect(clearing.isValid).toBe(false);
      await expect(settings.save(context, clearing.with({ args }))).resolves.toBe(true);
      const updated = await readServer();
      expect(updated.connection).not.toHaveProperty("env");
      await expect(client.mcp.test(directoryTarget(updated))).resolves.toMatchObject({
        state: "reachable",
      });
      expect(JSON.parse(await readFile(evidence, "utf8"))).toEqual({ args: values });
    } finally {
      lifetime.abort();
      await deleteUserMCPServers(client, name);
    }
  }, 30_000);

  it("reconciles disabled MCP configuration through the mcp topic", async () => {
    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "mcp" }],
    });
    const server = "http-e2e-disabled";

    const { id: serverId } = await fixture.client.mcp.create({
      connection: await fixture.stdio(),
      description: "Disabled MCP E2E fixture",
      enabled: false,
      handshakeMs: 30000,
      name: server,
    });
    await expect(nextUserMCPChange(runtimeEvents, serverId)).resolves.toMatchObject({
      ref: { type: "Server", id: serverId },
    });
    expect(
      (await fixture.client.mcp.servers()).items.filter((entry) => entry.origin === "user"),
    ).toEqual([expect.objectContaining({ id: serverId, state: "disabled" })]);

    const updated = fixture.client.mcp.update({
      ...(await readMCPServerTarget(fixture.client, server)),
      description: "Updated disabled MCP E2E fixture",
    });
    const original = await updated;
    expect(original).toMatchObject({
      id: serverId,
      description: "Updated disabled MCP E2E fixture",
    });
    await expect(nextUserMCPChange(runtimeEvents, serverId)).resolves.toMatchObject({
      ref: { type: "Server", id: serverId },
    });

    const latestDescription = "Newer disabled MCP E2E fixture";
    await fixture.client.mcp.update({
      ...(await readMCPServerTarget(fixture.client, server)),
      description: latestDescription,
    });
    await expect(nextUserMCPChange(runtimeEvents, serverId)).resolves.toMatchObject({
      ref: { type: "Server", id: serverId },
    });
    await expect(updated.retry()).resolves.toEqual(original);
    expect(
      (await fixture.client.mcp.servers()).items.find((entry) => entry.name === server),
    ).toMatchObject({ id: serverId, description: latestDescription, state: "disabled" });

    await fixture.client.mcp.delete(await readMCPServerTarget(fixture.client, server));
    await expect(nextUserMCPChange(runtimeEvents, serverId)).resolves.toMatchObject({
      ref: { type: "Server", id: serverId },
    });
    expect(
      (await fixture.client.mcp.servers()).items.filter((entry) => entry.origin === "user"),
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
        connection: await fixture.stdio(),
        handshakeMs: 30000,
      });
      release.resolve();
      await within(settled.promise, "the directory snapshot and observation failure");
      const { servers, observationFailure } = settings.getSnapshot();
      expect(observationFailure).toBeDefined();
      expect(servers.phase).toBe("ready");
      expect(servers.data?.find((entry) => entry.name === name)).toMatchObject({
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
    const remote = await serveMCP(async (request, method) => {
      requests.push(method);
      authorization.push(request.headers.authorization);
      headers.push(request.headers["x-import"]);
      if (method === "initialize") await handshake;
    });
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
              type: "http",
              url: `${remote.url}/mcp`,
              headers: { AuThOrIzAtIoN: "Bearer import-fixture", "X-Import": "exact" },
            },
          },
        }),
      );
      const executable = await fixture.program();
      const drafts = imported.map((entry) => entry.draft({ executable }));
      for (const draft of drafts) {
        await expect(fixture.client.mcp.test({ draft })).resolves.toMatchObject({
          state: "reachable",
        });
      }
      expect(requests).toContain("initialize");
      expect(requests).toContain("tools/list");
      expect(new Set(authorization)).toEqual(new Set(["Bearer import-fixture"]));
      expect(new Set(headers)).toEqual(new Set(["exact"]));

      const withStaticAuth = drafts.find((input) => input.name === "import-http");
      if (!withStaticAuth) throw new Error("missing imported Streamable HTTP server");
      const staticServer = await fixture.client.mcp.create(withStaticAuth);
      const staticStatus = async () =>
        (await fixture.client.mcp.servers()).items.find(
          (entry) => entry.name === staticServer.name,
        );
      await expect.poll(staticStatus).toMatchObject({ state: "ready" });
      await expect(fixture.client.mcp.authorize(directoryTarget(staticServer))).rejects.toSatisfy(
        (error: unknown) => error instanceof RpcError && error.data.code === "auth_unsupported",
      );
      await expect(staticStatus()).resolves.toMatchObject({ state: "ready" });

      const server = await fixture.client.mcp.create({
        name: "http-e2e-authorization",
        enabled: true,
        connection: { transport: "http", url: `${remote.url}/mcp` },
        handshakeMs: 30000,
      });
      const serverId = server.id;
      const changes = await watchCatalog(fixture.client, { topics: [{ name: "mcp" }] });
      const start = fixture.client.mcp.authorize(directoryTarget(server));
      const reference = await start;
      expect(reference).toMatchObject({ id: expect.any(String), serverId, state: "pending" });
      expect(reference).not.toHaveProperty("authorizationUrl");
      const read = () => fixture.client.mcp.authorization({ attemptId: reference.id });
      let settled = await read();
      while (!settled.attempt.finishedAt) {
        await nextUserMCPChange(changes.events, serverId);
        settled = await read();
      }
      expect(settled.attempt).toMatchObject({ id: reference.id, serverId, state: "connected" });
      expect(settled).not.toHaveProperty("authorizationUrl");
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
        const observation = settings.getSnapshot().authorizations.get(serverId);
        if (observation?.read.phase === "failed") failedRead.resolve();
        if (observation?.read.data?.attempt.state === "pending") pending.resolve();
        if (observation?.read.data?.attempt.state === "connected") succeeded.resolve();
      });
      const stop = settings.observe(context);
      try {
        await settings.authorize(context, directoryTarget(server));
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
      await remote.close();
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
      const remote = await serveMCP(async (request, method) => {
        if (method !== "initialize" || request.url !== "/slow") return;
        received.resolve();
        await release.promise;
      });
      const lifetime = new AbortController();
      let probe: Promise<void> | undefined;
      try {
        const client = fixture.client;
        const context = settingsContext(client, lifetime.signal);
        const settings = new MCPSettings({ ...context, runtimeIdentity: client });
        const key = editorKey();
        const draft = MCPServerEdit.of().with({
          name: "http-e2e-draft-probe",
          transport: "http",
          url: `${remote.url}/slow`,
        });
        settings.edit(context, key, draft);
        probe = settings.test(context, key, draft);
        await within(received.promise, "the MCP Add draft handshake request");
        expect(settings.getSnapshot().probing.has(key)).toBe(true);

        const nextDraft = discard
          ? draft.with({ description: "A fresh MCP Add draft" })
          : draft.with({ url: `${remote.url}/mcp` });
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
        await Promise.all([probe, remote.close()]);
      }
    },
    30_000,
  );

  it("probes, connects, lists and reconnects a real stdio MCP server", async () => {
    const server = "http-e2e-stdio";
    const candidate = {
      connection: await fixture.stdio([fixture.mcpFixturePath]),
      description: "Live MCP E2E fixture",
      enabled: true,
      handshakeMs: 30000,
      name: server,
    };

    await expect(fixture.client.mcp.test({ draft: candidate })).resolves.toMatchObject({
      state: "reachable",
    });

    const connection = await watchCatalog(fixture.client, { topics: [{ name: "mcp" }] });
    const created = await fixture.client.mcp.create(candidate);
    const serverId = created.id;

    await expect(
      waitForUserMCPConnection(fixture.client, connection.events, serverId),
    ).resolves.toMatchObject({
      id: serverId,
      state: "ready",
      toolCount: 1,
    });
    await connection.close();

    const pingTools = await fixture.awaitMCPTools(serverId, (tools) =>
      tools.some((tool) => tool.name === "ping"),
    );
    const ping = pingTools.find((tool) => tool.name === "ping")!;
    const identity = await fixture.mcpToolID(serverId, ping.name);
    const original = await fixture.client.approval.getMode();
    try {
      await fixture.client.approval.setMode({ mode: "safe", version: original.version });
      const review = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "MCP exact argument approval",
      });
      const run = await fixture.client.runs.start({
        target: await fixture.startTarget(asSessionId(review.card.session.id)),
        input: [{ kind: "text", text: "E2E_MCP_TOOL request an empty ping." }],
      });
      const set = await waitingSet(fixture.client, run);
      const approval = onlyApproval(set);
      expect(approval.options.proposal).toMatchObject({ tool: identity, arguments: {} });
      const choice = approval.options.remember.find(({ scope }) => scope === "session");
      if (!choice) throw new Error("no session choice for an empty argument object");
      expect(choice.subject).toMatchObject({
        kind: "exact",
        field: "arguments",
        digest: expect.any(String),
      });
      const { preview, rule } = await fixture.client.requests.preview({
        ...sessionKey(set),
        condition: set.condition,
        requestId: approval.id,
        decision: "allow",
        rememberId: choice.id,
      });
      expect(rule?.subject).toEqual(choice.subject);
      await fixture.client.runs.respond(
        response(set, { requestId: approval.id, decision: "allow", preview }),
      );
      await awaitRun(fixture.client, run);
      const { items } = await fixture.client.rules.list({ sessionId: run.sessionId });
      expect(
        items.filter(({ tool }) => tool.origin === "mcp" && tool.serverId === serverId),
      ).toEqual([
        expect.objectContaining({ scope: "session", tool: identity, subject: choice.subject }),
      ]);
      await fixture.client.sessions.delete(
        await fixture.deletionTarget(asSessionId(run.sessionId)),
      );
    } finally {
      await fixture.client.approval.setMode({
        mode: original.mode,
        version: (await fixture.client.approval.getMode()).version,
      });
    }
    await fixture.client.rules.put({
      rulesVersion: (await fixture.client.rules.list()).version,
      spec: { tool: identity, scope: "global", subject: { kind: "all" }, decision: "allow" },
    });
    await expect(fixture.client.rules.list()).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({
          tool: identity,
          scope: "global",
          subject: { kind: "all" },
          decision: "allow",
          stale: false,
        }),
      ]),
    });
    const exposureWatch = await watchCatalog(fixture.client, {
      topics: [{ name: "mcp" }, { name: "tools" }, { name: "policy" }, { name: "sessions" }],
    });
    const disable = { serverId, toolId: ping.id, version: ping.exposure.version, enabled: false };
    const hidden = await fixture.client.mcp.setExposure(disable);
    expect(hidden).toMatchObject({ serverId, toolId: ping.id, enabled: false, effective: false });
    await expect(fixture.client.mcp.exposure({ serverId })).resolves.toEqual({ items: [hidden] });
    await expect(
      fixture.client.mcp.setExposure({ ...disable, version: hidden.version }),
    ).resolves.toEqual(hidden);
    await expect(fixture.client.mcp.setExposure(disable)).rejects.toMatchObject({
      data: { code: "source_changed" },
    });
    const visible = await fixture.client.mcp.setExposure({
      ...disable,
      version: hidden.version,
      enabled: true,
    });
    expect(visible).toMatchObject({ enabled: true, effective: true });
    await expect(fixture.client.mcp.exposure({ serverId })).resolves.toEqual({ items: [visible] });
    const allTools = await fixture.client.mcp.tools().autoPagingToArray();
    expect(allTools.filter((entry) => entry.serverId === serverId)).toMatchObject([
      {
        serverId,
        name: "ping",
        description: "Returns pong for Runtime HTTP E2E.",
        input: { type: "object", properties: {}, additionalProperties: false },
      },
    ]);
    await expect(fixture.client.mcp.tools({ serverId })).resolves.toMatchObject({
      items: [expect.objectContaining({ serverId, name: "ping" })],
    });

    const runSession = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP live MCP tool",
    });
    const topics = await catalogBeforeSessionChange(
      exposureWatch.events,
      runSession.card.session.id,
    );
    expect(topics.toSorted()).toEqual(["mcp", "mcp", "tools", "tools"]);
    await exposureWatch.close();
    const mcpRun = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(runSession.card.session.id)),
      input: [{ kind: "text", text: "E2E_MCP_TOOL invoke the live ping capability." }],
    });
    await awaitRun(fixture.client, mcpRun);
    const { items: committed } = await fixture.client.items.list(runKey(mcpRun));
    expect(committed).toContainEqual(
      expect.objectContaining({
        kind: "tool",
        state: "settled",
        body: expect.objectContaining({
          type: "tool",
          tool: identity,
        }),
      }),
    );
    expect(committed).toContainEqual(
      expect.objectContaining({
        kind: "assistant",
        body: expect.objectContaining({
          type: "message",
          blocks: [{ kind: "text", text: "MCP pong observed." }],
        }),
      }),
    );
    await expect(fixture.client.mcp.authorize(directoryTarget(created))).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.code === "auth_unsupported",
    );
    await expect(
      fixture.client.mcp.authorization({ attemptId: "mcpauth_ABCDEFGHIJKLMNOPQRSTUVWXYZ" }),
    ).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.code === "auth_expired",
    );

    const reconnection = await watchCatalog(fixture.client, { topics: [{ name: "mcp" }] });
    await fixture.client.mcp.reconnect(directoryTarget(created));
    await waitForUserMCPConnection(fixture.client, reconnection.events, serverId);
    await reconnection.close();
    await expect(fixture.client.mcp.tools({ serverId })).resolves.toMatchObject({
      items: [expect.objectContaining({ serverId, name: "ping" })],
    });

    const policy = await watchCatalog(fixture.client, { topics: [{ name: "policy" }] });
    const beforeDeletion = await fixture.client.rules.list();
    expect(beforeDeletion.items).toContainEqual(
      expect.objectContaining({ tool: identity, stale: false }),
    );
    const deletion = await watchCatalog(fixture.client, { topics: [{ name: "mcp" }] });
    await fixture.client.mcp.delete(await readMCPServerTarget(fixture.client, server));
    await expect(nextUserMCPChange(deletion.events, serverId)).resolves.toMatchObject({
      ref: { type: "Server", id: serverId },
    });
    await expect(fixture.client.mcp.tools({ serverId })).resolves.toMatchObject({ items: [] });
    await nextInvalidation(policy.events, "policy");
    const afterDeletion = await fixture.client.rules.list();
    expect(afterDeletion.version).not.toBe(beforeDeletion.version);
    expect(afterDeletion.items).toEqual(
      beforeDeletion.items.filter(
        (rule) => rule.tool.origin !== "mcp" || rule.tool.serverId !== serverId,
      ),
    );
  }, 30_000);

  it("keeps the current tool visibility when an older acknowledgement arrives", async () => {
    const serverName = "http-e2e-mcp-settings";
    const { id: server } = await fixture.client.mcp.create({
      name: serverName,
      connection: await fixture.stdio([fixture.mcpFixturePath]),
      enabled: true,
      handshakeMs: 30000,
    });
    const [tool] = await fixture.awaitMCPTools(server, (tools) =>
      tools.some((tool) => tool.name === "ping"),
    );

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
    const visibility = () => settings.getSnapshot().tools.get(server);
    const hiding = settings.setExposure(context, tool!, false);
    const observed: boolean[] = [];
    const stopObserving = settings.subscribe(() => {
      const view = visibility();
      if (view?.phase === "ready") observed.push(view.data[0]!.exposure.enabled);
    });
    try {
      await within(committed.promise, "tool visibility acknowledgement");
      const {
        items: [hidden],
      } = await fixture.client.mcp.exposure({ serverId: server });
      expect(hidden).toMatchObject({ enabled: false });
      await fixture.client.mcp.setExposure({
        serverId: server,
        toolId: tool!.id,
        version: hidden!.version,
        enabled: true,
      });
      settings.readTools(context, server);
      await expect
        .poll(visibility)
        .toMatchObject({ phase: "ready", data: [{ exposure: { enabled: true } }] });
      release.resolve();
      await expect(hiding).resolves.toBe(true);
      await expect
        .poll(visibility)
        .toMatchObject({ phase: "ready", data: [{ exposure: { enabled: true } }] });
      expect(new Set(observed)).toEqual(new Set([true]));
    } finally {
      release.resolve();
      await hiding;
      stopObserving();
      lifetime.abort();
      await client.close();
      await deleteUserMCPServers(fixture.client, serverName);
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
    const executable = await fixture.program();
    const importing = settings.importServers(
      context,
      new Map([
        [first, { executable }],
        [second, { executable }],
      ]),
    );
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
      const directory = await fixture.client.mcp.servers();
      const imported = directory.items
        .filter(({ name }) => name === first || name === second)
        .map(({ name }) => name)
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
    const serverName = "http-e2e-mcp-rule";
    const { id: server } = await fixture.client.mcp.create({
      name: serverName,
      connection: await fixture.stdio([fixture.mcpFixturePath]),
      enabled: true,
      handshakeMs: 30000,
    });
    await fixture.awaitMCPTools(server, (tools) => tools.some((tool) => tool.name === "ping"));
    const tool = await fixture.mcpToolID(server, "ping");
    const setRule = async (decision: "allow" | "deny", ruleId?: string) =>
      fixture.client.rules.put({
        ruleId,
        rulesVersion: (await fixture.client.rules.list()).version,
        spec: { tool, scope: "global", subject: { kind: "all" }, decision },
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
      await deleteUserMCPServers(fixture.client, serverName);
    }
  }, 30_000);
});
