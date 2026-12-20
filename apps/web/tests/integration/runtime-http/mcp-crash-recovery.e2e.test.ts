import { watch } from "node:fs";
import { join } from "node:path";
import { asRunId, asSessionId } from "@flame/runtime-client";
import { describe, expect, it, onTestFinished } from "vitest";
import { killedMCPToolName } from "./fakeProvider";
import { useRuntimeFixture } from "./fixture";
import {
  collectRunEvents,
  originalOpeningEvents,
  waitForUserMCPConnection,
  watchRuntimeEvents,
  within,
} from "./observation";

describe("Runtime HTTP MCP crash recovery", () => {
  const fixture = useRuntimeFixture("mcp-crash", { packages: ["mcp", "providers"] });

  it("marks an in-flight Tool incomplete and its Run lost after SIGKILL", async () => {
    const server = "http-e2e-kill";
    const serverId = { origin: { type: "user" as const }, name: server };
    const markerName = "sigkill-tool-call-arrived";
    const toolCallMarker = join(fixture.root, markerName);
    const connection = await watchRuntimeEvents(fixture.client, { topics: ["mcp.changed"] });
    await fixture.client.mcp.create({
      connection: {
        type: "stdio",
        command: process.execPath,
        args: [fixture.mcpFixturePath, `--hold-tool-call=${toolCallMarker}`],
      },
      description: "SIGKILL Tool recovery fixture",
      enabled: true,
      handshakeSeconds: 0,
      name: server,
    });
    const pingTools = await fixture.awaitMCPTools(serverId, (tools) =>
      tools.some((tool) => tool.name === "ping"),
    );
    const ping = pingTools.find((tool) => tool.name === "ping")!;
    await fixture.client.rules.put({
      rulesVersion: (await fixture.client.rules.list()).version,
      spec: { tool: ping.identity, scope: "global", subject: { kind: "all" }, decision: "allow" },
    });
    await expect(
      waitForUserMCPConnection(fixture.client, connection.events, server),
    ).resolves.toMatchObject({
      status: { type: "connected", toolCount: 1 },
    });
    await connection.close();

    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP SIGKILL active Tool recovery",
    });
    const arrival = Promise.withResolvers<void>();
    const watcher = watch(fixture.root, (_change, name) => {
      if (name === markerName) arrival.resolve();
    });
    watcher.on("error", arrival.reject);
    onTestFinished(() => watcher.close());
    const started = await fixture.client.runs.start({
      sessionId: asSessionId(session.card.session.id),
      input: [{ type: "text", text: "E2E_FORCE_KILL_TOOL remain active until process death." }],
    });
    const runId = asRunId(started.result.runId);
    const events = collectRunEvents(originalOpeningEvents(started));
    await Promise.race([
      arrival.promise,
      events.then(() => {
        throw new Error("Run ended before the MCP peer received its tool call");
      }),
    ]);
    const items = await fixture.client.items.list({ scope: { type: "run", runId } });
    expect(items.items).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          type: "toolCall",
          status: "running",
          tool: expect.objectContaining({ name: killedMCPToolName }),
        }),
      ]),
    );

    await fixture.killRuntimeProcess();
    await within(
      events.catch(() => undefined),
      "the killed Tool Run stream to settle",
    );

    await fixture.startRuntimeProcess();

    await expect(
      fixture.client.runs
        .get({
          sessionId: session.card.session.id,
          historyId: session.card.session.historyId,
          runId: runId,
        })
        .then(({ run }) => run),
    ).resolves.toMatchObject({
      status: "finished",
      outcome: { kind: "lost", lossReason: expect.any(String) },
    });
    await expect(
      fixture.client.items.list({ scope: { type: "run", runId } }),
    ).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({
          type: "toolCall",
          status: "incomplete",
          tool: expect.objectContaining({ name: killedMCPToolName }),
        }),
      ]),
    });
  }, 30_000);
});
