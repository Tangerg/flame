import type { DraftPart } from "@/features/agent/public/contentBlock";
import { openingDraft, stageInput } from "@/features/agent/adapters/runtimeContent";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryMutationStorage } from "./mutationStorage";
import {
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
} from "@flame/runtime-client";
import { pixel } from "./transfer";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { bindAgentSession } from "@/features/agent/adapters/agentSessionBinding";
import {
  submitAgentInput,
  submitCapturedAgentInput,
} from "@/features/agent/application/input/submitAgentInput";
import { submitComposer } from "@/features/composer/application/submitComposer";
import { DraftContent } from "@/features/composer/domain/draft";
import {
  editAndRerunMessage,
  editMessageInComposer,
} from "@/features/chat/message-actions/public/messageActions";
import { captureInteraction } from "@/features/plugins/adapters/interaction";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { definePlugin, type ContributionScope } from "@/extensions/definePlugin";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { createProviderGate } from "./fakeProvider";
import { awaitRun, observeInvalidation, watchCatalog, within, runKey } from "./observation";
import { openWebComposer, openWebSession } from "./webSessionFixture";

describe("Go Runtime ↔ HTTP ↔ Web Agent: captured input", () => {
  const fixture = useRuntimeFixture("captured-input", { packages: ["plans", "providers"] });

  beforeEach(() => {
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) =>
      setImmediate(() => callback(performance.now())),
    );
    vi.stubGlobal("cancelAnimationFrame", clearImmediate);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("submits a blank image draft to one new root and recovers its identity after losing the reply", async () => {
    const storage = new MemoryMutationStorage();
    const sent: string[] = [];
    let lost = true;
    let startKey: string | null = null;
    const connect = () =>
      createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken: fixture.localToken,
          fetch: async (url, init) => {
            const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
            if (method === "runs.start" || method === "sessions.create") sent.push(method);
            if (lost && method === "commands.get") throw new Error("acknowledgements unavailable");
            const response = await fetch(url, init);
            if (lost && method === "runs.start") {
              startKey = rpcCommandKey(init?.body);
              await response.arrayBuffer();
              throw new Error("lost first send receipt");
            }
            return response;
          },
        }),
        { mutationStorage: storage, capabilities: () => fixture.discovery },
      );
    const { events } = await watchCatalog(fixture.client, { topics: [{ name: "sessions" }] });
    const first = connect();
    const web = openWebSession(first, "");
    const composer = openWebComposer(web, "");
    const text = "E2E_RUN first input from a blank composer";
    let choose: ((workspaceId: string) => Promise<void>) | undefined;
    try {
      composer.store.getState().replaceDraft([
        { kind: "text", text },
        { kind: "image", mime: pixel.mime, data: pixel.data },
      ]);
      submitComposer({
        submission: composer.access.captureSubmission(),
        sendInput: () => {
          throw new Error("unexpected existing session send");
        },
        first: {
          prepare: web.agent.access.captureFirstInput,
          choose: (submit) => {
            choose = submit;
          },
        },
        restoreFocus: () => {},
        canSend: () => true,
      });
      expect(sent).toEqual([]);
      if (!choose) throw new Error("first send did not request a workspace");
      await choose(fixture.workspaceId);
      expect(sent).toEqual(["runs.start"]);
      expect(web.agent.access.getActiveSessionId()).toBe("");
      expect(composer.access.captureSubmission().draft.hasInput).toBe(false);
      expect(storage.size).toBe(1);
    } finally {
      composer.dispose();
      web.dispose();
      await first.close();
    }
    const sessionId = await observeInvalidation(
      events,
      "the new session in another window",
      ({ ref }) => (ref?.type === "Session" ? asSessionId(ref.id) : undefined),
    );
    const session = await fixture.client.sessions.get(sessionId);
    expect(session.card.session.workspaceId).toBe(fixture.workspaceId);
    const runs = await fixture.client.runs.list({ sessionId });
    expect(runs.items).toHaveLength(1);
    const opening = {
      sessionId,
      historyId: session.card.session.historyId,
      runId: asRunId(runs.items[0]!.id),
    };
    expect(await awaitRun(fixture.client, opening)).toMatchObject({
      outcome: { kind: "completed" },
    });
    const users = await fixture.client.items
      .list({ ...opening, kind: ["user"] })
      .autoPagingToArray();
    expect(users).toHaveLength(1);
    const user = users[0]!;
    if (user.body.type !== "message") throw new Error("missing opening message");
    if (!startKey) throw new Error("the lost first submission had no key");
    await expect(fixture.client.commands.get({ key: startKey })).resolves.toMatchObject({
      state: "accepted",
      decision: { state: "done", value: { ...opening, userItemId: user.id } },
    });
    expect(user.body.blocks.filter(({ kind }) => kind === "image")).toHaveLength(1);
    expect(await openingDraft(fixture.client, user.body.blocks)).toMatchObject([
      { kind: "text", text },
      { kind: "image", data: pixel.data },
    ]);
    lost = false;
    const cold = connect();
    const reopened = openWebSession(cold, "");
    try {
      const other = await fixture.client.sessions.create();
      await cold.runs.recoverCommands(undefined, other.card.session.id);
      const pending = reopened.agent.access.pendingStarts();
      expect(pending).toMatchObject([{ workspaceId: fixture.workspaceId, summary: text }]);
      await pending[0]!.recover();
      expect(reopened.agent.access.getActiveSessionId()).toBe(sessionId);
      expect(sessionId).not.toEqual(other.card.session.id);
      expect(sent).toEqual(["runs.start"]);
      expect(reopened.agent.access.pendingStarts()).toEqual([]);
      expect(storage.size).toBe(0);
    } finally {
      reopened.dispose();
      await cold.close();
    }
  }, 30000);

  it("withdraws a pending Steer when its first observer replaces the command owner", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const gate = createProviderGate("E2E_STEER_RETIREMENT");
    fixture.providerGate = gate;
    const instruction = "Include this instruction.";
    const acknowledged = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "runs.steer")
        acknowledged.resolve();
      return response;
    });
    const web = openWebSession(client, sessionId);
    const { commands, view } = web.agent.dependencies;
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => {},
    );
    try {
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "E2E_STEER_RETIREMENT hold this turn." }],
      });
      await within(gate.arrived.promise, "the held model request");
      await web.agent.access.synchronizeRewrittenSessionView(sessionId);
      const stop = view.subscribeSessions((sessions) => {
        if (sessions[sessionId]?.view.messages.some((msg) => msg.steer?.delivery === "pending")) {
          stop();
          commands.replace();
        }
      });
      try {
        const submission = submitCapturedAgentInput(
          web.agent.dependencies,
          sessionId,
          [{ kind: "text", text: instruction }],
          new AbortController().signal,
        );
        const result = await within(submission, "the original Steer observation to retire");
        if (result.status !== "unknown") throw new Error("expected the original Steer key");
        expect(view.getCurrentView().messages.some((msg) => msg.steer?.delivery)).toBe(false);
        await within(acknowledged.promise, "the original Steer acknowledgement");
        const receipt = await fixture.client.commands.get({ key: result.idempotencyKey });
        gate.release.resolve();
        await awaitRun(fixture.client, started);
        const items = await fixture.client.items.list(runKey(started)).autoPagingToArray();
        const applied = items.filter(
          ({ kind, body }) =>
            kind === "user" &&
            body.type === "message" &&
            body.blocks.some((block) => block.kind === "text" && block.text === instruction),
        );
        expect(applied).toHaveLength(1);
        expect(receipt).toMatchObject({
          state: "accepted",
          decision: {
            state: "done",
            value: { rootRunId: started.runId, userItemId: applied[0]!.id },
          },
        });
      } finally {
        stop();
      }
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      unbind();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  });

  it.each([
    { outcome: "accepted", refuse: false },
    { outcome: "refused", refuse: true },
  ])("keeps the next draft separate while the original input is $outcome", async ({ refuse }) => {
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Composer text",
    });
    const sessionId = asSessionId(session.card.session.id);
    const replied = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    let concurrentItem: string | undefined;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const isStart = new Headers(init?.headers).get(HTTP_HEADERS.method) === "runs.start";
      if (isStart && refuse) {
        const winner = await fixture.client.runs.start({
          target: await fixture.startTarget(sessionId),
          input: [{ kind: "text", text: "E2E_RUN competing input" }],
        });
        concurrentItem = winner.userItemId;
      }
      const response = await fetch(url, init);
      if (isStart) {
        replied.resolve();
        await release.promise;
      }
      return response;
    });
    const web = openWebSession(client, sessionId);
    const composer = openWebComposer(web, sessionId);
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => {},
    );
    const settled = Promise.withResolvers<void>();
    const unsubscribe = composer.store.subscribe((next, previous) => {
      if (
        previous.pendingInputDeliveries.has(sessionId) &&
        !next.pendingInputDeliveries.has(sessionId)
      )
        settled.resolve();
    });
    try {
      expect(await web.agent.access.synchronizeRewrittenSessionView(sessionId)).toBe(true);
      const prompt = "    E2E_RUN example()\n        return result\n\n";
      const next = "Review @";
      const observedSessions: string[] = [];
      const { startFileReference } = composer.store.getState();
      composer.access.captureAddReference()({ label: "notes.txt:1", text: "Captured context" });
      startFileReference("Review");
      expect(composer.access.captureSubmission().draft.value).toBe("");
      composer.access.checkpoint(DraftContent.fromText(prompt));
      startFileReference("Review");
      const submission = composer.access.captureSubmission();
      expect(submission.draft.value).toBe(prompt);
      const original = submission.draft.toInput();
      submitComposer({
        submission,
        sendInput: (id, input) => submitAgentInput(web.agent.dependencies, id, input),
        canSend: () => Boolean(web.agent.dependencies.view.getSession(sessionId)?.actions),
        restoreFocus: () => {},
        onAccepted: (id) => observedSessions.push(id),
      });
      expect(composer.access.captureSubmission().draft.isEmpty).toBe(true);
      await within(replied.promise, "the Runtime replying to the original input");
      expect(observedSessions).toEqual([]);
      startFileReference("Review");
      release.resolve();
      await within(settled.promise, "the Web receiving the captured input receipt");
      const snapshot = await fixture.client.sessions.snapshot({ sessionId });
      const recorded = snapshot.items.items.find((item) => item.kind === "user");
      if (refuse) {
        expect(observedSessions).toEqual([]);
        expect(concurrentItem).toBeTruthy();
        expect(
          snapshot.items.items.filter((item) => item.kind === "user").map((item) => item.id),
        ).toEqual([concurrentItem]);
        expect(composer.access.captureSubmission().draft.toInput()).toEqual([
          ...original,
          { kind: "text", text: next },
        ]);
        expect(composer.access.recallPreviousHistory()).toBe(false);
        return;
      }
      expect(observedSessions).toEqual([sessionId]);
      if (recorded?.body.type !== "message") throw new Error("opening was not recorded");
      expect(await openingDraft(fixture.client, recorded.body.blocks)).toEqual(original);
      expect(composer.access.captureSubmission().draft.toInput()).toEqual([
        { kind: "text", text: next },
      ]);
      expect(composer.access.recallPreviousHistory()).toBe(true);
      expect(composer.access.captureSubmission().draft.value).toBe(prompt);
      expect(composer.access.recallNextHistory()).toBe(true);
      expect(composer.access.captureSubmission().draft.value).toBe(next);
    } finally {
      release.resolve();
      unsubscribe();
      unbind();
      composer.dispose();
      web.dispose();
      await client.close();
    }
  });

  it.each(["copy", "rewind"] as const)(
    "resubmits the edited parts in order after %s",
    async (action) => {
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "Mixed input",
      });
      const sessionId = asSessionId(session.card.session.id);
      const image: DraftPart = { kind: "image", mime: pixel.mime, data: pixel.data };
      const input: DraftPart[] = [
        image,
        { kind: "text", text: "Read the first image." },
        { kind: "reference", label: "Source", text: "Use the second measurement." },
        { kind: "text", text: "Compare it with the second image." },
        image,
      ];
      const initial = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: await stageInput(fixture.client, input),
      });
      await awaitRun(fixture.client, initial);
      const web = openWebSession(fixture.client, sessionId);
      const composer = openWebComposer(web, sessionId);
      const unbind = bindAgentSession(
        web.agent.sessionDependencies(),
        () => fixture.client,
        sessionId,
        () => {},
      );
      try {
        expect(await web.agent.access.synchronizeRewrittenSessionView(sessionId)).toBe(true);
        const opening = web.agent.dependencies.view
          .getCurrentView()
          .messages.find(({ id }) => id === initial.userItemId);
        if (!opening) throw new Error("missing the original mixed input");
        if (action === "copy") editMessageInComposer(composer.access, opening, (apply) => apply());
        else
          editAndRerunMessage(
            web.notifications,
            web.agent.access,
            composer.access,
            opening,
            "history",
            (_scope, apply) => apply(),
          );
        await expect
          .poll(() => composer.access.captureSubmission().draft.value)
          .toBe("Read the first image.");
        const expected = [...input];
        if (action === "rewind") {
          const revised = "Read the labels in the first image.";
          composer.access.checkpoint(DraftContent.fromText(revised));
          expected[1] = { kind: "text", text: revised };
        }
        const { events } = await watchCatalog(fixture.client, { topics: [{ name: "runs" }] });
        submitComposer({
          submission: composer.access.captureSubmission(),
          sendInput: (id, parts) => submitAgentInput(web.agent.dependencies, id, parts),
          canSend: () => Boolean(web.agent.dependencies.view.getSession(sessionId)?.actions),
          restoreFocus: () => {},
        });
        const saved = await observeInvalidation(
          events,
          "the edited input to be recorded",
          async () => {
            const snapshot = await fixture.client.sessions.snapshot({ sessionId });
            const { active, latest } = snapshot.info.current;
            const next = active ?? latest;
            if (next && next.id !== initial.runId)
              return snapshot.items.items.find(
                (item) => item.runId === next.id && item.kind === "user",
              );
          },
        );
        if (saved.body.type !== "message") throw new Error("rerun input is missing");
        expect(await openingDraft(fixture.client, saved.body.blocks)).toEqual(expected);
      } finally {
        unbind();
        composer.dispose();
        web.dispose();
      }
    },
    30_000,
  );

  it("recovers the same assistant followup with its exact payload after remount", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const seed = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_RUN prepare a review." }],
    });
    await awaitRun(fixture.client, seed);
    const assistant = (
      await fixture.client.items.list({ ...runKey(seed), kind: ["assistant"] })
    ).items.find(
      (item) =>
        item.state === "settled" && item.body.type === "message" && item.body.blocks.length > 0,
    );
    if (!assistant) throw new Error("missing delivered answer");
    let lost = false;
    let offline = true;
    const dispatched: string[] = [];
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (offline && lost && method === "commands.get")
        throw new Error("receipt lookup interrupted");
      const response = await fetch(url, init);
      if (method === "runs.start") {
        dispatched.push(rpcCommandKey(init?.body) ?? "");
        if (offline) {
          await response.text();
          lost = true;
          throw new Error("accepted assistant input reply interrupted");
        }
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
    const scopeReady = Promise.withResolvers<ContributionScope>();
    const host = await startKernel([
      definePlugin({
        name: "flame.test.assistant-interaction",
        setup(ctx) {
          scopeReady.resolve(ctx.contributions);
        },
      }),
    ]);
    try {
      const scope = await within(scopeReady.promise, "the assistant renderer lifetime");
      const synchronize = web.agent.dependencies.view.getSession(sessionId)?.synchronize;
      if (!synchronize) throw new Error("missing session binding");
      await within(synchronize("after-live"), "the assistant source session");
      const block = { id: "review-block", identity: Object.freeze({}) };
      const mount = (signal: AbortSignal) =>
        captureInteraction(
          client,
          (id, input, signal) =>
            submitCapturedAgentInput(web.agent.dependencies, id, input, signal),
          { sessionId, historyId: seed.historyId, runId: seed.runId, itemId: assistant.id, block },
          signal,
          scope.track,
        );
      const first = new AbortController();
      const payloadJSON = '{"id":9007199254740993}';
      const original = await mount(first.signal).submit({ action: "E2E_RUN review", payloadJSON });
      if (original.status !== "unknown") throw new Error("expected an unresolved assistant input");
      first.abort();
      await expect(Promise.resolve().then(original.recover)).rejects.toThrow();
      const current = mount(scope.lifetime.signal);
      const pending = current.pending();
      if (pending?.status !== "unknown") throw new Error("lost the pending assistant input");
      expect(pending.idempotencyKey).toBe(original.idempotencyKey);
      await expect(
        Promise.resolve().then(() => current.submit({ action: "duplicate", payloadJSON })),
      ).rejects.toThrow();
      offline = false;
      const transitions: string[] = [];
      const unsubscribe = current.subscribe(() =>
        transitions.push(current.pending()?.status ?? "settled"),
      );
      const result = await pending.recover();
      unsubscribe();
      expect(transitions).toEqual(["observing", "settled"]);
      expect(dispatched).toEqual([original.idempotencyKey]);
      if (result.status !== "accepted") throw new Error("the followup was not accepted");
      await awaitRun(fixture.client, {
        sessionId,
        historyId: seed.historyId,
        runId: asRunId(result.runId),
      });
      const item = await fixture.client.items.get({
        sessionId,
        historyId: seed.historyId,
        itemId: result.userItemId,
      });
      if (item.body.type !== "message") throw new Error("followup input is missing");
      expect(item.kind).toBe("user");
      expect(item.body.blocks).toHaveLength(1);
      const submitted = item.body.blocks[0];
      if (submitted?.kind !== "text") throw new Error("missing interaction text");
      expect(submitted.text).toContain("E2E_RUN review");
      expect(submitted.text).toContain(payloadJSON);
      expect(submitted.text).toContain(assistant.id);
      expect(submitted.text).toContain("review-block");
      expect(submitted.text.indexOf(payloadJSON)).toBeLessThan(
        submitted.text.indexOf(assistant.id),
      );
    } finally {
      await stopKernel(host);
      unbind();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30000);

  it("keeps a new pending tool action when a previously recovered handle is invoked", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const seed = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_PLAN produce the captured tool result." }],
    });
    await awaitRun(fixture.client, seed);
    const tool = (await fixture.client.items.list(runKey(seed)).autoPagingToArray()).find(
      (item) => item.kind === "tool" && item.state === "settled",
    );
    if (!tool) throw new Error("the Runtime did not return a tool result");

    let severReply = false;
    let runCommitted = false;
    const dispatched: string[] = [];
    const client = fixture.createRuntimeClient(async (url, init) => {
      const headers = new Headers(init?.headers);
      const method = headers.get(HTTP_HEADERS.method);
      if (severReply && runCommitted && method === "commands.get")
        throw new Error("temporarily lost the accepted tool input lookup");
      const response = await fetch(url, init);
      if (method === "runs.start") {
        dispatched.push(rpcCommandKey(init?.body) ?? "");
        if (severReply) {
          await response.text();
          runCommitted = true;
          throw new Error("temporarily lost the accepted tool input reply");
        }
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
    const scopeReady = Promise.withResolvers<ContributionScope>();
    const host = await startKernel([
      definePlugin({
        name: "flame.test.captured-tool-interaction",
        setup(ctx) {
          scopeReady.resolve(ctx.contributions);
        },
      }),
    ]);
    try {
      const scope = await within(scopeReady.promise, "the actual contribution lifetime");
      const interaction = captureInteraction(
        client,
        (id, input, signal) => submitCapturedAgentInput(web.agent.dependencies, id, input, signal),
        { sessionId, historyId: seed.historyId, runId: seed.runId, itemId: tool.id },
        scope.lifetime.signal,
        scope.track,
      );
      const refresh = web.agent.dependencies.view.getSession(sessionId)?.synchronize;
      if (!refresh) throw new Error("session command binding was not installed");
      const synchronize = async () => {
        await expect(within(refresh("after-live"), "the source Session projection")).resolves.toBe(
          true,
        );
      };
      const submitWithoutReply = async (action: string) => {
        severReply = true;
        runCommitted = false;
        const receipt = await interaction.submit({ action, payloadJSON: "{}" });
        if (receipt.status !== "unknown") throw new Error("expected an unresolved tool input");
        const [latest] = (await fixture.client.runs.list({ sessionId })).items;
        if (!latest) throw new Error("tool input lost its Run");
        await awaitRun(fixture.client, {
          sessionId,
          historyId: latest.historyId,
          runId: latest.id,
        });
        await synchronize();
        severReply = false;
        return receipt;
      };

      await synchronize();
      const first = await submitWithoutReply("E2E_RUN first tool action");
      const confirmed = await first.recover();
      if (confirmed.status !== "accepted") throw new Error("the first tool input was not accepted");
      await synchronize();

      const latest = await submitWithoutReply("E2E_RUN next tool action");
      expect(latest.idempotencyKey).not.toBe(first.idempotencyKey);
      await expect(Promise.resolve().then(first.recover)).rejects.toThrow();
      await expect(
        Promise.resolve().then(() =>
          interaction.submit({ action: "E2E_RUN another tool action", payloadJSON: "{}" }),
        ),
      ).rejects.toThrow();

      const settled = await latest.recover();
      if (settled.status !== "accepted") throw new Error("the latest tool input was not accepted");
      expect(settled.runId).not.toBe(confirmed.runId);
      expect(dispatched).toEqual([first.idempotencyKey, latest.idempotencyKey]);
      await synchronize();
      const runs = await fixture.client.runs.list({ sessionId });
      expect(new Set(runs.items.map(({ id }) => id))).toEqual(
        new Set([seed.runId, confirmed.runId, settled.runId]),
      );
    } finally {
      await stopKernel(host);
      unbind();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30_000);

  it("authors a new captured input when a prior input with the same text lost its acknowledgement", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    let originalFinished = false;
    let loseOriginal = true;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (loseOriginal && originalFinished && method === "commands.get") {
        throw new Error("the original Run acknowledgement is still unavailable");
      }
      const response = await fetch(url, init);
      if (loseOriginal && method === "runs.start") {
        await response.text();
        originalFinished = true;
        throw new Error("lost result after the original Run finished");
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
    const text = "E2E_RUN handle an explicitly repeated tool result interaction.";
    try {
      const entry = web.agent.dependencies.view.getSession(sessionId);
      if (!entry?.synchronize) throw new Error("session command binding was not installed");
      await expect(
        within(entry.synchronize("after-live"), "the source Session projection"),
      ).resolves.toBe(true);

      const original = client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text }],
      });
      await expect(original).rejects.toThrow();
      loseOriginal = false;
      const previous = await fixture.client.runs.list({ sessionId });
      expect(previous.items).toHaveLength(1);
      const originalRun = previous.items[0]!;
      await awaitRun(fixture.client, {
        sessionId,
        historyId: originalRun.historyId,
        runId: originalRun.id,
      });
      await expect(within(entry.synchronize("after-live"), "the first finished Run")).resolves.toBe(
        true,
      );
      const captured = await submitCapturedAgentInput(
        web.agent.dependencies,
        sessionId,
        [{ kind: "text", text }],
        new AbortController().signal,
      );
      expect(captured).toMatchObject({ status: "accepted", sessionId });
      if (captured.status !== "accepted") throw new Error("the new input was not accepted");
      expect(captured.runId).not.toBe(previous.items[0]?.id);
      await awaitRun(fixture.client, {
        sessionId,
        historyId: session.card.session.historyId,
        runId: captured.runId,
      });
      const runs = await fixture.client.runs.list({ sessionId });
      expect(new Set(runs.items.map(({ id }) => id))).toEqual(
        new Set([previous.items[0]?.id, captured.runId]),
      );
      await expect(
        within(entry.synchronize("after-live"), "both Run receipts in the Session view"),
      ).resolves.toBe(true);
      const visibleRuns = web.agent.dependencies.view.getSession(sessionId)?.view.runsById;
      expect([...(visibleRuns?.keys() ?? [])]).toEqual(
        expect.arrayContaining(runs.items.map(({ id }) => id)),
      );
      expect(visibleRuns?.get(captured.runId)?.status).toBe("finished");
      await expect(client.runs.recoverCommands()).resolves.toEqual([]);
    } finally {
      unbind();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30_000);

  it("recovers the original Run receipt while the Session refresh is still waiting", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const refreshing = Promise.withResolvers<void>();
    const allowRefresh = Promise.withResolvers<void>();
    const submitted: string[] = [];
    let originalCommitted = false;
    let loseReceipt = true;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const headers = new Headers(init?.headers);
      const method = headers.get(HTTP_HEADERS.method);
      if (originalCommitted && method === "sessions.snapshot") {
        refreshing.resolve();
        await allowRefresh.promise;
      }
      if (loseReceipt && originalCommitted && method === "commands.get") {
        throw new Error("lost original Run acceptance lookup");
      }
      const response = await fetch(url, init);
      if (method === "runs.start") {
        submitted.push(rpcCommandKey(init?.body) ?? "");
        if (loseReceipt) {
          await response.text();
          originalCommitted = true;
          throw new Error("lost original Run opening response");
        }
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
      const entry = web.agent.dependencies.view.getSession(sessionId);
      if (!entry?.synchronize) throw new Error("session command binding was not installed");
      await expect(
        within(entry.synchronize("after-live"), "the source Session projection"),
      ).resolves.toBe(true);
      const original = await submitCapturedAgentInput(
        web.agent.dependencies,
        sessionId,
        [
          {
            kind: "text",
            text: "E2E_RUN retain the original input handle across the interrupted reply.",
          },
        ],
        new AbortController().signal,
      );
      expect(original).toMatchObject({ status: "unknown" });
      if (original.status !== "unknown") throw new Error("the original reply was meant to be lost");
      await within(refreshing.promise, "the held Session snapshot request");
      const [first] = (await fixture.client.runs.list({ sessionId })).items;
      if (!first) throw new Error("the original command lost its Run");
      await awaitRun(fixture.client, { sessionId, historyId: first.historyId, runId: first.id });
      const remote = await fixture.client.runs.list({ sessionId });
      expect(remote.items).toHaveLength(1);
      const committed = remote.items[0];
      expect(committed?.status).toBe("finished");

      loseReceipt = false;
      await expect(
        within(Promise.resolve().then(original.recover), "the original Run receipt"),
      ).resolves.toMatchObject({ status: "accepted", sessionId, runId: committed?.id });
      expect(submitted).toEqual([original.idempotencyKey]);

      allowRefresh.resolve();
      await expect(
        within(entry.synchronize("after-live"), "the committed Session view"),
      ).resolves.toBe(true);
      await expect(client.runs.recoverCommands()).resolves.toEqual([]);
      await expect(fixture.client.runs.list({ sessionId })).resolves.toEqual(remote);
    } finally {
      allowRefresh.resolve();
      unbind();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30_000);

  it("opens a Run in the Session whose input binding was captured", async () => {
    const intended = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const other = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(intended.card.session.id);
    const otherId = asSessionId(other.card.session.id);
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "runs.start") return response;
      return new Response(await response.arrayBuffer(), {
        status: response.status,
        headers: response.headers,
      });
    });
    const web = openWebSession(client, otherId);
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => {},
    );
    try {
      expect(web.agent.access.getActiveSessionId()).toBe(otherId);
      const entry = web.agent.dependencies.view.getSession(sessionId);
      if (!entry?.synchronize) throw new Error("session command binding was not installed");
      await expect(
        within(entry.synchronize("after-live"), "the originally bound Session"),
      ).resolves.toBe(true);
      const submitted = await submitCapturedAgentInput(
        web.agent.dependencies,
        sessionId,
        [{ kind: "text", text: "E2E_RUN belongs to the original Session after navigation" }],
        new AbortController().signal,
      );
      if (submitted.status !== "accepted") throw new Error("the Run was not accepted");
      const accepted = await fixture.client.runs
        .get({
          sessionId: intended.card.session.id,
          historyId: intended.card.session.historyId,
          runId: asRunId(submitted.runId),
        })
        .then(({ run }) => run);
      expect(accepted.sessionId).toBe(sessionId);
      await awaitRun(fixture.client, {
        sessionId,
        historyId: accepted.historyId,
        runId: accepted.id,
      });
      await expect(fixture.client.runs.list({ sessionId: otherId })).resolves.toMatchObject({
        items: [],
      });
      await expect(
        within(entry.synchronize("after-live"), "the original Session's finished Run"),
      ).resolves.toBe(true);
    } finally {
      unbind();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
      await fixture.client.sessions.delete(await fixture.deletionTarget(otherId));
    }
  }, 30_000);
});
