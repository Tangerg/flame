import { stageInput } from "@/features/agent/adapters/runtimeContent";
import { describe, expect, it } from "vitest";
import {
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
} from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { pixel, readMarkdown } from "./transfer";
import { bindAgentSession } from "@/features/agent/adapters/agentSessionBinding";
import {
  buildTranscriptRows,
  EMPTY_TRANSCRIPT_ROW_CACHE,
} from "@/features/agent/application/conversation/transcriptRows";
import { ProblemPresentation } from "@/features/agent/application/view/problemPresentation";
import { createSystemNotifier } from "@/features/notifications/systemNotifier";
import { startSystemNotificationRouting } from "@/features/notifications/systemNotificationRouting";
import { createProviderGate } from "./fakeProvider";
import { useRuntimeFixture } from "./fixture";
import { MemoryMutationStorage } from "./mutationStorage";
import {
  awaitRun,
  observeInvalidation,
  watchCatalog,
  within,
  runKey,
  waitingSet,
  sessionKey,
  answerText,
} from "./observation";
import { openWebSession } from "./webSessionFixture";

describe("Web agent Session recovery over Runtime HTTP", () => {
  const fixture = useRuntimeFixture("agent-session-recovery", {
    packages: ["providers", "trajectory"],
  });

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
    const gate = createProviderGate("E2E_TRANSCRIPT_FAILURE", { failureStatus: 401 });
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
      expect(failed).toMatchObject({ outcome: { kind: "failed", unresolved: [] } });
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
        terminalRun: {
          submittedMessage: {
            id: first.userItemId,
            blocks: [{ kind: "text", text: original }],
          },
        },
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
    let starts = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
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
      const entry = view.getSession(sessionId);
      if (!entry?.synchronize || !entry.send) throw new Error("Session is not bound");
      await expect(
        within(entry.synchronize("after-live"), "original Session material"),
      ).resolves.toBe(true);
      const text = "Keep the input submitted before retiring its observer.";
      const { events } = await watchCatalog(fixture.client, { topics: [{ name: "runs" }] });
      const input = [{ kind: "text" as const, text }];
      const opening = entry.send(input);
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
        if (!entry?.synchronize || !entry.retryOpening) throw new Error("Session is not bound");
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
        const pending = view.getSession(sessionId)?.openingCommands[0];
        if (!pending) throw new Error("the original Start was not offered for recovery");
        expect(pending).toMatchObject({
          idempotencyKey: original.idempotencyKey,
          operation: "start",
          receipt: "unknown",
        });
        loseAcknowledgement = false;
        if (settlement === "explicit retry") {
          const retry = entry.retryOpening(pending);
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
        const staleRetry = entry.retryOpening(pending);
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
