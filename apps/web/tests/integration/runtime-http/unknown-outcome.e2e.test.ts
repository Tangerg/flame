import { watch } from "node:fs";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { asSessionId } from "@flame/runtime-client";
import { selectInputTarget } from "@/features/agent/application/input/inputTarget";
import { selectUnknownOutcomes } from "@/features/agent/application/view/unknownOutcomes";
import { messageContextMenuModel } from "@/features/chat/message-actions/application/messageContextMenuModel";
import { DraftContent } from "@/features/composer/domain/draft";
import { beforeAll, describe, expect, it, onTestFinished } from "vitest";

import { useRuntimeFixture } from "./fixture";
import {
  awaitRun,
  awaitSession,
  openCatalog,
  runKey,
  waitForMCPConnection,
  watchGoal,
  within,
} from "./observation";
import { openWebConversation, sendWebInput } from "./webSessionFixture";

const refused = { data: { code: "effect_unresolved", recorded: false } };

describe("Runtime HTTP: a Tool whose outcome is unknown", () => {
  const fixture = useRuntimeFixture("unknown-outcome", {
    packages: ["goals", "mcp", "providers"],
  });
  const arrivals = () => join(fixture.root, "tool-call-arrived");

  beforeAll(async () => {
    const { client } = fixture;
    await writeFile(arrivals(), "");
    const connection = await openCatalog(client, { topics: [{ name: "mcp" }] });
    const { name: server } = await client.mcp.create({
      connection: await fixture.stdio([fixture.mcpFixturePath, `--hold-tool-call=${arrivals()}`]),
      description: "A server that never answers its Tool calls",
      enabled: true,
      handshakeMs: 30000,
      name: "http-e2e-kill",
    });
    const { identity } = await fixture.awaitTool({ server }, "ping");
    await client.rules.put({
      spec: { tool: identity, scope: "global", subject: { kind: "all" }, decision: "allow" },
    });
    await expect(waitForMCPConnection(client, connection.events, server)).resolves.toMatchObject({
      state: "ready",
      toolCount: 1,
    });
    await connection.close();
  });

  /** Starts a Run and returns while its Tool call waits for the server. */
  async function callUnansweredTool(title: string) {
    const { client } = fixture;
    const {
      card: { session },
    } = await client.sessions.create({ workspaceId: fixture.workspaceId, title });
    const sessionId = asSessionId(session.id);
    const arrival = Promise.withResolvers<void>();
    const watcher = watch(arrivals(), () => arrival.resolve());
    watcher.on("error", arrival.reject);
    onTestFinished(() => watcher.close());
    const target = await fixture.startTarget(sessionId);
    const started = await client.runs.start({
      target,
      input: [{ kind: "text", text: "E2E_FORCE_KILL_TOOL call the unanswered Tool." }],
    });
    const ended = awaitRun(client, started);
    await Promise.race([
      arrival.promise,
      ended.then(() => {
        throw new Error("Run ended before the server received its Tool call");
      }),
    ]);
    return { key: { sessionId, historyId: session.historyId }, target, started, ended };
  }

  it("pauses a queued Goal until the user has checked the Tool call", async () => {
    const { client } = fixture;
    const { key, started, ended } = await callUnansweredTool("Queued Goal");
    const goal = await watchGoal(client, key.sessionId);
    const queued = await client.goals.start({
      ...key,
      slotVersion: (await client.goals.get(key)).version,
      objective: "Continue once the manual Run ends.",
      maxModelCalls: 1,
    });
    expect(queued.status).toBe("active");
    const { run } = await client.runs.get(runKey(started));
    await client.runs.cancel({
      ...runKey(started),
      condition: run.actions.cancel.condition!,
      reason: "stop",
    });
    await expect(ended).resolves.toMatchObject({ outcome: { kind: "lost" } });
    const paused = await goal("paused");
    expect(paused).toMatchObject({
      goalId: queued.goalId,
      reason: { code: "runStartFailed" },
      used: { runs: 0, calls: 0 },
    });
    await expect(client.goals.resume(paused!)).rejects.toMatchObject(refused);
    expect((await client.goals.get(key)).current).toEqual(paused);

    const { current } = await client.sessions.get(key.sessionId);
    await client.sessions.acknowledgeEffects({
      ...key,
      effectIds: current.unresolved.map(({ id }) => id),
    });
    await expect(client.goals.resume(paused!)).resolves.toMatchObject({ status: "active" });
  }, 30_000);

  it("holds the session across SIGKILL and goes on in Web once the user has checked it", async () => {
    const { key, target, started, ended } = await callUnansweredTool("Interrupted Tool");
    const { items: live } = await fixture.client.items.list(runKey(started));
    const call = live.find(({ body, state }) => body.type === "tool" && state === "open");
    expect(call).toBeDefined();
    const itemId = call!.id;

    await fixture.killRuntimeProcess();
    await within(
      ended.catch(() => undefined),
      "the killed Tool Run stream to settle",
    );
    await fixture.startRuntimeProcess();

    const { client } = fixture;
    const { sessionId } = key;
    expect((await client.runs.get(runKey(started))).run).toMatchObject({
      status: "finished",
      outcome: { kind: "lost", lossReason: expect.any(String) },
    });
    const { items: recovered } = await client.items.list(runKey(started));
    expect(recovered.find(({ id }) => id === itemId)).toMatchObject({
      state: "failed",
      body: { problem: { code: "outcome_unknown" } },
    });
    const { current } = await client.sessions.get(sessionId);
    expect(current.start).toEqual({ reason: "effect_unresolved" });
    expect(current.unresolved).toMatchObject([{ id: itemId }]);
    await expect(
      client.runs.start({ target, input: [{ kind: "text", text: "Continue unchecked." }] }),
    ).rejects.toMatchObject(refused);

    const web = await openWebConversation(fixture.baseUrl, client, sessionId);
    try {
      const { view, runtime } = web.agent.dependencies;
      const synchronize = view.getSession(sessionId)?.synchronize;
      if (!synchronize) throw new Error("Session is not bound");
      expect(await within(synchronize("after-live"), "the held Web Session")).toBe(true);
      const held = view.getSession(sessionId)!;
      expect(selectInputTarget(held)).toEqual({ kind: "blocked", reason: "effect_unresolved" });
      expect(selectUnknownOutcomes(held.view)).toMatchObject([
        { effect: { id: itemId }, call: { id: itemId, status: "unknown" } },
      ]);
      const { access } = web.agent;
      const menu = (role: "user" | "assistant") => {
        const conversation = access.activeAgentConversation()!;
        const msg = conversation.messages.find((message) => message.role === role)!;
        return messageContextMenuModel({
          msg,
          conversation,
          copyText: "",
          canRestoreFilesBeforeRun: true,
        })[role];
      };
      expect(menu("user")).toMatchObject({
        edit: false,
        restore: false,
        restoreFiles: false,
        fork: true,
      });
      expect(menu("assistant")).toMatchObject({ regenerate: false, regenerateRestore: false });
      const opening = held.view.messages.find(({ role }) => role === "user")!;
      await expect(
        access.rollbackSessionFromMessage(sessionId, { id: opening.id, runId: started.runId }),
      ).resolves.toEqual({ status: "unavailable" });
      await runtime.acknowledgeEffects({ ...key, effectIds: [itemId] });
      await expect.poll(() => view.getSession(sessionId)?.view.start?.condition).toBeTruthy();
      expect(menu("user")).toMatchObject({ edit: true, restore: true, fork: true });
      expect(menu("assistant")).toMatchObject({ regenerate: true });
      web.composer.access.checkpoint(DraftContent.fromText("Continue after checking."));
      sendWebInput(web, web.composer);
      const outcome = await awaitSession(
        client,
        sessionId,
        "the continued Run",
        ({ info: { card } }) =>
          card.lastRoot?.id === started.runId ? undefined : card.lastRoot?.outcome,
      );
      expect(outcome).toMatchObject({ kind: "completed" });
    } finally {
      web.dispose();
    }
  }, 30_000);
});
