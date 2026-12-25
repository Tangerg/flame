import { once } from "node:events";
import { createServer } from "node:net";
import { stageInput } from "@/features/agent/adapters/runtimeContent";
import { describe, expect, it, vi } from "vitest";
import {
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
} from "@flame/runtime-client";
import { HTTP_HEADERS, type SessionView } from "@flame/runtime-client/wire";
import { pixel, readMarkdown } from "./transfer";
import { bindAgentSession } from "@/features/agent/adapters/agentSessionBinding";
import { selectInputTarget } from "@/features/agent/application/input/inputTarget";
import { submitAgentInput } from "@/features/agent/application/input/submitAgentInput";
import {
  buildTranscriptRows,
  EMPTY_TRANSCRIPT_ROW_CACHE,
} from "@/features/agent/application/conversation/transcriptRows";
import { ProblemPresentation } from "@/features/agent/application/view/problemPresentation";
import { type AgentAccess } from "@/features/agent/public/agent";
import { DraftContent } from "@/features/composer/domain/draft";
import { createSystemNotifier } from "@/features/notifications/systemNotifier";
import { startSystemNotificationRouting } from "@/features/notifications/systemNotificationRouting";
import { createProviderGate } from "./fakeProvider";
import { useRuntimeFixture } from "./fixture";
import { MemoryMutationStorage } from "./mutationStorage";
import {
  awaitRun,
  observeInvalidation,
  providerTarget,
  watchCatalog,
  within,
  runKey,
  waitingSet,
  sessionKey,
  answerText,
} from "./observation";
import { transformSSE } from "./transportFaults";
import { openWebConversation, openWebSession, sendWebInput } from "./webSessionFixture";

const handBack: Parameters<AgentAccess["resendRunMessage"]>[2]["handBack"] = () => {
  throw new Error("the message was handed back");
};

describe("Web agent Session recovery over Runtime HTTP", () => {
  const fixture = useRuntimeFixture("agent-session-recovery", {
    packages: ["providers", "trajectory", "goals"],
  });

  it("does not hold the session or charge a physical attempt after a proven failed dial", async () => {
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
      expect(await fixture.client.runs.get(run)).toMatchObject({ steps: 0, localCallsUsed: 0 });
      expect((await fixture.client.sessions.get(sessionId)).current.start.allowed).toBe(true);
      await fixture.killRuntimeProcess();
      await fixture.startRuntimeProcess();
      const calls = await fixture.client.invocations.list(run).autoPagingToArray();
      expect(calls).toMatchObject([{ state: "failed" }]);
      const attempts = await fixture.client.invocations
        .attempts({ callId: calls[0]!.id })
        .autoPagingToArray();
      expect(attempts).toEqual([]);
      expect((await fixture.client.sessions.get(sessionId)).current.start.allowed).toBe(true);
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
    expect(detail).toMatchObject({ localCallsUsed: 1, usage: { completeness: "unknown" } });
    const calls = await client.invocations.list(runKey(started)).autoPagingToArray();
    expect(calls).toMatchObject([{ state: "failed" }]);
    const callId = calls[0]!.id;
    const attempts = await client.invocations.attempts({ callId }).autoPagingToArray();
    expect(attempts).toMatchObject([{ state: "unknown", callId }]);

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
    };
    const summary = await readCLI(["runs", "ls", "--session", sessionId]);
    expect(summary).toMatchObject({ items: [expected] });
    expect(summary).not.toHaveProperty("items.0.usage");
    const snapshot = await readCLI(["sessions", "show", sessionId]);
    expect(snapshot).toMatchObject({ runs: [expected] });
    expect(snapshot).toHaveProperty("runs.0.usage", {
      ...detail.usage,
      steps: detail.steps,
      activeMs: detail.activeMs,
    });

    expect((await client.sessions.get(sessionId)).current).toMatchObject({
      unresolved: [],
      start: { allowed: true },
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
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      const response = await fetch(url, init);
      if (method === "runs.cancel") await releaseReceipt.promise;
      return response;
    });
    const web = await openWebConversation(fixture.baseUrl, client, sessionId);
    const { store } = web.agent.projection;
    const live = Promise.withResolvers<void>();
    const retired = Promise.withResolvers<void>();
    const unsubscribe = store.subscribe(({ sessions }) => {
      const entry = sessions[sessionId];
      if (!entry) return;
      const preview = entry.previews.find(({ text }) => text === textChunks.join(""));
      if (preview && entry.view.runsById.get(preview.runId)?.status === "running") live.resolve();
      if (
        entry.previews.length === 0 &&
        [...entry.view.runsById.values()].some((run) => run.status === "finished")
      )
        retired.resolve();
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
    let line: "open" | "down" | "back" = "open";
    const client = fixture.createRuntimeClient(async (url, init) => {
      if (line === "down") throw new TypeError("no connection");
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "commands.get") await reading.promise;
      const response = await fetch(url, init);
      if (method === "inputs.list" && line === "back") {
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
      if ([...(runsById?.values() ?? [])].some(({ status }) => status === "running"))
        shown.resolve();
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

  it("freezes the actions during a superseded read and applies title changes without another detail read", async () => {
    // An untitled Session can receive a generated title after the Run finishes.
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Original title",
    });
    const sessionId = asSessionId(session.card.session.id);
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "Keep this transcript" }],
    });
    await awaitRun(fixture.client, started);
    const reads: string[] = [];
    const held = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method) ?? "";
      reads.push(method);
      const response = await fetch(url, init);
      if (method === "runs.get" && reads.filter((m) => m === method).length === 1) {
        held.resolve();
        await release.promise;
      }
      return response;
    });
    const web = openWebSession(client, sessionId);
    const unregister = web.agent.dependencies.sharedMaterial.register<SessionView>(
      "title",
      (_, material) => material.info.card.session.title,
    );
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => {},
    );
    const entry = () => web.agent.dependencies.view.getSession(sessionId);
    try {
      await within(held.promise, "held run detail");
      expect(entry()?.actions).toBeNull();
      const rename = async (title: string) => {
        const current = await fixture.client.sessions.get(sessionId);
        await fixture.client.sessions.update({
          sessionId,
          version: current.card.session.version,
          title,
        });
        await expect.poll(() => entry()?.view.shared.title).toBe(title);
        await expect.poll(() => Boolean(entry()?.actions)).toBe(true);
      };
      await rename("Superseding the held read");
      release.resolve();
      const before = reads.length;
      await rename("Only the title changed");
      expect(reads.slice(before)).toEqual([]);
      expect(entry()?.view.messages.some((message) => message.runId === started.runId)).toBe(true);
    } finally {
      release.resolve();
      unbind();
      unregister();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30000);

  it("rebuilds a mounted Session after a duplicate and a missing batch, and bounds consecutive gaps", async () => {
    const { sessions } = fixture.client;
    const session = await sessions.create({ workspaceId: fixture.workspaceId, title: "Initial" });
    const sessionId = asSessionId(session.card.session.id);
    const skipped = [Promise.withResolvers<void>(), Promise.withResolvers<void>()];
    const rebuilding = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const reported = Promise.withResolvers<void>();
    let openings = 0;
    let disconnects = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "sessions.watch") return response;
      const stream = ++openings;
      if (stream === 2) {
        rebuilding.resolve();
        await release.promise;
      }
      return transformSSE(response, (frame) => {
        if (!frame.includes("session.change")) return frame;
        if (frame.includes("duplicate batch")) return frame + frame;
        if (frame.includes("missing batch")) {
          skipped[stream - 1]!.resolve();
          return "";
        }
        return frame;
      });
    });
    const web = openWebSession(client, sessionId, ({ level }) => {
      if (level === "error") reported.resolve();
    });
    const projected: (string | undefined)[] = [];
    const unregister = web.agent.dependencies.sharedMaterial.register<SessionView>(
      "title",
      (_, view) => {
        const title = view.info.card.session.title;
        projected.push(title);
        return title;
      },
    );
    const entry = () => web.agent.dependencies.view.getSession(sessionId);
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => {
        disconnects++;
      },
    );
    const rename = async (title: string) => {
      const current = await sessions.get(sessionId);
      await sessions.update({ sessionId, version: current.card.session.version, title });
    };
    try {
      await expect.poll(() => Boolean(entry()?.actions)).toBe(true);
      const original = entry()!.actions!;
      await rename("duplicate batch");
      await expect.poll(() => entry()?.view.shared.title).toBe("duplicate batch");
      await rename("missing batch one");
      await within(skipped[0]!.promise, "first lost Session change");
      await rename("new baseline");
      await within(rebuilding.promise, "replacement snapshot without navigating away");
      expect(entry()?.actions).toBeNull();
      expect(web.agent.projection.store.getState().sessions[sessionId]?.previews).toEqual([]);
      expect(selectInputTarget(entry())).toEqual({ kind: "blocked" });
      expect(projected).toEqual(["Initial", "duplicate batch"]);
      release.resolve();
      await expect.poll(() => entry()?.view.shared.title).toBe("new baseline");
      const { historyId, condition } = await fixture.startTarget(sessionId);
      expect(selectInputTarget(entry())).toEqual({ kind: "start", historyId, condition });
      expect(original.send([{ kind: "text", text: "Retired window" }])).toBeNull();
      expect(entry()?.actions).not.toBe(original);
      await rename("missing batch two");
      await within(skipped[1]!.promise, "second lost Session change");
      await rename("unsafe patch");
      await within(reported.promise, "bounded recovery diagnostic");
      expect(entry()?.actions).toBeNull();
      expect(projected).toEqual(["Initial", "duplicate batch", "new baseline"]);
      expect(openings).toBe(2);
      expect(disconnects).toBe(0);
      expect((await fixture.client.runs.list({ sessionId })).items).toEqual([]);
    } finally {
      release.resolve();
      unbind();
      unregister();
      web.dispose();
      await client.close();
    }
  });

  it("never publishes a queued watch batch behind a newer authoritative read", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const queued = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const following = Promise.withResolvers<void>();
    const projected = Promise.withResolvers<string | undefined>();
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (
        new Headers(init?.headers).get(HTTP_HEADERS.method) !== "sessions.watch" ||
        !response.body
      )
        return response;
      return transformSSE(response, async (frame) => {
        if (frame.includes("queued title")) {
          queued.resolve();
          await release.promise;
        }
        if (frame.includes("newer title")) await following.promise;
        return frame;
      });
    });
    const web = openWebSession(client, sessionId);
    let released = false;
    const unregister = web.agent.dependencies.sharedMaterial.register<SessionView>(
      "title",
      (_, view) => {
        const title = view.info.card.session.title;
        if (released) projected.resolve(title);
        return title;
      },
    );
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => {},
    );
    const entry = () => web.agent.dependencies.view.getSession(sessionId);
    const rename = async (title: string) => {
      const current = await fixture.client.sessions.get(sessionId);
      await fixture.client.sessions.update({
        sessionId,
        version: current.card.session.version,
        title,
      });
    };
    try {
      await expect.poll(() => Boolean(entry()?.actions)).toBe(true);
      await rename("queued title");
      await within(queued.promise, "the earlier change reaching the transport");
      await rename("newer title");
      expect(await entry()?.synchronize?.("after-live")).toBe(true);
      expect(entry()?.view.shared.title).toBe("newer title");
      released = true;
      release.resolve();
      expect(await within(projected.promise, "reconciling the delayed change")).toBe("newer title");
      following.resolve();
      await rename("still observing");
      await expect.poll(() => entry()?.view.shared.title).toBe("still observing");
    } finally {
      release.resolve();
      following.resolve();
      unbind();
      unregister();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30000);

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
      if (method !== "sessions.watch" || rewriting || !response.body) return response;
      const delayed = new TransformStream<Uint8Array, Uint8Array>({
        async transform(chunk, controller) {
          if (rewriting) await release.promise;
          controller.enqueue(chunk);
        },
      });
      return new Response(response.body.pipeThrough(delayed), { headers: response.headers });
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
        if (!replacement || replacement.id === original.runId)
          throw new Error("missing regenerated Run");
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

  it("keeps the prompt unsent if another client rewrites the restored history", async () => {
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
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "history.rollback") {
        const [prior] = (await fixture.client.runs.list({ sessionId })).items;
        if (!prior) throw new Error("missing prior Run");
        const preview = await fixture.client.history.preview({
          sessionId,
          historyId: prior.historyId,
          kind: "rollback",
          scope: "history",
          boundary: { position: "before", runId: prior.id },
        });
        await fixture.client.history.rollback(preview);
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
      await expect
        .poll(() => Boolean(web.agent.dependencies.view.getSession(sessionId)?.actions))
        .toBe(true);
      const handedBack = vi.fn<typeof handBack>();
      await expect(
        web.agent.access.resendRunMessage(sessionId, original.runId, { handBack: handedBack }),
      ).resolves.toEqual({ status: "handedBack" });
      expect(handedBack.mock.calls.map(([input]) => input)).toEqual([[{ kind: "text", text }]]);
      expect((await fixture.client.runs.list({ sessionId })).items).toEqual([]);
      expect(client.history.pendingRollbacks(sessionId)).toHaveLength(1);
    } finally {
      unbind();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30000);

  it("keeps the rollback draft until a regenerated opening is acknowledged", async () => {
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
      if (method === "history.rollback") await within(replaced.promise, "watching the new history");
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
      const regenerated = web.agent.access.resendRunMessage(sessionId, started.runId, { handBack });
      await within(lost.promise, "losing the regenerated opening");
      const [unanswered] = runtime.resumeOpenings();
      await expect(unanswered?.opening).rejects.toThrow();
      expect(client.history.pendingRollbacks(sessionId)).toMatchObject([
        { intent: { kind: "rollback", historyId: started.historyId, handoff: true } },
      ]);

      offline = false;
      runtime.resumeOpenings();
      await expect(within(regenerated, "the regenerated opening")).resolves.toEqual({
        status: "submitted",
      });
      expect(client.history.pendingRollbacks(sessionId)).toEqual([]);
      const [replacement] = (await fixture.client.runs.list({ sessionId })).items;
      if (!replacement || replacement.id === started.runId)
        throw new Error("missing regenerated Run");
      await awaitRun(fixture.client, {
        sessionId,
        historyId: replacement.historyId,
        runId: replacement.id,
      });
      expect(sends).toBe(1);
    } finally {
      replaced.resolve();
      unbind();
      unregister();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30000);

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
        condition: details.run.actions.cancel.condition!.token,
      });
      await awaitRun(client, started);
      const evidence = await client.commands.get({ key: steer.idempotencyKey });
      expect(evidence.decision?.value).toEqual(accepted);
      const view = await client.sessions.snapshot({ sessionId });
      expect(view.inputs.items).toEqual([]);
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
        lastRootId: failedReceipt.id,
        lastRootOutcome: failedReceipt.outcome,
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
        lastRootId: failedReceipt.id,
        lastRootOutcome: failedReceipt.outcome,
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
        lastRootId: completed.id,
        lastRootOutcome: completed.outcome,
      });
      expect(await web.agent.access.synchronizeRewrittenSessionView(session.card.session.id)).toBe(
        true,
      );
      const view = web.agent.dependencies.view.getCurrentView();
      const { rows } = buildTranscriptRows(view, EMPTY_TRANSCRIPT_ROW_CACHE);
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
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "sessions.get")
        return fetch(url, init);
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
      for (const read of reads) read.release.resolve();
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
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "sessions.get")
        return fetch(url, init);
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
      if (accepted.status !== "accepted")
        throw new Error(`original input settled as ${accepted.status}`);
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

  it("publishes one response lifecycle and persists its original answer", async () => {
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

    const dispatching = Promise.withResolvers<void>();
    const releaseDispatch = Promise.withResolvers<void>();
    let resumeRequests = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "runs.respond")
        return fetch(url, init);
      resumeRequests++;
      dispatching.resolve();
      await releaseDispatch.promise;
      const response = await fetch(url, init);
      const body = await response.arrayBuffer();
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
      if (sessions[sessionId]?.view.runsById.get(rootRunId)?.status === "finished")
        finished.resolve();
    });
    const states: string[] = [];
    const stopResponse = answers.subscribe(() => {
      states.push(answers.state(sessionId, question.id));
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
      const respond = (text: string) => answers.stage(question, answerText(set, text).answers[0]!);
      expect(respond("Original answer")).toBe(true);
      await within(dispatching.promise, "the original answer dispatch");
      expect(states).toEqual(["pending"]);
      expect(respond("Replacement answer")).toBe(false);
      releaseDispatch.resolve();
      await within(finished.promise, "the resumed Run settling");
      expect(resumeRequests).toBe(1);
      expect(states).toEqual(["pending", "accepted", "unsubmitted"]);
      const answered = await client.items.get({ ...sessionKey(opening), itemId: question.itemId });
      expect(answered).toMatchObject({
        kind: "question",
        state: "settled",
        body: {
          type: "prompt",
          decisions: [
            { requestId: question.id, decision: "answer", values: [{ text: "Original answer" }] },
          ],
        },
      });
      await expect(client.requests.list({ sessionId })).resolves.toMatchObject({ items: [] });
    } finally {
      releaseDispatch.resolve();
      stopResponse();
      stopView();
      unbind();
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it.each(["refresh", "explicit retry"] as const)(
    "retires the displayed Start retry when %s confirms the original Run",
    async (settlement) => {
      const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(session.card.session.id);
      let loseAcknowledgement = true;
      let runFinished = false;
      const client = fixture.createRuntimeClient(async (url, init) => {
        const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
        if (method === "commands.get" && runFinished && loseAcknowledgement)
          throw new TypeError("the original acceptance read was interrupted");
        const response = await fetch(url, init);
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
        const runs = await fixture.client.runs.list({ sessionId });
        expect(runs.items).toHaveLength(1);
        expect(runs.items[0]?.status).toBe("finished");
      } finally {
        unbind();
        web.dispose();
        await client.close();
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
        if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "runs.steer")
          return fetch(input, init);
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
          if (!userItemId || proof.state !== "accepted" || proof.receipt?.method !== "runs.steer")
            throw new Error("missing committed steering identity");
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
