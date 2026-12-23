import { watch } from "node:fs";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { asRunId, asSessionId } from "@flame/runtime-client";
import { describe, expect, it, onTestFinished } from "vitest";

import { useRuntimeFixture } from "./fixture";
import { awaitRun, waitForUserMCPConnection, watchCatalog, within, runKey } from "./observation";

describe("Runtime HTTP MCP crash recovery", () => {
  const fixture = useRuntimeFixture("mcp-crash", { packages: ["mcp", "providers"] });

  it("marks an in-flight Tool incomplete and its Run lost after SIGKILL", async () => {
    const server = "http-e2e-kill";
    const toolCallMarker = join(fixture.root, "sigkill-tool-call-arrived");
    await writeFile(toolCallMarker, "");
    const connection = await watchCatalog(fixture.client, { topics: [{ name: "mcp" }] });
    const { id: serverId } = await fixture.client.mcp.create({
      connection: await fixture.stdio([
        fixture.mcpFixturePath,
        `--hold-tool-call=${toolCallMarker}`,
      ]),
      description: "SIGKILL Tool recovery fixture",
      enabled: true,
      handshakeMs: 30000,
      name: server,
    });
    const pingTools = await fixture.awaitMCPTools(serverId, (tools) =>
      tools.some((tool) => tool.name === "ping"),
    );
    const ping = await fixture.mcpToolID(
      serverId,
      pingTools.find((tool) => tool.name === "ping")!.name,
    );
    await fixture.client.rules.put({
      rulesVersion: (await fixture.client.rules.list()).version,
      spec: { tool: ping, scope: "global", subject: { kind: "all" }, decision: "allow" },
    });
    await expect(
      waitForUserMCPConnection(fixture.client, connection.events, serverId),
    ).resolves.toMatchObject({
      state: "ready",
      toolCount: 1,
    });
    await connection.close();

    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP SIGKILL active Tool recovery",
    });
    const arrival = Promise.withResolvers<void>();
    const watcher = watch(toolCallMarker, () => arrival.resolve());
    watcher.on("error", arrival.reject);
    onTestFinished(() => watcher.close());
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(session.card.session.id)),
      input: [{ kind: "text", text: "E2E_FORCE_KILL_TOOL remain active until process death." }],
    });
    const runId = asRunId(started.runId);
    const events = awaitRun(fixture.client, started);
    await Promise.race([
      arrival.promise,
      events.then(() => {
        throw new Error("Run ended before the MCP peer received its tool call");
      }),
    ]);
    const items = await fixture.client.items.list(runKey(started));
    expect(items.items).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          kind: "tool",
          state: "open",
          body: expect.objectContaining({
            type: "tool",
            tool: ping,
          }),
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
    await expect(fixture.client.items.list(runKey(started))).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({
          kind: "tool",
          state: "failed",
          body: expect.objectContaining({
            type: "tool",
            tool: ping,
          }),
        }),
      ]),
    });
  }, 30_000);
});
