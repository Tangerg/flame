import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { parseMcpImport } from "../../../../../plugins/mcp/component/import";
import { directoryTarget } from "../../../../../plugins/mcp/component/model";
import { ADD, IMPORT, MCPSettings, serverKey } from "../../../../../plugins/mcp/component/settings";
import { MCPServerEdit } from "../../../../../plugins/mcp/component/draft";
import { readTools, SWITCHES } from "../../../../../plugins/tools/component/tools";
import { createServer as createHttpServer, type IncomingMessage } from "node:http";
import { describe, expect, it } from "vitest";
import { RpcError, asSessionId, type FlameClient } from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";

import {
  awaitRun,
  deleteMCPServers,
  nextServerChange,
  nextInvalidation,
  onlyApproval,
  response,
  sessionKey,
  waitingSet,
  catalogBeforeSessionChange,
  readMCPServerTarget,
  waitForMCPConnection,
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

async function displayServer(
  settings: MCPSettings,
  context: ReturnType<typeof settingsContext>,
  target: { name: string; version: string },
) {
  const displayed = Promise.withResolvers<void>();
  const stop = settings.subscribe(() => {
    const { servers } = settings.getSnapshot();
    if (servers.phase === "failed") displayed.reject(servers.error);
    if (
      servers.phase === "ready" &&
      servers.data.some(({ name, version }) => name === target.name && version === target.version)
    ) {
      displayed.resolve();
    }
  });
  try {
    settings.readServers(context);
    await within(displayed.promise, "the server version in settings");
  } finally {
    stop();
  }
}

/** An MCP server without tools. Each message is admitted before it is answered. */
async function serveMCP(admit: (request: IncomingMessage, method: string) => Promise<void> | void) {
  const remote = createHttpServer(async (request, response) => {
    if (request.method !== "POST") {
      response.writeHead(405).end();
      return;
    }
    const chunks: Buffer[] = [];
    for await (const chunk of request) {
      chunks.push(Buffer.from(chunk));
    }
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
  const fixture = useRuntimeFixture({ packages: ["mcp", "providers"] });

  it("keeps MCP edits and actions bound to the observed configuration", async () => {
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
      const [server] = (await client.mcp.servers({ server: name })).items;
      if (!server) throw new Error(`Missing MCP server ${name}`);
      return server;
    };
    try {
      await client.mcp.create(original);
      const selected = await readServer();
      const target = directoryTarget(selected);
      const key = serverKey(name);
      const savedDescription = "Edit that met another one";
      const edit = MCPServerEdit.of(selected).with({ description: savedDescription });
      settings.edit(context, key, edit);

      const current = () => settings.getSnapshot().drafts.get(key)!;
      const edited = await other.mcp.update({ ...target, handshakeMs: 30000 });
      await displayServer(settings, context, edited);
      expect(current().original?.version).toBe(selected.version);
      await expect(client.mcp.update({ ...target, enabled: true })).rejects.toMatchObject({
        data: { code: "version_conflict" },
      });
      await expect(settings.save(context, current())).resolves.toBe(false);
      expect(settings.getSnapshot().feedback.get(key)).toMatchObject({
        kind: "error",
        error: { data: { code: "version_conflict" } },
      });
      await expect(readServer()).resolves.toMatchObject({
        description: original.description,
        enabled: false,
        handshakeMs: 30000,
      });

      // Review does not send the form. Only Save submits it against the reviewed version.
      settings.edit(context, key, current().onto(edited)!);
      expect(current().original?.version).toBe(edited.version);
      await expect(readServer()).resolves.toMatchObject({ description: original.description });
      await expect(settings.save(context, current())).resolves.toBe(true);
      await expect(readServer()).resolves.toMatchObject({
        description: savedDescription,
        handshakeMs: 30000,
      });

      const confirmedDelete = await readMCPServerTarget(client, name);
      await other.mcp.delete(confirmedDelete);
      const recreated = await other.mcp.create({ ...original, description: savedDescription });
      const replacement = directoryTarget(recreated);
      expect(replacement.version).not.toBe(confirmedDelete.version);
      await displayServer(settings, context, recreated);
      await expect(settings.setEnabled(context, confirmedDelete, true)).resolves.toBe(false);
      expect(settings.getSnapshot().feedback.get(key)).toMatchObject({
        kind: "error",
        error: { data: { code: "version_conflict" } },
      });
      await expect(readServer()).resolves.toMatchObject({
        enabled: false,
        version: replacement.version,
      });
      await expect(settings.remove(context, confirmedDelete)).resolves.toBe(false);
      expect(settings.getSnapshot().feedback.get(key)).toMatchObject({
        kind: "error",
        error: { data: { code: "version_conflict" } },
      });
      settings.dismissFeedback(key);
      expect(settings.getSnapshot().feedback.has(key)).toBe(false);
      await expect(readMCPServerTarget(client, name)).resolves.toEqual(replacement);
    } finally {
      lifetime.abort();
      try {
        await deleteMCPServers(other, name);
      } finally {
        await other.close();
      }
    }
  }, 30_000);

  it("never transfers an edit's credentials when another client changes the destination", async () => {
    const client = fixture.client;
    const other = fixture.createRuntimeClient();
    const name = "http-e2e-recipient";
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const key = serverKey(name);
    const connection = { transport: "http", url: "https://example.invalid/one" } as const;
    try {
      const created = await client.mcp.create({
        name,
        enabled: false,
        connection,
        handshakeMs: 5000,
      });
      const edit = MCPServerEdit.of(created).with({
        authorization: { op: "set", value: "Bearer local-fixture" },
        headers: [{ name: "X-Example", id: 0, value: "local-header" }],
      });
      settings.edit(context, key, edit);
      const latest = await other.mcp.update({
        ...directoryTarget(created),
        connection: { ...connection, url: "https://example.invalid/two" },
      });

      await expect(settings.save(context, edit)).resolves.toBe(false);
      await displayServer(settings, context, latest);
      const kept = settings.getSnapshot().drafts.get(key)!;
      expect(kept.fields.url).toBe(connection.url);
      expect(kept.onto(latest)).toBeUndefined();
      expect((await client.mcp.servers({ server: name })).items).toEqual([latest]);
    } finally {
      lifetime.abort();
      try {
        await deleteMCPServers(client, name);
      } finally {
        await other.close();
      }
    }
  });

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
      await expect(client.mcp.servers({ server: draft.name })).resolves.toEqual({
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
      await deleteMCPServers(client, draft.name);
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
      await expect(client.mcp.test(target)).resolves.toMatchObject({ state: "ready" });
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
      const key = serverKey(name);
      const opened = MCPServerEdit.of(created);
      const blank = opened.with({ authorization: { op: "set", value: "   " } });
      expect(blank.toUpdate()).toBeUndefined();
      expect(blank.with({ url: "https://example.org/mcp" }).problems.authorization).toEqual({
        kind: "retargeted",
      });
      const edit = blank.with({
        headers: opened.fields.headers.map((row) =>
          row.name === "x-second" ? { ...row, value: "changed" } : row,
        ),
      });
      settings.edit(context, key, edit);
      const latest = await client.mcp.update({
        ...directoryTarget(created),
        connection: { ...connection, headers: { "x-third": { op: "set", value: "3" } } },
      });
      await expect(settings.save(context, edit)).resolves.toBe(false);
      const current = () => settings.getSnapshot().drafts.get(key)!;
      settings.edit(context, key, current().onto(latest)!);
      await expect(settings.save(context, current())).resolves.toBe(true);
      await expect(sent()).resolves.toEqual({
        authorization: "Bearer stored",
        first: "1",
        second: "changed",
        third: "3",
      });

      const saved = (await client.mcp.servers({ server: name })).items[0]!;
      const reopened = MCPServerEdit.of(saved);
      const removal = reopened.with({
        authorization: { op: "clear" },
        headers: reopened.fields.headers.filter((row) => row.name !== "x-first"),
      });
      await expect(settings.save(context, removal)).resolves.toBe(true);
      await expect(sent()).resolves.toEqual({ second: "changed", third: "3" });
    } finally {
      lifetime.abort();
      await remote.close();
      await deleteMCPServers(client, name);
    }
  }, 30_000);

  it("starts a program with exact arguments, the user's account and its own variables", async () => {
    const name = "http-e2e-configuration-rows";
    const client = fixture.client;
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings({ ...context, runtimeIdentity: client });
    const readServer = async () => {
      const [server] = (await client.mcp.servers({ server: name })).items;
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
          env: { OLD_NAME: { op: "set" as const, value: "saved value" } },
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
      expect(saved.connection).not.toHaveProperty("args");
      expect(replacement.onto(saved)).toBeUndefined();
      expect(JSON.stringify(saved)).not.toContain("with spaces");
      expect(JSON.stringify(saved)).not.toContain("new value");
      expect(Object.keys(saved.connection.env ?? {}).sort()).toEqual([
        "EMPTY_NAME",
        "NEW_NAME",
        "SPACE_NAME",
      ]);
      await expect(client.mcp.test(directoryTarget(saved))).resolves.toEqual({
        state: "ready",
        toolCount: 1,
      });
      expect(JSON.parse(await readFile(evidence, "utf8"))).toEqual({
        args: values,
        home: fixture.runtimeHome,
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
        state: "ready",
      });
      expect(JSON.parse(await readFile(evidence, "utf8"))).toEqual({
        args: values,
        home: fixture.runtimeHome,
      });
    } finally {
      lifetime.abort();
      await deleteMCPServers(client, name);
    }
  }, 30_000);

  it("reconciles disabled MCP configuration through the mcp topic", async () => {
    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "mcp" }],
    });
    const server = "http-e2e-disabled";

    await fixture.client.mcp.create({
      connection: await fixture.stdio(),
      description: "Disabled MCP E2E fixture",
      enabled: false,
      handshakeMs: 30000,
      name: server,
    });
    await expect(nextServerChange(runtimeEvents, server)).resolves.toMatchObject({
      ref: { type: "Server", id: server },
    });
    expect((await fixture.client.mcp.servers()).items).toEqual([
      expect.objectContaining({ name: server, state: "disabled" }),
    ]);

    const updated = fixture.client.mcp.update({
      ...(await readMCPServerTarget(fixture.client, server)),
      description: "Updated disabled MCP E2E fixture",
    });
    const original = await updated;
    expect(original).toMatchObject({
      name: server,
      description: "Updated disabled MCP E2E fixture",
    });
    await expect(nextServerChange(runtimeEvents, server)).resolves.toMatchObject({
      ref: { type: "Server", id: server },
    });

    const latestDescription = "Newer disabled MCP E2E fixture";
    await fixture.client.mcp.update({
      ...(await readMCPServerTarget(fixture.client, server)),
      description: latestDescription,
    });
    await expect(nextServerChange(runtimeEvents, server)).resolves.toMatchObject({
      ref: { type: "Server", id: server },
    });
    await expect(updated.retry()).resolves.toEqual(original);
    expect((await fixture.client.mcp.servers({ server })).items).toMatchObject([
      { name: server, description: latestDescription, state: "disabled" },
    ]);

    await fixture.client.mcp.delete(await readMCPServerTarget(fixture.client, server));
    await expect(nextServerChange(runtimeEvents, server)).resolves.toMatchObject({
      ref: { type: "Server", id: server },
    });
    expect((await fixture.client.mcp.servers()).items).toEqual([]);
  }, 30_000);

  it("removes a revoked MCP directory without dropping an unsaved draft", async () => {
    const name = "http-e2e-withdrawn-settings";
    const pending = Promise.withResolvers<AbortSignal>();
    const release = Promise.withResolvers<void>();
    let hold = false;
    const client = fixture.createRuntimeClient(async (input, init) => {
      const headers = new Headers(init?.headers);
      const method = headers.get(HTTP_HEADERS.method);
      if (method === "runtime.watch") headers.delete(HTTP_HEADERS.authorization);
      const response = await fetch(input, { ...init, headers });
      if (hold && method === "mcp.servers") {
        pending.resolve(init!.signal!);
        await release.promise;
      }
      return response;
    });
    const lifetime = new AbortController();
    const context = settingsContext(client, lifetime.signal);
    const settings = new MCPSettings(context);
    const refused = Promise.withResolvers<unknown>();
    const unsubscribe = settings.subscribe(() => {
      const failure = settings.getSnapshot().observationFailure;
      if (failure) refused.resolve(failure.error);
    });
    try {
      await fixture.client.mcp.create({
        name,
        enabled: false,
        connection: await fixture.stdio(),
        handshakeMs: 30000,
      });
      const { version } = await readMCPServerTarget(fixture.client, name);
      await displayServer(settings, context, { name, version });
      hold = true;
      settings.readServers(context);
      const manual = await within(pending.promise, "a manual refresh with an authorized answer");
      const draft = MCPServerEdit.of().with({ name: "unsaved" });
      settings.edit(context, ADD, draft);
      const stop = settings.observe(context);
      try {
        await expect(within(refused.promise, "MCP access refusal")).resolves.toMatchObject({
          status: 401,
        });
        expect(manual.aborted).toBe(true);
        expect(settings.getSnapshot().servers.data).toBeUndefined();
        expect(settings.getSnapshot().drafts.get(ADD)).toBe(draft);
      } finally {
        stop();
      }
    } finally {
      release.resolve();
      unsubscribe();
      lifetime.abort();
      await client.close();
      await deleteMCPServers(fixture.client, name);
    }
  });

  it("reads the latest MCP directory while live updates cannot be opened", async () => {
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
      if (settings.getSnapshot().servers.phase !== "loading") settled.resolve();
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
      await within(settled.promise, "the directory snapshot");
      const { servers } = settings.getSnapshot();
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
      await deleteMCPServers(fixture.client, name);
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
          state: "ready",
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

      const created = await fixture.client.mcp.create({
        name: "http-e2e-authorization",
        enabled: true,
        connection: { transport: "http", url: `${remote.url}/mcp` },
        handshakeMs: 30000,
      });
      const { name: server } = created;
      const changes = await watchCatalog(fixture.client, { topics: [{ name: "mcp" }] });
      const start = fixture.client.mcp.authorize(directoryTarget(created));
      const reference = await start;
      expect(reference).toMatchObject({ id: expect.any(String), server, state: "pending" });
      expect(reference).not.toHaveProperty("authorizationUrl");
      const read = () => fixture.client.mcp.authorization({ attemptId: reference.id });
      let settled = await read();
      while (!settled.attempt.finishedAt) {
        await nextServerChange(changes.events, server);
        settled = await read();
      }
      expect(settled.attempt).toMatchObject({ id: reference.id, server, state: "connected" });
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
        const observation = settings.getSnapshot().authorizations.get(server);
        if (observation?.read.phase === "failed") failedRead.resolve();
        if (observation?.read.data?.attempt.state === "pending") pending.resolve();
        if (observation?.read.data?.attempt.state === "connected") succeeded.resolve();
      });
      const stop = settings.observe(context);
      try {
        await settings.authorize(context, directoryTarget(created));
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
        const draft = MCPServerEdit.of().with({
          name: "http-e2e-draft-probe",
          transport: "http",
          url: `${remote.url}/slow`,
        });
        settings.edit(context, ADD, draft);
        probe = settings.test(context, ADD, draft);
        await within(received.promise, "the MCP Add draft handshake request");
        expect(settings.getSnapshot().probing.has(ADD)).toBe(true);

        const nextDraft = discard
          ? draft.with({ description: "A fresh MCP Add draft" })
          : draft.with({ url: `${remote.url}/mcp` });
        if (discard) {
          settings.discardDraft(context, ADD);
          release.resolve();
          await within(probe, "the discarded MCP Add draft probe");
        } else {
          settings.edit(context, ADD, nextDraft);
          await within(probe, "the replaced MCP Add draft probe before its server responds");
        }
        const { drafts, probing, feedback } = settings.getSnapshot();
        expect(probing.has(ADD)).toBe(false);
        expect(feedback.get(ADD)).toBeUndefined();
        if (discard) {
          expect(drafts.has(ADD)).toBe(false);
          settings.edit(context, ADD, nextDraft);
        } else {
          expect(drafts.get(ADD)).toBe(nextDraft);
        }

        probe = settings.test(context, ADD, nextDraft);
        await within(probe, "the fresh MCP Add draft probe");
        expect(settings.getSnapshot().feedback.get(ADD)).toEqual({
          kind: "tested",
          status: { state: "ready", toolCount: 0 },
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

    await expect(fixture.client.mcp.test({ draft: candidate })).resolves.toEqual({
      state: "ready",
      toolCount: 1,
    });

    const connection = await watchCatalog(fixture.client, { topics: [{ name: "mcp" }] });
    const created = await fixture.client.mcp.create(candidate);

    await expect(
      waitForMCPConnection(fixture.client, connection.events, server),
    ).resolves.toMatchObject({
      name: server,
      state: "ready",
      toolCount: 1,
    });
    await connection.close();

    const ping = await fixture.awaitTool({ server }, "ping");
    expect(ping).toMatchObject({
      name: `${server}_ping`,
      description: "Returns pong for Runtime HTTP E2E.",
      input: { type: "object", properties: {}, additionalProperties: false },
      enabled: true,
    });
    const { identity } = ping;
    const offered = async () =>
      (await fixture.client.tools.list().autoPagingToArray()).filter(
        ({ identity }) => identity.origin === "mcp" && identity.server === server,
      );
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
      expect(approval.options.editableFields).toEqual([]);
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
      expect(items.filter(({ tool }) => tool.origin === "mcp" && tool.server === server)).toEqual([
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
    const switchWatch = await watchCatalog(fixture.client, {
      topics: [{ name: "mcp" }, { name: "tools" }, { name: "policy" }, { name: "sessions" }],
    });
    for (const enabled of [false, true]) {
      const change = { tool: identity, enabled };
      await expect(fixture.client.tools.setEnabled(change)).resolves.toEqual(change);
      await expect(offered()).resolves.toEqual([{ ...ping, enabled }]);
    }

    const runSession = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP live MCP tool",
    });
    const topics = await catalogBeforeSessionChange(switchWatch.events, runSession.card.session.id);
    expect(topics).toEqual(["tools", "tools"]);
    await switchWatch.close();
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
    await waitForMCPConnection(fixture.client, reconnection.events, server);
    await reconnection.close();
    await expect(offered()).resolves.toEqual([ping]);

    const policy = await watchCatalog(fixture.client, { topics: [{ name: "policy" }] });
    const beforeDeletion = await fixture.client.rules.list();
    expect(beforeDeletion.items).toContainEqual(
      expect.objectContaining({ tool: identity, stale: false }),
    );
    const deletion = await watchCatalog(fixture.client, { topics: [{ name: "mcp" }] });
    await fixture.client.mcp.delete(await readMCPServerTarget(fixture.client, server));
    await expect(nextServerChange(deletion.events, server)).resolves.toMatchObject({
      ref: { type: "Server", id: server },
    });
    await expect(offered()).resolves.toEqual([]);
    await nextInvalidation(policy.events, "policy");
    const afterDeletion = await fixture.client.rules.list();
    expect(afterDeletion.items).toEqual(
      beforeDeletion.items.filter(
        (rule) => rule.tool.origin !== "mcp" || rule.tool.server !== server,
      ),
    );
  }, 30_000);

  it("keeps a tool as it was read after an older answer arrives", async () => {
    const server = "http-e2e-mcp-settings";
    await fixture.client.mcp.create({
      name: server,
      connection: await fixture.stdio([fixture.mcpFixturePath]),
      enabled: true,
      handshakeMs: 30000,
    });
    const { name } = await fixture.awaitTool({ server }, "ping");

    const committed = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "tools.setEnabled") {
        committed.resolve();
        await release.promise;
      }
      return response;
    });
    const lifetime = new AbortController();
    const read = () => readTools(client, lifetime.signal);
    const ping = (tools: Awaited<ReturnType<typeof read>>) =>
      tools.find((tool) => tool.name === name)!;
    try {
      const sent = ping(await read());
      expect(sent).toMatchObject({ enabled: true, source: { kind: "server", title: server } });
      const change = SWITCHES.enabled.turn(client, sent, false);
      await within(committed.promise, "acknowledgement of the tool switch");
      expect(ping(await read())).toMatchObject({ enabled: false });
      await fixture.client.tools.setEnabled({ tool: sent.identity, enabled: true });
      const after = await read();
      release.resolve();
      await expect(change).resolves.toMatchObject({ enabled: false });
      expect(ping(after)).toMatchObject({ enabled: true });
      await expect(change.retry({ signal: lifetime.signal })).resolves.toMatchObject({
        enabled: false,
      });
      expect(ping(await read())).toMatchObject({ enabled: true });
    } finally {
      release.resolve();
      lifetime.abort();
      await client.close();
      await deleteMCPServers(fixture.client, server);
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
      await deleteMCPServers(fixture.client, first, second);
    }
  }, 30_000);

  it("revokes auto-approval without deleting a newer denial", async () => {
    const server = "http-e2e-mcp-rule";
    const { client } = fixture;
    await client.mcp.create({
      name: server,
      connection: await fixture.stdio([fixture.mcpFixturePath]),
      enabled: true,
      handshakeMs: 30000,
    });
    const { name } = await fixture.awaitTool({ server }, "ping");
    const lifetime = new AbortController();
    const read = async () =>
      (await readTools(client, lifetime.signal)).find((tool) => tool.name === name)!;
    const { isOn, turn } = SWITCHES.autoApprove;
    try {
      const undecided = await read();
      expect(isOn(undecided)).toBe(false);
      await turn(client, undecided, true);
      const approved = await read();
      expect(isOn(approved)).toBe(true);

      await client.rules.put({
        replaces: { ruleId: approved.rule!.id, version: approved.rule!.version },
        spec: {
          tool: approved.identity,
          scope: "global",
          subject: { kind: "all" },
          decision: "deny",
        },
      });
      await expect(turn(client, approved, false)).rejects.toMatchObject({
        data: { code: "version_conflict" },
      });
      const denied = await read();
      expect(denied.rule).toMatchObject({ id: approved.rule!.id, decision: "deny" });

      await turn(client, denied, true);
      const approvedAgain = await read();
      expect(isOn(approvedAgain)).toBe(true);
      await turn(client, approvedAgain, false);
      expect((await read()).rule).toBeUndefined();
    } finally {
      lifetime.abort();
      await deleteMCPServers(client, server);
    }
  }, 30_000);
});
