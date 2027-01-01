import { once } from "node:events";
import { writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import { join } from "node:path";
import { stageInput } from "@/features/agent/adapters/runtimeContent";
import { describe, expect, it, vi } from "vitest";
import {
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
  openingKeyDigest,
} from "@flame/runtime-client";
import { HTTP_HEADERS, type SessionView } from "@flame/runtime-client/wire";
import { pixel, readMarkdown } from "./transfer";
import { bindAgentSession } from "@/features/agent/adapters/agentSessionBinding";
import { retrySteerInput } from "@/features/agent/application/input/steering";
import { selectInputTarget } from "@/features/agent/application/input/inputTarget";
import { submitAgentInput } from "@/features/agent/application/input/submitAgentInput";
import { buildTranscriptRows } from "@/features/agent/application/conversation/transcriptRows";
import { ProblemPresentation } from "@/features/agent/application/view/problemPresentation";
import type { AgentAccess } from "@/features/agent/public/agent";
import { DraftContent } from "@/features/composer/domain/draft";
import { createSystemNotifier } from "@/features/notifications/application/systemNotifier";
import { startSystemNotificationRouting } from "@/features/notifications/application/systemNotificationRouting";
import { createProviderGate, longTaskReads } from "./fakeProvider";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { faultUnaryResponse } from "./transportFaults";
import { MemoryMutationStorage } from "./mutationStorage";
import {
  awaitRun,
  modelCalls,
  observeInvalidation,
  providerTarget,
  watchCatalog,
  within,
  runKey,
  waitingSet,
  sessionKey,
  answerText,
} from "./observation";
import {
  holdSessionChanges,
  openWebConversation,
  openWebSession,
  sendWebInput,
} from "./webSessionFixture";

const handBack: Parameters<AgentAccess["resendRunMessage"]>[2]["handBack"] = () => {
  throw new Error("the message was handed back");
};

describe("Web agent Session recovery over Runtime HTTP", () => {
  const fixture = useRuntimeFixture({
    packages: ["providers", "trajectory", "goals"],
  });

  it("does not roll back a replacement history that arrived while stopping a turn", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const first = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "The other client keeps this turn." }],
    });
    await awaitRun(fixture.client, first);
    if (!first.userItemId) throw new Error("the opening message is missing");

    const gate = createProviderGate("E2E_STOP_BEFORE_REWRITE");
    const release = Promise.withResolvers<void>();
    let delayed = false;
    let rollbacks = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "history.rollback") rollbacks++;
      const response = await fetch(url, init);
      if (method !== "sessions.watch") return response;
      return holdSessionChanges(response, () => (delayed ? release.promise : undefined));
    });
    const web = await openWebConversation(fixture.baseUrl, client, sessionId);
    const { access, dependencies } = web.agent;
    try {
      fixture.providerGate = gate;
      const active = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: gate.marker }],
      });
      await within(gate.arrived.promise, "the active turn");
      await expect
        .poll(() => dependencies.view.getCurrentView().runsById.get(active.runId)?.status)
        .toBe("running");
      const finished = awaitRun(fixture.client, active);
      delayed = true;
      const rollback = access.rollbackSessionFromMessage(sessionId, {
        id: first.userItemId,
        runId: first.runId,
      });
      void rollback.catch(() => {});
      await expect(finished).resolves.toMatchObject({ outcome: { kind: "canceled" } });
      await expect.poll(() => client.runtime.pendingCommands()).toEqual([]);
      expect(dependencies.stops.isRequested(active.runId)).toBe(true);
      const replaced = await fixture.client.history.rollback(
        await fixture.client.history.preview({
          ...sessionKey(active),
          kind: "rollback",
          scope: "history",
          boundary: { position: "through", runId: first.runId },
        }),
      );
      const restored = replaced.maintenance.historyId;
      expect(restored).not.toBe(first.historyId);
      // Reopen on the other client's generation before the old watch reports the stop.
      delayed = false;
      await access.synchronizeRewrittenSessionView(sessionId, restored);
      await expect(rollback).rejects.toMatchObject({ data: { code: "history_changed" } });
      expect(dependencies.stops.isRequested(active.runId)).toBe(false);
      expect(rollbacks).toBe(0);
      const kept = (await fixture.client.runs.list({ sessionId })).items;
      expect(kept).toMatchObject([{ id: first.runId, historyId: restored }]);
    } finally {
      release.resolve();
      gate.release.resolve();
      fixture.providerGate = undefined;
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it("does not hold the session or record a model call after a proven failed dial", async () => {
    const socket = createServer().listen(0, "127.0.0.1");
    await once(socket, "listening");
    const address = socket.address();
    await new Promise<void>((resolve, reject) =>
      socket.close((error) => (error ? reject(error) : resolve())),
    );
    if (!address || typeof address === "string") throw new Error("Expected a TCP endpoint");
    const provider = "openai-compatible";
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const input = [{ kind: "text" as const, text: "Reply briefly." }];
    await fixture.client.providers.update({
      ...(await providerTarget(fixture.client, provider)),
      baseUrl: "http://127.0.0.1:" + address.port,
      credential: { op: "set", value: "local-dial-only" },
    });
    try {
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input,
      });
      const terminal = await awaitRun(fixture.client, started);
      expect(terminal.outcome).toMatchObject({ kind: "failed" });
      const run = runKey(started);
      expect(await fixture.client.runs.get(run)).toMatchObject({
        run: { usage: { calls: 0 } },
        localCallsUsed: 0,
      });
      expect((await fixture.client.sessions.get(sessionId)).current.start.condition).toBeTruthy();
      await fixture.killRuntimeProcess();
      await fixture.startRuntimeProcess();
      expect(await modelCalls(fixture.client, run)).toEqual([]);
      expect((await fixture.client.sessions.get(sessionId)).current.start.condition).toBeTruthy();
    } finally {
      await fixture.client.providers.update({
        ...(await providerTarget(fixture.client, provider)),
        baseUrl: fixture.providerBaseUrl,
        credential: { op: "clear" },
      });
    }
    const retried = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input,
    });
    expect((await awaitRun(fixture.client, retried)).outcome).toMatchObject({ kind: "completed" });
  }, 30_000);

  it("keeps the cost of a lost provider reply unknown and its session open across restart", async () => {
    const {
      card: { session },
    } = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
    });
    const sessionId = asSessionId(session.id);
    const gate = createProviderGate("E2E_UNCONFIRMED_DISPATCH", { failure: "lostReply" });
    fixture.providerGate = gate;
    const input = [{ kind: "text" as const, text: gate.marker }];
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input,
    });
    try {
      await within(gate.arrived.promise, "the provider receiving the model call");
      gate.release.resolve();
      const terminal = await awaitRun(fixture.client, started);
      expect(terminal.outcome).toMatchObject({ kind: "failed" });
      await fixture.killRuntimeProcess();
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
    await fixture.startRuntimeProcess();
    const client = fixture.client;
    const detail = await client.runs.get(runKey(started));
    const { run } = detail;
    expect(gate.received).toBe(1);
    expect(detail).toMatchObject({
      localCallsUsed: 1,
      run: { usage: { calls: 1, unknown: 1, reported: 0 } },
    });
    expect(await modelCalls(client, started)).toMatchObject([{ state: "unknown", runId: run.id }]);

    const readCLI = async (args: string[]): Promise<unknown> => {
      const command = fixture.startCLI([...args, "--json"]);
      try {
        const result = await within(command.done, "reading the failed Run from the CLI");
        expect(result.code, result.stderr).toBe(0);
        return JSON.parse(result.stdout);
      } finally {
        if (command.child.exitCode === null) command.child.kill("SIGKILL");
        await command.done;
      }
    };
    const expected = {
      id: run.id,
      status: run.status,
      outcome: run.outcome,
      stopping: run.stopping,
      recovering: run.recovering,
      usage: run.usage,
      activeMs: run.activeMs,
    };
    expect(await readCLI(["runs", "ls", "--session", sessionId])).toMatchObject({
      items: [expected],
    });
    expect(await readCLI(["sessions", "show", sessionId])).toMatchObject({ runs: [expected] });

    expect((await client.sessions.get(sessionId)).current).toMatchObject({
      unresolved: [],
      start: { condition: expect.any(String) },
    });
    const next = await client.runs.start({ target: await fixture.startTarget(sessionId), input });
    expect((await awaitRun(client, next)).outcome).toMatchObject({ kind: "completed" });
  }, 30_000);

  it("stops a remote stream without a paint and preserves the interrupted reply across clients", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const finish = Promise.withResolvers<void>();
    const textChunks = ["沿岸", " 🔥", " 001"];
    const gate = createProviderGate("E2E_LIVE_CANCEL", { textChunks, finishAfter: finish.promise });
    fixture.providerGate = gate;
    const releaseReceipt = Promise.withResolvers<void>();
    const calls: string[] = [];
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "runs.get" || method === "runs.cancel") calls.push(method);
      const response = await fetch(url, init);
      if (method === "runs.cancel") await releaseReceipt.promise;
      return response;
    });
    const web = await openWebConversation(fixture.baseUrl, client, sessionId);
    const { store } = web.agent.projection;
    const live = Promise.withResolvers<void>();
    const retired = Promise.withResolvers<void>();
    const lookForText = () => {
      const { previews, view } = store.getState().sessions[sessionId]!;
      const preview = previews.find(({ text }) => text.read() === textChunks.join(""));
      if (preview && view.runsById.get(preview.runId)?.status === "running") live.resolve();
    };
    const unsubscribe = store.subscribe(({ sessions }) => {
      const entry = sessions[sessionId];
      if (!entry) return;
      lookForText();
      for (const { text } of entry.previews) {
        text.subscribe(lookForText);
      }
      if (
        entry.previews.length === 0 &&
        [...entry.view.runsById.values()].some((run) => run.status === "finished")
      ) {
        retired.resolve();
      }
    });
    try {
      await expect.poll(() => store.getState().sessions[sessionId]?.actions).toBeTruthy();
      const { synchronize } = store.getState().sessions[sessionId]!;
      await expect(within(synchronize!("replace-live"), "the next observation")).resolves.toBe(
        true,
      );
      const opening = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: gate.marker }],
      });
      await within(gate.arrived.promise, "the remote provider request");
      gate.release.resolve();
      await within(live.promise, "the streamed UTF-8 prefix before provider completion");
      const entry = store.getState().sessions[sessionId]!;
      expect(entry.view.messages.some((message) => message.role === "assistant")).toBe(false);
      expect(web.agent.access.stopCurrentRootRun()).toBe(true);
      expect(web.agent.access.stopCurrentRootRun()).toBe(false);
      await within(gate.closed.promise, "cancellation reaching the provider");
      await within(retired.promise, "the committed terminal state replacing the preview");
      releaseReceipt.resolve();
      expect((await awaitRun(fixture.client, opening)).outcome?.kind).toBe("canceled");
      await expect.poll(() => web.agent.dependencies.stops.isRequested(opening.runId)).toBe(false);
      expect(calls).toEqual(["runs.cancel"]);
      const messages = store.getState().sessions[sessionId]!.view.messages;
      const answers = messages.filter((message) => message.role === "assistant");
      expect(answers).toHaveLength(1);
      expect(answers[0]?.blocks).toContainEqual(
        expect.objectContaining({ kind: "text", text: textChunks.join(""), status: "incomplete" }),
      );
      const command = fixture.startCLI(["sessions", "show", "--json", sessionId]);
      try {
        const result = await within(command.done, "reading the interrupted transcript in the CLI");
        expect(result.code, result.stderr).toBe(0);
        expect(JSON.parse(result.stdout)).toMatchObject({
          transcript: [
            { kind: "user", runId: opening.runId, status: "completed" },
            {
              kind: "assistant",
              runId: opening.runId,
              text: textChunks.join(""),
              status: "incomplete",
            },
          ],
        });
      } finally {
        if (command.child.exitCode === null) command.child.kill("SIGKILL");
        await command.done;
      }
    } finally {
      releaseReceipt.resolve();
      gate.release.resolve();
      finish.resolve();
      fixture.providerGate = undefined;
      unsubscribe();
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it.each(["beforeCommit", "afterCommit"] as const)(
    "recovers the same Stop command when the connection breaks %s",
    async (loss) => {
      const { card } = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(card.session.id);
      const gate = createProviderGate("E2E_STOP_RECOVERY");
      fixture.providerGate = gate;
      const fault = faultUnaryResponse("runs.cancel", loss);
      const keys: string[] = [];
      const client = fixture.createRuntimeClient((url, init) => {
        if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "runs.cancel") {
          const key = rpcCommandKey(init?.body);
          if (!key) throw new Error("Stop did not carry a command key");
          keys.push(key);
        }
        return fault.fetch(url, init);
      });
      const web = await openWebConversation(fixture.baseUrl, client, sessionId);
      try {
        const opening = await fixture.client.runs.start({
          target: await fixture.startTarget(sessionId),
          input: [{ kind: "text", text: gate.marker }],
        });
        await within(gate.arrived.promise, "the model request");
        const { stops, view } = web.agent.dependencies;
        const live = () => view.getSession(sessionId)?.view.runsById.get(opening.runId);
        await expect.poll(() => live()?.status).toBe("running");
        expect(web.agent.access.stopCurrentRootRun()).toBe(true);
        await within(gate.closed.promise, "the provider observing the Stop");
        await expect.poll(() => live()?.outcome?.type).toBe("canceled");
        await expect
          .poll(() => ({
            requested: stops.isRequested(opening.runId),
            pending: client.runtime.pendingCommands().map(({ method }) => method),
          }))
          .toEqual({ requested: false, pending: [] });
        expect(fault.lookups()).toEqual([keys[0]]);
        expect(keys).toHaveLength(loss === "beforeCommit" ? 2 : 1);
        expect(new Set(keys).size).toBe(1);
      } finally {
        gate.release.resolve();
        fixture.providerGate = undefined;
        web.dispose();
        await client.close();
      }
    },
    30_000,
  );

  it("stops a Run after a reconnect when Stop was pressed without a connection", async () => {
    const gate = createProviderGate("E2E_HELD_STOP");
    fixture.providerGate = gate;
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    let offline = false;
    const client = fixture.createRuntimeClient(async (url, init) => {
      if (offline) throw new TypeError("no connection");
      return fetch(url, init);
    });
    const web = await openWebConversation(fixture.baseUrl, client, sessionId);
    try {
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: gate.marker }],
      });
      await within(gate.arrived.promise, "the model request to stop");
      const { view } = web.agent.dependencies;
      await expect
        .poll(() => view.getSession(sessionId)?.view.runsById.get(started.runId)?.status)
        .toBe("running");

      offline = true;
      expect(web.agent.access.stopCurrentRootRun()).toBe(true);
      await expect.poll(() => web.connection.stream.connectionGeneration()).toBeNull();
      expect((await fixture.client.runs.get(runKey(started))).run.stopping).toBe(false);

      offline = false;
      expect((await awaitRun(fixture.client, started)).outcome?.kind).toBe("canceled");
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it("shows the Run of a message that is answered while the reconnected Session is read", async () => {
    const gate = createProviderGate("E2E_ANSWER_DURING_READ");
    fixture.providerGate = gate;
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      // A generated title would be one more change, and that alone would show the Run.
      title: "Titled",
    });
    const sessionId = asSessionId(session.card.session.id);
    const reading = Promise.withResolvers<void>();
    const answered = Promise.withResolvers<void>();
    const shown = Promise.withResolvers<void>();
    let sending = false;
    const reads: string[] = [];
    let line: "open" | "down" | "back" = "open";
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "sessions.snapshot" || method === "sessions.watch") reads.push(method);
      if (line === "down") throw new TypeError("no connection");
      if (method === "runs.start") sending = true;
      if (method === "sessions.watch" && line === "open") {
        return holdSessionChanges(await fetch(url, init), () =>
          sending ? reading.promise : undefined,
        );
      }
      if (method === "commands.get") await reading.promise;
      const response = await fetch(url, init);
      if (method === "sessions.watch" && line === "back") {
        reading.resolve();
        await answered.promise;
      }
      if (method !== "runs.start") return response;
      line = "down";
      await response.arrayBuffer();
      throw new TypeError("the connection went before the answer");
    });
    const web = await openWebConversation(fixture.baseUrl, client, sessionId);
    const { view } = web.agent.dependencies;
    const unsubscribe = view.subscribeSessions(() => {
      const { messages = [], runsById } = view.getSession(sessionId)?.view ?? {};
      if (messages.some(({ id }) => id.startsWith("item_"))) answered.resolve();
      if ([...(runsById?.values() ?? [])].some(({ status }) => status === "running")) {
        shown.resolve();
      }
    });
    try {
      await expect.poll(() => Boolean(view.getSession(sessionId)?.actions)).toBe(true);
      web.composer.access.checkpoint(DraftContent.fromText(gate.marker));
      sendWebInput(web, web.composer);
      await within(gate.arrived.promise, "the model request of the sent message");
      await expect.poll(() => web.connection.stream.connectionGeneration()).toBeNull();

      line = "back";
      await within(answered.promise, "the answer to the sent message");
      await within(shown.promise, "the Run of the sent message on the page");
      expect(reads).toEqual(["sessions.watch", "sessions.watch"]);
    } finally {
      reading.resolve();
      answered.resolve();
      gate.release.resolve();
      fixture.providerGate = undefined;
      unsubscribe();
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it("follows a Session from its watch alone", async () => {
    // An untitled Session can receive a generated title after the Run finishes.
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Original title",
    });
    const sessionId = asSessionId(session.card.session.id);
    const requests: string[] = [];
    const client = fixture.createRuntimeClient((url, init) => {
      requests.push(new Headers(init?.headers).get(HTTP_HEADERS.method) ?? String(url));
      return fetch(url, init);
    });
    const web = openWebSession(client, sessionId);
    const unregister = web.agent.dependencies.sharedMaterial.register<SessionView>(
      "title",
      (_, view) => view.info.card.session.title,
    );
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => {},
    );
    const entry = () => web.agent.dependencies.view.getSession(sessionId);
    try {
      await expect.poll(() => Boolean(entry()?.actions)).toBe(true);
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "Keep this transcript" }],
      });
      await awaitRun(fixture.client, started);
      await expect.poll(() => entry()?.view.runsById.get(started.runId)?.status).toBe("finished");
      const { version } = (await fixture.client.sessions.get(sessionId)).card.session;
      await fixture.client.sessions.update({ sessionId, version, title: "New title" });
      await expect.poll(() => entry()?.view.shared.title).toBe("New title");
      expect(entry()?.view.messages.map(({ role, runId }) => ({ role, runId }))).toEqual([
        { role: "user", runId: started.runId },
        { role: "assistant", runId: started.runId },
      ]);
      expect(requests).toEqual(["sessions.watch"]);
    } finally {
      unbind();
      unregister();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30000);

  it("shows the message and its delegated task while that task fills more than a page", async () => {
    const folder = await fixture.workspacePath(fixture.workspaceId);
    await writeFile(join(folder, "long-task.txt"), "One line of a long task.\n");
    const gate = createProviderGate("E2E_LONG_TASK_READS", { minimumToolResults: longTaskReads });
    fixture.providerGate = gate;
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const previous = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "A completed turn before the long task." }],
    });
    await awaitRun(fixture.client, previous);
    const web = openWebSession(fixture.client, sessionId);
    const late = openWebSession(fixture.client, sessionId);
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => fixture.client,
      sessionId,
      () => {},
    );
    const calls = ({ agent }: typeof web) =>
      Object.values(agent.dependencies.view.getCurrentView().toolCalls).map(({ name }) => name);
    try {
      await expect
        .poll(() => Boolean(web.agent.dependencies.view.getSession(sessionId)?.actions))
        .toBe(true);
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "E2E_LONG_TASK hand the reading over." }],
      });
      await within(gate.arrived.promise, "the delegated task after its reads", 15_000);
      await expect
        .poll(() => calls(web).filter((name) => name === "read"))
        .toHaveLength(longTaskReads);
      expect(calls(web)).toContain("delegate_task");
      const { messages } = web.agent.dependencies.view.getCurrentView();
      expect(messages.some(({ id }) => id === previous.userItemId)).toBe(true);
      expect(messages.some(({ id }) => id === started.userItemId)).toBe(true);
      const { historyId } = session.card.session;
      const page = await fixture.client.items.list({
        sessionId,
        historyId,
        order: "desc",
        limit: fixture.discovery.limits.pageSize,
      });
      expect(page.items.some(({ id }) => id === started.userItemId)).toBe(false);
      expect(await late.agent.access.synchronizeRewrittenSessionView(sessionId)).toBe(true);
      expect(calls(late)).toEqual(calls(web));
      expect(late.agent.dependencies.view.getCurrentView().messages).toMatchObject(
        messages.map(({ id }) => ({ id })),
      );
      gate.release.resolve();
      await awaitRun(fixture.client, started);
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      unbind();
      late.dispose();
      web.dispose();
    }
  }, 30_000);

  it("regenerates once when the rollback receipt arrives before the live history reset", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const input = [{ kind: "text" as const, text: "Retry on the restored history" }];
    const original = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input,
    });
    await awaitRun(fixture.client, original);

    const release = Promise.withResolvers<void>();
    const reopened = Promise.withResolvers<void>();
    let rewriting = false;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "history.rollback") rewriting = true;
      if (rewriting && method === "sessions.watch") reopened.resolve();
      if (rewriting && (method === "sessions.snapshot" || method === "sessions.watch")) {
        // Deliver the old watch's reset during the post-rollback refresh.
        release.resolve();
        await within(reopened.promise, "observing the replacement history");
      }
      const response = await fetch(url, init);
      if (method !== "sessions.watch" || rewriting) return response;
      return holdSessionChanges(response, () => (rewriting ? release.promise : undefined));
    });
    const web = openWebSession(client, sessionId);
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => {},
    );
    try {
      await expect
        .poll(() => Boolean(web.agent.dependencies.view.getSession(sessionId)?.actions))
        .toBe(true);
      await expect(
        web.agent.access.resendRunMessage(sessionId, original.runId, { handBack }),
      ).resolves.toEqual({ status: "submitted" });
      const { items } = await fixture.client.runs.list({ sessionId });
      expect(items).toHaveLength(1);
      const replacement = items[0]!;
      expect(replacement.historyId).not.toBe(original.historyId);
      await awaitRun(fixture.client, {
        sessionId,
        historyId: replacement.historyId,
        runId: replacement.id,
      });
      expect(client.history.pendingRollbacks(sessionId)).toHaveLength(0);
    } finally {
      release.resolve();
      reopened.resolve();
      unbind();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30000);

  it.each(["answered", "unanswered"] as const)(
    "sends a message again when the connection goes after an %s rollback",
    async (rollback) => {
      const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(session.card.session.id);
      const original = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "Answer this once more" }],
      });
      await awaitRun(fixture.client, original);
      let offline = false;
      let sends = 0;
      const client = fixture.createRuntimeClient(async (url, init) => {
        if (offline) throw new TypeError("no connection");
        const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
        if (method === "runs.start") sends++;
        const response = await fetch(url, init);
        if (method !== "history.rollback") return response;
        offline = true;
        if (rollback === "answered") return response;
        await response.arrayBuffer();
        throw new TypeError("the connection went before the answer");
      });
      const reported: string[] = [];
      const web = await openWebConversation(fixture.baseUrl, client, sessionId, ({ message }) =>
        reported.push(message),
      );
      try {
        await expect
          .poll(() => Boolean(web.agent.dependencies.view.getSession(sessionId)?.actions))
          .toBe(true);
        const regenerated = web.agent.access.resendRunMessage(sessionId, original.runId, {
          handBack,
        });
        await expect.poll(() => web.connection.stream.connectionGeneration()).toBeNull();
        expect(sends).toBe(0);

        offline = false;
        await expect(within(regenerated, "the message sent again")).resolves.toEqual({
          status: "submitted",
        });
        const [replacement, ...others] = (await fixture.client.runs.list({ sessionId })).items;
        if (!replacement || replacement.id === original.runId) {
          throw new Error("missing regenerated Run");
        }
        expect(others).toEqual([]);
        await awaitRun(fixture.client, {
          sessionId,
          historyId: replacement.historyId,
          runId: replacement.id,
        });
        expect(sends).toBe(1);
        expect(reported).toEqual([]);
        expect(client.history.pendingRollbacks(sessionId)).toEqual([]);
      } finally {
        web.dispose();
        await client.close();
        await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
      }
    },
    30_000,
  );

  it.each(["before dispatch", "during dispatch"] as const)(
    "returns the unsent prompt when another client rewrites the restored history %s",
    async (timing) => {
      const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(session.card.session.id);
      const start = async (text: string) => {
        const run = await fixture.client.runs.start({
          target: await fixture.startTarget(sessionId),
          input: [{ kind: "text", text }],
        });
        await awaitRun(fixture.client, run);
        return run;
      };
      await start("The other client will restore before this point");
      const text = "This question belongs to the first restored history only";
      const original = await start(text);
      const rewritten = Promise.withResolvers<void>();
      let restored: string | undefined;
      let starts = 0;
      const rewriteAgain = async () => {
        const [prior] = (await fixture.client.runs.list({ sessionId })).items;
        if (!prior) throw new Error("missing prior Run");
        restored = prior.historyId;
        const preview = await fixture.client.history.preview({
          sessionId,
          historyId: prior.historyId,
          kind: "rollback",
          scope: "history",
          boundary: { position: "before", runId: prior.id },
        });
        await fixture.client.history.rollback(preview);
      };
      const client = fixture.createRuntimeClient(async (url, init) => {
        const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
        if (method === "runs.start") {
          starts++;
          if (timing === "during dispatch") await rewriteAgain();
        }
        const response = await fetch(url, init);
        if (method === "history.rollback" && timing === "before dispatch") {
          await rewriteAgain();
          await within(rewritten.promise, "seeing the other client's history before resending");
        }
        return response;
      });
      const web = openWebSession(client, sessionId);
      const unbind = bindAgentSession(
        web.agent.sessionDependencies(),
        () => client,
        sessionId,
        () => {},
      );
      const { view } = web.agent.dependencies;
      const stopView = view.subscribeSessions((sessions) => {
        const id = sessions[sessionId]?.view.session?.historyId;
        if (restored && id && id !== restored && id !== original.historyId) rewritten.resolve();
      });
      try {
        await expect.poll(() => Boolean(view.getSession(sessionId)?.actions)).toBe(true);
        const handedBack = vi.fn<typeof handBack>();
        const result = await web.agent.access.resendRunMessage(sessionId, original.runId, {
          handBack: handedBack,
        });
        if (timing === "before dispatch") {
          expect(starts).toBe(0);
          expect(result).toEqual({ status: "handedBack" });
        } else {
          expect(starts).toBe(1);
          expect(result).toMatchObject({
            status: "handedBack",
            refusal: { error: { data: { code: "history_changed" } } },
          });
        }
        expect(handedBack.mock.calls.map(([input]) => input)).toEqual([[{ kind: "text", text }]]);
        expect((await fixture.client.runs.list({ sessionId })).items).toEqual([]);
        expect(client.history.pendingRollbacks(sessionId)).toHaveLength(1);
      } finally {
        stopView();
        unbind();
        web.dispose();
        await client.close();
        await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
      }
    },
    30000,
  );

  it.each(["accepted", "retired"] as const)(
    "keeps the rollback draft until the regenerated opening is known to be %s",
    async (outcome) => {
      const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(session.card.session.id);
      const text = "Keep the original while checking the new opening";
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text }],
      });
      await awaitRun(fixture.client, started);
      const replaced = Promise.withResolvers<void>();
      const lost = Promise.withResolvers<void>();
      let sends = 0;
      let offline = false;
      const client = fixture.createRuntimeClient(async (url, init) => {
        const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
        if (method === "commands.get" && offline) throw new TypeError("lookup interrupted");
        const response = await fetch(url, init);
        if (method === "history.rollback") {
          await within(replaced.promise, "watching the new history");
        }
        if (method === "runs.start") {
          sends++;
          offline = true;
          await response.arrayBuffer();
          lost.resolve();
          throw new TypeError("lost the regenerated opening");
        }
        return response;
      });
      const web = openWebSession(client, sessionId);
      const unregister = web.agent.dependencies.sharedMaterial.register<SessionView>(
        "history",
        (_, view) => {
          const id = view.info.card.session.historyId;
          if (id !== started.historyId) replaced.resolve();
          return id;
        },
      );
      const unbind = bindAgentSession(
        web.agent.sessionDependencies(),
        () => client,
        sessionId,
        () => {},
      );
      try {
        await expect
          .poll(() => Boolean(web.agent.dependencies.view.getSession(sessionId)?.actions))
          .toBe(true);
        const { runtime } = web.agent.dependencies;
        const returned = vi.fn<typeof handBack>();
        const regenerated = web.agent.access.resendRunMessage(sessionId, started.runId, {
          handBack: returned,
        });
        await within(lost.promise, "losing the regenerated opening");
        const [unanswered] = runtime.resumeOpenings();
        await expect(unanswered?.opening).rejects.toThrow();
        expect(client.history.pendingRollbacks(sessionId)).toMatchObject([
          { intent: { kind: "rollback", historyId: started.historyId, handoff: true } },
        ]);

        const [replacement] = (await fixture.client.runs.list({ sessionId })).items;
        if (!replacement || replacement.id === started.runId) {
          throw new Error("missing regenerated Run");
        }
        await awaitRun(fixture.client, {
          sessionId,
          historyId: replacement.historyId,
          runId: replacement.id,
        });
        if (outcome === "retired") {
          await fixture.client.history.rollback(
            await fixture.client.history.preview({
              sessionId,
              historyId: replacement.historyId,
              kind: "rollback",
              scope: "history",
              boundary: { position: "beginning" },
            }),
          );
        }
        offline = false;
        runtime.resumeOpenings();
        const result = await within(regenerated, "the regenerated opening");
        if (outcome === "retired") {
          expect(result).toEqual({ status: "handedBack" });
          expect(returned.mock.calls.map(([input]) => input)).toEqual([[{ kind: "text", text }]]);
          expect(client.history.pendingRollbacks(sessionId)).toHaveLength(1);
          const acknowledge = returned.mock.calls[0]?.[2];
          if (!acknowledge) throw new Error("missing rollback handoff");
          acknowledge();
        } else {
          expect(result).toEqual({ status: "submitted" });
          expect(returned).not.toHaveBeenCalled();
        }
        expect(client.history.pendingRollbacks(sessionId)).toEqual([]);
        expect(sends).toBe(1);
      } finally {
        replaced.resolve();
        unbind();
        unregister();
        web.dispose();
        await client.close();
        await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
      }
    },
    30000,
  );

  it("shows an accepted but unapplied steer and its cancellation reason after a cold read", async () => {
    const gate = createProviderGate("E2E_CANCEL_STEER_OBSERVATION");
    fixture.providerGate = gate;
    const { client } = fixture;
    try {
      const session = await client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(session.card.session.id);
      const started = await client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: gate.marker }],
      });
      await within(gate.arrived.promise, "the steer delivery boundary");
      const steer = client.runs.steer({
        ...(await fixture.steerTarget(session.card.session, started.runId)),
        input: [{ kind: "text", text: "Instruction the model will never receive" }],
      });
      const accepted = await steer;
      const details = await client.runs.get(runKey(started));
      await client.runs.cancel({
        ...runKey(started),
        condition: details.run.actions.cancel.condition!,
      });
      await awaitRun(client, started);
      const evidence = await client.commands.get({ key: steer.idempotencyKey });
      expect(evidence.decision?.value).toEqual(accepted);
      const view = await client.sessions.snapshot({ sessionId });
      expect(view.items.inputs).toMatchObject([
        { delivery: { userItemId: accepted.userItemId, disposition: "notApplied" } },
      ]);
      expect(view.items.items.some((item) => item.id === accepted.userItemId)).toBe(false);
      const cold = openWebSession(client, sessionId);
      try {
        expect(await cold.agent.access.synchronizeRewrittenSessionView(sessionId)).toBe(true);
        const steers = cold.agent.dependencies.view
          .getCurrentView()
          .messages.filter((message) => message.id === accepted.userItemId);
        expect(steers).toMatchObject([
          {
            steer: {
              runId: started.runId,
              receipt: "accepted",
              application: "notApplied",
              reason: "cancelled",
            },
          },
        ]);
      } finally {
        cold.dispose();
      }
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30000);

  it("restores ordered user content and the provider's cited answer", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const question = "E2E_CITED_ANSWER report the measurement.";
    const reference = { label: "Lab note", text: "Use the second reading." };
    const instruction = "Compare it with the image above.";
    const run = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: await stageInput(fixture.client, [
        { kind: "text", text: question },
        { kind: "image", mime: pixel.mime, data: pixel.data },
        { kind: "reference", ...reference },
        { kind: "text", text: instruction },
      ]),
    });
    const events = await awaitRun(fixture.client, run);
    expect(events).toMatchObject({ outcome: { kind: "completed" } });
    const web = openWebSession(fixture.client, session.card.session.id);
    try {
      expect(await web.agent.access.synchronizeRewrittenSessionView(session.card.session.id)).toBe(
        true,
      );
      const { messages } = web.agent.dependencies.view.getCurrentView();
      expect(messages.find((message) => message.id === run.userItemId)?.blocks).toMatchObject([
        { kind: "text", text: question },
        { kind: "image", mime: pixel.mime, data: pixel.data },
        { kind: "reference", ...reference },
        { kind: "text", text: instruction },
      ]);
      const answer = messages.find(
        (message) => message.role === "assistant" && message.phase === "final",
      );
      expect(answer?.blocks).toMatchObject([
        {
          kind: "text",
          text: "Measured result.",
        },
        { kind: "reference", label: "Measurement", text: "https://example.org/report" },
      ]);
      const markdown = await readMarkdown(fixture.client, sessionId);
      expect(markdown).toContain("https://example.org/report");

      const messagesOnWire = await fixture.client.items.list(runKey(run)).autoPagingToArray();
      const reply = messagesOnWire.find(
        (item) =>
          item.kind === "assistant" && item.body.type === "message" && item.body.phase === "final",
      );
      if (reply?.body.type !== "message") throw new Error("missing the final answer");
      expect(reply.body.blocks).toContainEqual({
        kind: "link",
        label: "Measurement",
        url: "https://example.org/report",
      });
      const refused = await fixture.postRPC(
        "runs.start",
        { target: await fixture.startTarget(sessionId), input: reply.body.blocks },
        { commandKey: crypto.randomUUID() },
      );
      await expect(refused.json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params" } },
      });
      expect((await fixture.client.runs.list({ sessionId })).items.map(({ id }) => id)).toEqual([
        run.runId,
      ]);
    } finally {
      web.dispose();
    }
  }, 30_000);

  it("keeps the submitted message and failure beside their own run after a later run", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const original = "E2E_TRANSCRIPT_FAILURE answer this before the follow-up.";
    const gate = createProviderGate("E2E_TRANSCRIPT_FAILURE", { failure: 401 });
    const followUp = createProviderGate("E2E_LATER_REPLY");
    fixture.providerGate = gate;
    const web = openWebSession(fixture.client, session.card.session.id);
    try {
      const first = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: original }],
      });
      await within(gate.arrived.promise, "the first provider request");
      gate.release.resolve();
      const failed = await awaitRun(fixture.client, first);
      expect(failed).toMatchObject({ outcome: { kind: "failed" } });
      const failedReceipt = await fixture.client.runs
        .get({
          sessionId: session.card.session.id,
          historyId: session.card.session.historyId,
          runId: asRunId(first.runId),
        })
        .then(({ run }) => run);
      const failedSession = await fixture.client.sessions.list({ idPrefix: sessionId });
      expect(failedSession.items[0]).toMatchObject({
        lastRoot: {
          id: failedReceipt.id,
          ordinal: failedReceipt.ordinal,
          outcome: failedReceipt.outcome,
          inherited: false,
        },
      });

      expect(await web.agent.access.synchronizeRewrittenSessionView(session.card.session.id)).toBe(
        true,
      );
      const failedView = web.agent.dependencies.view.getCurrentView();
      const problems = ProblemPresentation.empty;
      expect(problems.displayed(session.card.session.id, failedView)).toBeNull();
      expect(
        problems.displayed(session.card.session.id, { ...failedView, messages: [] }),
      ).toMatchObject({
        kind: "run",
        runId: first.runId,
      });

      fixture.providerGate = followUp;
      const later = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "E2E_LATER_REPLY A separate follow-up request." }],
      });
      await within(followUp.arrived.promise, "the second provider request");
      const running = await fixture.client.sessions.get(sessionId);
      expect(running.card.activity).toBe("running");
      expect(running.card).toMatchObject({
        activeRootId: later.runId,
        lastRoot: {
          id: failedReceipt.id,
          ordinal: failedReceipt.ordinal,
          outcome: failedReceipt.outcome,
          inherited: false,
        },
      });
      followUp.release.resolve();
      const succeeded = await awaitRun(fixture.client, later);
      expect(succeeded).toMatchObject({ outcome: { kind: "completed" } });
      const completed = await fixture.client.runs
        .get({
          sessionId: session.card.session.id,
          historyId: session.card.session.historyId,
          runId: asRunId(later.runId),
        })
        .then(({ run }) => run);
      expect((await fixture.client.sessions.get(sessionId)).card).toMatchObject({
        lastRoot: {
          id: completed.id,
          ordinal: completed.ordinal,
          outcome: completed.outcome,
          inherited: false,
        },
      });
      expect(await web.agent.access.synchronizeRewrittenSessionView(session.card.session.id)).toBe(
        true,
      );
      const view = web.agent.dependencies.view.getCurrentView();
      const rows = buildTranscriptRows(view);
      const failedRows = rows.filter((row) => row.terminalRun?.outcome.type === "failed");
      expect(failedRows).toHaveLength(1);
      expect(failedRows[0]).toMatchObject({
        runOwner: { kind: "owned", runId: first.runId },
        message: { id: first.userItemId, blocks: [{ kind: "text", text: original }] },
        terminalRun: { worked: false },
      });
      const firstRunRows = rows.filter(
        (row) => row.runOwner.kind === "owned" && row.runOwner.runId === first.runId,
      );
      expect(firstRunRows.at(-1)).toBe(failedRows[0]);
      expect(rows.at(-1)?.terminalRun).toBeUndefined();
    } finally {
      gate.release.resolve();
      followUp.release.resolve();
      fixture.providerGate = undefined;
      web.dispose();
    }
  }, 30_000);

  it("keeps the newest Session opening when an older lookup returns first", async () => {
    const workspace = { path: fixture.root };
    const [current, older, newest] = await Promise.all([
      fixture.client.sessions.create({
        workspaceId: await fixture.resolveWorkspaceId(workspace.path),
        title: "Current selection",
      }),
      fixture.client.sessions.create({
        workspaceId: await fixture.resolveWorkspaceId(workspace.path),
        title: "Older link",
      }),
      fixture.client.sessions.create({
        workspaceId: await fixture.resolveWorkspaceId(workspace.path),
        title: "Newest link",
      }),
    ]);
    const holdLookup = () => ({
      issued: Promise.withResolvers<AbortSignal | null | undefined>(),
      release: Promise.withResolvers<void>(),
    });
    const olderLookup = holdLookup();
    const latestLookup = holdLookup();
    const reads = [olderLookup, latestLookup];
    let lookups = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "sessions.get") {
        return fetch(url, init);
      }
      const read = reads[lookups++];
      const response = await fetch(url, init);
      if (read) {
        read.issued.resolve(init?.signal);
        await read.release.promise;
      }
      return response;
    });
    const web = openWebSession(client, current.card.session.id);
    const { access } = web.agent;
    const lifetime = new AbortController();
    const pending: Promise<unknown>[] = [];
    try {
      const first = access.openExistingAgentSession(older.card.session.id, lifetime.signal);
      pending.push(first);
      const earlierRead = await within(olderLookup.issued.promise, "the older Session lookup");
      const second = access.openExistingAgentSession(newest.card.session.id, lifetime.signal);
      pending.push(second);
      await within(latestLookup.issued.promise, "the newest Session lookup");
      expect(await within(first, "settlement of the superseded lookup")).toBe("superseded");
      expect(access.getActiveSessionId()).toBe(current.card.session.id);
      expect(earlierRead?.aborted).toBe(true);
      olderLookup.release.resolve();
      latestLookup.release.resolve();
      expect(await within(second, "the newest Session opening")).toBe("opened");
      expect(access.getActiveSessionId()).toBe(newest.card.session.id);
      expect(access.getAgentSessionLifecycleSnapshot().openSessionIds).not.toContain(
        older.card.session.id,
      );
      expect(lookups).toBe(reads.length);
    } finally {
      lifetime.abort();
      for (const read of reads) {
        read.release.resolve();
      }
      await Promise.allSettled(pending);
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it("opens live notification targets without displacing newer Session selections", async () => {
    const [current, deleted, live, manual] = await Promise.all([
      fixture.client.sessions.create({ workspaceId: fixture.workspaceId, title: "Current" }),
      fixture.client.sessions.create({ workspaceId: fixture.workspaceId, title: "Deleted" }),
      fixture.client.sessions.create({ workspaceId: fixture.workspaceId, title: "Live target" }),
      fixture.client.sessions.create({ workspaceId: fixture.workspaceId, title: "Manual choice" }),
    ]);
    await fixture.client.sessions.delete(
      await fixture.deletionTarget(asSessionId(deleted.card.session.id)),
    );
    const firstRead = Promise.withResolvers<void>();
    const heldRead = Promise.withResolvers<AbortSignal | null | undefined>();
    const releaseHeldRead = Promise.withResolvers<void>();
    let targetReads = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "sessions.get") {
        return fetch(url, init);
      }
      const read = ++targetReads;
      const response = await fetch(url, init);
      if (read === 1) firstRead.resolve();
      if (read === 2) {
        heldRead.resolve(init?.signal);
        await releaseHeldRead.promise;
      }
      return response;
    });
    const web = openWebSession(client, current.card.session.id);
    const agent = web.agent.access;
    const native: { open?: (target: string) => void } = {};
    const notifier = createSystemNotifier({
      authorization: async () => "granted",
      requestAuthorization: async () => "granted",
      send: async () => true,
      onOpened: (listener) => {
        native.open = listener;
        return () => {
          native.open = undefined;
        };
      },
    });
    const stop = startSystemNotificationRouting(notifier, agent, async () => {});
    const opened = Promise.withResolvers<void>();
    const selected: string[] = [];
    const unsubscribe = agent.subscribeActiveSessionId((id) => {
      selected.push(id);
      if (id === live.card.session.id) opened.resolve();
    });
    try {
      if (!native.open) throw new Error("notification activation was not registered");
      native.open(deleted.card.session.id);
      expect(agent.getActiveSessionId()).toBe(current.card.session.id);
      await within(firstRead.promise, "the deleted Session lookup");
      native.open(live.card.session.id);
      const delayed = await within(heldRead.promise, "the live Session lookup");
      expect(agent.getActiveSessionId()).toBe(current.card.session.id);
      agent.selectAgentSession(manual.card.session.id);
      expect(delayed?.aborted).toBe(true);
      releaseHeldRead.resolve();
      native.open(live.card.session.id);
      await within(opened.promise, "the live notification target opening");
      expect(selected).toEqual([manual.card.session.id, live.card.session.id]);
      expect(agent.getAgentSessionLifecycleSnapshot().openSessionIds).not.toContain(
        deleted.card.session.id,
      );
      expect(targetReads).toBe(3);
    } finally {
      releaseHeldRead.resolve();
      unsubscribe();
      stop();
      notifier.dispose();
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it("commits the original input after its Session observer retires", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const dispatched = Promise.withResolvers<void>();
    const releaseDispatch = Promise.withResolvers<void>();
    let snapshots = 0;
    let starts = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "sessions.snapshot") snapshots++;
      if (method === "runs.start") {
        starts++;
        dispatched.resolve();
        await releaseDispatch.promise;
      }
      return fetch(url, init);
    });
    const web = openWebSession(client, sessionId);
    let unbind: (() => void) | undefined = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => {},
    );
    const { view } = web.agent.dependencies;
    try {
      const synchronize = view.getSession(sessionId)?.synchronize;
      if (!synchronize) throw new Error("Session is not bound");
      await expect(within(synchronize("after-live"), "original Session material")).resolves.toBe(
        true,
      );
      expect(snapshots).toBe(0);
      const entry = view.getSession(sessionId);
      if (!entry?.actions) throw new Error("Session did not become actionable");
      const text = "Keep the input submitted before retiring its observer.";
      const { events } = await watchCatalog(fixture.client, { topics: [{ name: "runs" }] });
      const input = [{ kind: "text" as const, text }];
      const opening = entry.actions.send(input);
      input[0]!.text = "Edited after sending.";
      input.push({ kind: "text", text: "Another draft." });
      expect(view.getSession(sessionId)?.view.messages.at(-1)?.blocks).toMatchObject([
        { kind: "text", text },
      ]);
      if (!opening) throw new Error("Session refused the submitted input");
      await within(dispatched.promise, "the original request before transmission");
      unbind();
      unbind = undefined;
      releaseDispatch.resolve();

      const accepted = await within(opening, "the original Run acceptance");
      if (accepted.status !== "accepted") {
        throw new Error(`original input settled as ${accepted.status}`);
      }
      const runId = asRunId(accepted.runId);
      const finished = await observeInvalidation(
        events,
        "the original Run to finish",
        async (event) => {
          if (event.topic.name !== "runs") return;
          const run = await fixture.client.runs
            .get({
              sessionId: session.card.session.id,
              historyId: session.card.session.historyId,
              runId: runId,
            })
            .then(({ run }) => run);
          if (run.status === "finished") return run;
        },
      );
      expect(finished.outcome?.kind).toBe("completed");
      const items = await fixture.client.items
        .list({ sessionId, historyId: session.card.session.historyId, runId })
        .autoPagingToArray();
      expect(starts).toBe(1);
      expect(items.filter(({ kind }) => kind === "user")).toMatchObject([
        { id: accepted.userItemId, body: { type: "message", blocks: [{ kind: "text", text }] } },
      ]);
    } finally {
      releaseDispatch.resolve();
      unbind?.();
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it.each(["another window", "this window"] as const)(
    "keeps the pending message on its own row when %s opens the next Run before the reply",
    async (sender) => {
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "Two windows",
      });
      const sessionId = asSessionId(session.card.session.id);
      const input = [{ kind: "text" as const, text: "A question both windows can ask." }];
      const ready = Promise.withResolvers<string>();
      const release = Promise.withResolvers<void>();
      const other = sender === "another window";
      const methods: string[] = [];
      const client = fixture.createRuntimeClient(async (url, init) => {
        const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
        if (
          method?.startsWith("sessions.") ||
          method === "commands.get" ||
          method === "runs.start"
        ) {
          methods.push(method);
        }
        if (method !== "runs.start") return fetch(url, init);
        const key = rpcCommandKey(init?.body);
        if (!key) throw new Error("missing Start command key");
        if (other) {
          ready.resolve(key);
          await release.promise;
          return fetch(url, init);
        }
        const response = await fetch(url, init);
        const body = await response.arrayBuffer();
        ready.resolve(key);
        await release.promise;
        return new Response(body, { status: response.status, headers: response.headers });
      });
      const web = openWebSession(client, sessionId);
      const unbind = bindAgentSession(
        web.agent.sessionDependencies(),
        () => client,
        sessionId,
        () => {},
      );
      const { view } = web.agent.dependencies;
      const entry = () => view.getSession(sessionId);
      const users = () => view.getCurrentView().messages.filter(({ role }) => role === "user");
      try {
        await expect.poll(() => selectInputTarget(entry()).kind).toBe("start");
        const sent = entry()?.actions?.send(input);
        if (!sent) throw new Error("the message did not leave this window");
        void sent.catch(() => {});
        const row = users()[0]?.localId;
        expect(row).toBeTruthy();
        const key = await within(ready.promise, "the opening held at the HTTP boundary");
        if (other) {
          await fixture.client.runs.start({ target: await fixture.startTarget(sessionId), input });
        }
        const [run] = (await fixture.client.runs.list({ sessionId })).items;
        if (!run?.openingItemId) throw new Error("Runtime has no opening to publish");
        await expect.poll(() => entry()?.view.runsById.get(run.id)?.status).toBe("finished");
        expect(JSON.stringify(run)).not.toContain(key);
        const digest = await openingKeyDigest(key);
        expect(run.openingKeyDigest === digest).toBe(!other);
        const published = users().find(({ id }) => id === run.openingItemId);
        expect(published?.runId).toBe(run.id);
        expect(published?.localId).toBe(other ? undefined : row);
        if (other) {
          expect(users()).toHaveLength(2);
          expect(users().at(-1)).toMatchObject({ runId: null, localId: row });
          expect(selectInputTarget(entry()).kind).toBe("blocked");
        } else {
          expect(users()).toHaveLength(1);
        }
        release.resolve();
        if (other) {
          await expect(sent).rejects.toMatchObject({ data: { code: "condition_stale" } });
        } else {
          await expect(sent).resolves.toMatchObject({ status: "accepted", runId: run.id });
        }
        await expect.poll(() => users().length).toBe(1);
        expect(users()[0]?.id).toBe(run.openingItemId);
        expect(users()[0]?.localId).toBe(other ? undefined : row);
        expect(methods).toEqual(["sessions.watch", "runs.start"]);
      } finally {
        release.resolve();
        unbind();
        web.dispose();
        await client.close();
      }
    },
    30_000,
  );

  it.each(["receipt", "change"] as const)(
    "publishes one answer lifecycle when the %s arrives first",
    async (first) => {
      const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(session.card.session.id);
      const opening = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "E2E_HITL ask before continuing." }],
      });
      const rootRunId = asRunId(opening.runId);
      const set = await waitingSet(fixture.client, opening);
      const [question] = set.requests;
      if (question?.kind !== "question") throw new Error("Runtime did not park the question");

      const dispatching = Promise.withResolvers<string>();
      const releaseDispatch = Promise.withResolvers<void>();
      const releaseSecond = Promise.withResolvers<void>();
      const accepted = Promise.withResolvers<void>();
      let resumeRequests = 0;
      const client = fixture.createRuntimeClient(async (url, init) => {
        const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
        if (method === "sessions.watch" && first === "receipt") {
          return holdSessionChanges(await fetch(url, init), () =>
            resumeRequests ? releaseSecond.promise : undefined,
          );
        }
        if (method !== "runs.respond") return fetch(url, init);
        resumeRequests++;
        const key = rpcCommandKey(init?.body);
        if (!key) throw new Error("missing answer command key");
        dispatching.resolve(key);
        await releaseDispatch.promise;
        const response = await fetch(url, init);
        const body = await response.arrayBuffer();
        if (first === "change") await releaseSecond.promise;
        return new Response(body, { status: response.status, headers: response.headers });
      });

      const web = openWebSession(client, sessionId);
      const unbind = bindAgentSession(
        web.agent.sessionDependencies(),
        () => client,
        sessionId,
        () => {},
      );
      const { answers, view } = web.agent.dependencies;
      const finished = Promise.withResolvers<void>();
      const stopView = view.subscribeSessions((sessions) => {
        if (sessions[sessionId]?.view.runsById.get(rootRunId)?.status === "finished") {
          finished.resolve();
        }
      });
      const states: string[] = [];
      const stopResponse = answers.subscribe(() => {
        const state = answers.state(question);
        states.push(state);
        if (state === "accepted") accepted.resolve();
      });
      try {
        const synchronize = view.getSession(sessionId)?.synchronize;
        if (!synchronize) throw new Error("Session is not bound");
        await expect(within(synchronize("after-live"), "waiting Session material")).resolves.toBe(
          true,
        );
        expect(selectInputTarget(view.getSession(sessionId))).toEqual({
          kind: "blocked",
          reason: "run_waiting",
        });
        expect(
          submitAgentInput(web.agent.dependencies, sessionId, [{ kind: "text", text: "Steer" }]),
        ).toBeNull();
        const respond = (text: string) =>
          answers.stage(question, answerText(set, text).answers[0]!);
        expect(respond("Original answer")).toBe(true);
        const key = await within(dispatching.promise, "the original answer dispatch");
        const receipt = web.agent.sessionDependencies().runOpenings.sent(key)?.answered;
        if (!receipt) throw new Error("missing in-flight response");
        expect(states).toEqual(["pending"]);
        expect(respond("Replacement answer")).toBe(false);
        releaseDispatch.resolve();
        if (first === "receipt") {
          await within(accepted.promise, "showing the answer acceptance");
          expect(states).toEqual(["pending", "accepted"]);
        } else {
          await within(finished.promise, "seeing the resumed Run settle before the receipt");
          expect(states).toEqual(["pending", "settled"]);
        }
        releaseSecond.resolve();
        await expect(
          within(receipt, "receiving the original answer receipt"),
        ).resolves.toMatchObject({
          status: "accepted",
          runId: rootRunId,
        });
        await within(finished.promise, "the resumed Run settling");
        expect(resumeRequests).toBe(1);
        const answered = await client.items.get({
          ...sessionKey(opening),
          itemId: question.itemId,
        });
        expect(answered).toMatchObject({
          kind: "question",
          state: "settled",
          body: {
            type: "question",
            resolution: { decision: "answer", values: [{ text: "Original answer" }] },
          },
        });
        await expect(client.requests.list({ sessionId })).resolves.toMatchObject({ items: [] });
        expect(states).toEqual(
          first === "receipt" ? ["pending", "accepted", "settled"] : ["pending", "settled"],
        );
      } finally {
        releaseDispatch.resolve();
        releaseSecond.resolve();
        stopResponse();
        stopView();
        unbind();
        web.dispose();
        await client.close();
      }
    },
    30_000,
  );

  it.each([
    { settlement: "refresh", first: "receipt" },
    { settlement: "refresh", first: "watch" },
    { settlement: "explicit retry", first: "receipt" },
  ])(
    "settles a lost Start once by $settlement with the $first first",
    async ({ settlement, first: delivered }) => {
      const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(session.card.session.id);
      let loseAcknowledgement = true;
      const releaseWatch = Promise.withResolvers<void>();
      const reads: string[] = [];
      let starts = 0;
      let runFinished = false;
      const client = fixture.createRuntimeClient(async (url, init) => {
        const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
        if (method === "sessions.snapshot" || method === "sessions.watch") reads.push(method);
        if (method === "runs.start") starts++;
        if (method === "commands.get" && runFinished && loseAcknowledgement) {
          throw new TypeError("the original acceptance read was interrupted");
        }
        const response = await fetch(url, init);
        if (method === "sessions.watch") {
          return holdSessionChanges(response, () => (starts ? releaseWatch.promise : undefined));
        }
        if (method === "runs.start" && loseAcknowledgement) {
          await response.arrayBuffer();
          runFinished = true;
          throw new TypeError("the original Start response was interrupted");
        }
        return response;
      });
      const web = openWebSession(client, sessionId);
      const unbind = bindAgentSession(
        web.agent.sessionDependencies(),
        () => client,
        sessionId,
        () => {},
      );
      try {
        const view = web.agent.dependencies.view;
        const entry = view.getSession(sessionId);
        if (!entry?.synchronize) throw new Error("Session is not bound");
        await expect(
          within(entry.synchronize("after-live"), "initial Session material"),
        ).resolves.toBe(true);
        const original = client.runs.start({
          target: await fixture.startTarget(sessionId),
          input: [{ kind: "text", text: "Complete this Start with a lost reply." }],
        });
        await expect(original).rejects.toThrow();
        const [first] = (await fixture.client.runs.list({ sessionId })).items;
        if (!first) throw new Error("acknowledgement loss discarded the Run");
        await awaitRun(fixture.client, { sessionId, historyId: first.historyId, runId: first.id });
        if (delivered === "watch") {
          releaseWatch.resolve();
          await expect
            .poll(() => view.getSession(sessionId)?.view.runsById.get(first.id)?.status)
            .toBe("finished");
        }
        await expect(
          within(entry.synchronize("after-live"), "the unconfirmed command"),
        ).resolves.toBe(true);
        const projected = view.getSession(sessionId);
        const pending = projected?.openingCommands[0];
        if (!projected?.actions) throw new Error("Session is not actionable");
        if (!pending) throw new Error("the original Start was not offered for recovery");
        expect(pending).toMatchObject({
          idempotencyKey: original.idempotencyKey,
          operation: "start",
          receipt: "unknown",
        });
        const users = projected.view.messages.filter(({ role }) => role === "user");
        expect(users).toHaveLength(1);
        if (delivered === "watch") {
          expect(users[0]?.id).toBe(first.openingItemId);
        } else {
          expect(users[0]?.runId).toBeNull();
        }
        loseAcknowledgement = false;
        if (settlement === "explicit retry") {
          const retry = projected.actions.retryOpening(pending);
          if (!retry) throw new Error("the current original Start could not be retried");
          await expect(within(retry, "the original Start retry")).resolves.toMatchObject({
            status: "accepted",
            sessionId,
          });
        }
        await expect(
          within(entry.synchronize("after-live"), "the confirmed original command"),
        ).resolves.toBe(true);
        expect(view.getSession(sessionId)?.openingCommands).toEqual([]);
        const staleRetry = projected.actions.retryOpening(pending);
        expect(staleRetry).toBeNull();
        expect(view.getSession(sessionId)?.view.runsById.has(first.id)).toBe(delivered === "watch");
        expect(reads).toEqual(["sessions.watch"]);
        releaseWatch.resolve();
        await expect
          .poll(() => view.getSession(sessionId)?.view.runsById.get(first.id)?.status)
          .toBe("finished");
        expect(
          view.getSession(sessionId)?.view.messages.map(({ role, runId }) => ({ role, runId })),
        ).toEqual([
          { role: "user", runId: first.id },
          { role: "assistant", runId: first.id },
        ]);
        expect(selectInputTarget(view.getSession(sessionId)).kind).toBe("start");
        expect(starts).toBe(1);
        const runs = await fixture.client.runs.list({ sessionId });
        expect(runs.items).toHaveLength(1);
        expect(runs.items[0]?.status).toBe("finished");
      } finally {
        releaseWatch.resolve();
        unbind();
        web.dispose();
        await client.close();
      }
    },
    30_000,
  );

  it.each([
    { method: "runs.start", recovery: "refresh" },
    { method: "runs.start", recovery: "retry" },
    { method: "runs.steer", recovery: "refresh" },
    { method: "runs.steer", recovery: "retry" },
  ])(
    "settles $method as retired on $recovery after its history was removed",
    async ({ method, recovery }) => {
      const steering = method === "runs.steer";
      const gate = createProviderGate("E2E_REMOVE_PENDING_INPUT");
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "Retire an acknowledged input",
      });
      const { id: sessionId, historyId } = session.card.session;
      let unavailable = true;
      let sends = 0;
      const client = fixture.createRuntimeClient(async (url, init) => {
        const request = new Headers(init?.headers).get(HTTP_HEADERS.method);
        if (request === "commands.get" && unavailable) {
          throw new TypeError("receipt lookup unavailable");
        }
        if (request !== method) return fetch(url, init);
        sends++;
        const response = await fetch(url, init);
        await response.arrayBuffer();
        throw new TypeError("lost input acknowledgement");
      });
      const web = openWebSession(client, sessionId);
      const { view } = web.agent.dependencies;
      const replaced = Promise.withResolvers<void>();
      const unsubscribe = view.subscribeSessions((sessions) => {
        const entry = sessions[sessionId];
        if (entry?.actions && entry.view.session?.historyId !== historyId) replaced.resolve();
      });
      let unbind: (() => void) | undefined;
      try {
        if (steering) {
          fixture.providerGate = gate;
          await fixture.client.runs.start({
            target: await fixture.startTarget(asSessionId(sessionId)),
            input: [{ kind: "text", text: gate.marker }],
          });
          await within(gate.arrived.promise, "the turn to supplement");
        }
        unbind = bindAgentSession(
          web.agent.sessionDependencies(),
          () => client,
          sessionId,
          () => {},
        );
        const entry = () => view.getSession(sessionId);
        await expect.poll(() => selectInputTarget(entry()).kind).toBe(steering ? "steer" : "start");
        const input = [{ kind: "text" as const, text: "Do not replay this after rollback." }];
        const pending = await submitAgentInput(web.agent.dependencies, sessionId, input);
        if (pending?.status !== "unknown") throw new Error("the reply should be unavailable");
        const { key, receipt } = await fixture.client.commands.get({ key: pending.idempotencyKey });
        const runId = receipt?.refs.find((ref) => ref.type === "Run")?.id;
        const userItemId = receipt?.refs.find((ref) => ref.type === "Item")?.id;
        if (!runId || !userItemId) throw new Error("missing admitted input");
        expect(key).toBe(pending.idempotencyKey);
        gate.release.resolve();
        await awaitRun(fixture.client, { sessionId, historyId, runId });
        const review = await fixture.client.history.preview({
          sessionId,
          historyId,
          kind: "rollback",
          scope: "history",
          boundary: { position: "beginning" },
        });
        await fixture.client.history.rollback(review);
        await within(replaced.promise, "the replacement history");
        await expect(fixture.client.commands.get({ key })).resolves.toMatchObject({
          state: "accepted",
          outcome: "done",
          body: { state: "expired" },
        });

        const staleSteer = entry()?.view.messages.find(
          (message) => message.steer?.delivery === "unknown",
        );
        const retired = { status: "retired", sessionId, historyId, runId, userItemId };
        unavailable = false;
        if (recovery === "retry") {
          const [command] = await client.runs.recoverCommands(undefined, sessionId);
          if (command?.observation.type !== "recorded") throw new Error("missing recorded input");
          expect(command.observation.admission).toEqual(retired);
          const replay = command.retry();
          expect(replay.idempotencyKey).toBe(key);
          await expect(replay).rejects.toMatchObject({
            code: "result_unavailable",
            receipt: { key, method },
            admission: retired,
          });
          await expect(within(pending.recover(), "the original input retry")).resolves.toEqual(
            retired,
          );
        } else {
          await expect(entry()?.synchronize?.("after-live")).resolves.toBe(true);
        }
        await expect(within(pending.answered, "the final input receipt")).resolves.toEqual(retired);
        await expect(entry()?.synchronize?.("after-live")).resolves.toBe(true);
        expect(entry()?.view.runsById.size).toBe(0);
        expect(entry()?.openingCommands).toEqual([]);
        expect(selectInputTarget(entry()).kind).toBe("start");
        if (steering) {
          if (!staleSteer) throw new Error("missing unresolved steering message");
          expect(retrySteerInput(web.agent.dependencies, staleSteer.id)).toBe(false);
          expect(entry()?.view.messages).toMatchObject([
            { role: "user", runId: null, blocks: input, steer: { runId, receipt: "retired" } },
          ]);
          expect(entry()?.view.messages[0]?.id).not.toBe(userItemId);
        } else {
          expect(entry()?.view.messages).toEqual([]);
        }
        expect(sends).toBe(1);
        await expect(client.runs.recoverCommands()).resolves.toEqual([]);
        expect((await fixture.client.runs.list({ sessionId })).items).toEqual([]);
      } finally {
        gate.release.resolve();
        fixture.providerGate = undefined;
        unsubscribe();
        unbind?.();
        web.dispose();
        await client.close();
        await fixture.client.sessions.delete(await fixture.deletionTarget(asSessionId(sessionId)));
      }
    },
    30_000,
  );

  it.each([
    { scenario: "keeps applied input in the coherent transcript", retire: false },
    { scenario: "retains a retired receipt outside the transcript", retire: true },
  ])(
    "$scenario after a pending Steer settles",
    async ({ retire }) => {
      const gate = createProviderGate("E2E_STEER_RECOVERY");
      fixture.providerGate = gate;
      const mutationStorage = new MemoryMutationStorage();
      const reachedDispatch = Promise.withResolvers<void>();
      const allowDispatch = Promise.withResolvers<void>();
      const dispatch = Promise.withResolvers<Response>();
      const allowAcknowledgement = Promise.withResolvers<void>();
      const openClient = (transportFetch: typeof fetch) =>
        createFlameClient(
          createHttpTransport({
            baseUrl: fixture.baseUrl,
            localToken: fixture.localToken,
            fetch: transportFetch,
          }),
          {
            capabilities: () => fixture.discovery,
            mutationStorage,
          },
        );
      const original = openClient(async (input, init) => {
        if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "runs.steer") {
          return fetch(input, init);
        }
        reachedDispatch.resolve();
        await allowDispatch.promise;
        const response = await fetch(input, init);
        dispatch.resolve(response);
        await allowAcknowledgement.promise;
        return response;
      });
      try {
        const session = await fixture.client.sessions.create({
          title: "Steer recovery ordering",
          workspaceId: fixture.workspaceId,
        });
        const sessionId = asSessionId(session.card.session.id);
        const opening = await fixture.client.runs.start({
          target: await fixture.startTarget(sessionId),
          input: [{ kind: "text", text: "E2E_STEER_RECOVERY hold the provider boundary." }],
        });
        await within(gate.arrived.promise, "the held provider request");
        const runId = asRunId(opening.runId);
        const instruction = "Apply this instruction while the Session is loading.";
        const submitted = original.runs.steer({
          ...(await fixture.steerTarget(session.card.session, runId)),
          input: [{ kind: "text", text: instruction }],
        });
        void submitted.catch(() => {});
        await within(reachedDispatch.promise, "the held Steer dispatch");
        const events = awaitRun(fixture.client, opening);
        void events.catch(() => {});
        async function finishSteer() {
          allowDispatch.resolve();
          expect((await within(dispatch.promise, "the Runtime Steer acknowledgement")).ok).toBe(
            true,
          );
          gate.release.resolve();
          const finished = await within(events, "the original Run finishing");
          expect(finished).toMatchObject({ status: "finished" });
          if (retire) {
            await fixture.client.history.rollback(
              await fixture.client.history.preview({
                sessionId: sessionId,
                historyId: session.card.session.historyId,
                kind: "rollback",
                scope: "history",
                boundary: { position: "beginning" },
              }),
            );
          }
        }
        let settlement: Promise<void> | undefined;
        const settle = () => (settlement ??= finishSteer());
        let snapshots = 0;
        const recovering = openClient(async (input, init) => {
          const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
          if (method === "commands.get") await settle();
          const response = await fetch(input, init);
          if (method === "sessions.snapshot") {
            snapshots++;
            await settle();
          }
          return response;
        });
        const web = openWebSession(recovering, session.card.session.id);
        try {
          expect(mutationStorage.size).toBe(1);
          await expect(
            web.agent.access.synchronizeRewrittenSessionView(session.card.session.id),
          ).resolves.toBe(true);
          const proof = await fixture.client.commands.get({ key: submitted.idempotencyKey });
          const userItemId = proof.receipt?.refs.find((ref) => ref.type === "Item")?.id;
          if (!userItemId || proof.state !== "accepted" || proof.receipt?.method !== "runs.steer") {
            throw new Error("missing committed steering identity");
          }
          const view = web.agent.dependencies.view.getCurrentView();
          if (retire) {
            expect(view.runsById.has(runId)).toBe(false);
            expect(view.messages).toEqual([
              expect.objectContaining({
                role: "user",
                runId: null,
                steer: { runId, receipt: "retired" },
              }),
            ]);
            expect(view.messages[0]?.id).not.toBe(userItemId);
          } else {
            expect(view.runsById.get(runId)?.status).toBe("finished");
            const applied = view.messages.findIndex((message) => message.id === userItemId);
            const answer = view.messages.findLastIndex((message) => message.phase === "final");
            expect(applied).toBeGreaterThanOrEqual(0);
            expect(view.messages[applied]).toMatchObject({
              runId,
              steer: { runId, receipt: "accepted" },
            });
            expect(answer).toBeGreaterThan(applied);
          }
          expect(snapshots).toBe(1);
          expect(mutationStorage.size).toBe(0);
          allowAcknowledgement.resolve();
          await expect(submitted).resolves.toMatchObject({
            origin: "steer",
            rootRunId: runId,
            userItemId,
          });
        } finally {
          web.dispose();
          await recovering.close();
        }
      } finally {
        allowDispatch.resolve();
        allowAcknowledgement.resolve();
        gate.release.resolve();
        fixture.providerGate = undefined;
        await original.close();
      }
    },
    30_000,
  );
});
