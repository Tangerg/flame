import { readArchive, restoreArchive, reviewRestore } from "./transfer";

import { type Archive, asRunId, asSessionId, RpcProtocolError } from "@flame/runtime-client";
import { HTTP_HEADERS, type RestorePreview } from "@flame/runtime-client/wire";
import { describe, expect, it, onTestFinished } from "vitest";
import { forkSession, previewSessionFork } from "@/features/agent/application/session/forkSession";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";
import { messageContextMenuModel } from "@/features/chat/message-actions/application/messageContextMenuModel";
import { restoreCheckpoint } from "@/features/chat/message-actions/public/messageActions";
import { DraftContent } from "@/features/composer/domain/draft";
import { createProviderGate } from "./fakeProvider";
import { useRuntimeFixture } from "./fixture";
import { awaitRun, within } from "./observation";
import {
  holdSessionChanges,
  openWebComposer,
  openWebConversation,
  openWebSession,
  resendWebMessage,
} from "./webSessionFixture";

/** The archive with openings that no page has room for, so each of them ends a page. */
function withLongOpenings(archive: Archive, openings: readonly string[]): Archive {
  const blocks = [{ kind: "text" as const, text: "Earlier content. ".repeat(70_000) }];
  return {
    ...archive,
    inputs: archive.inputs.map((entry) =>
      openings.includes(entry.delivery.userItemId) ? { ...entry, blocks } : entry,
    ),
    items: archive.items.map((item) =>
      openings.includes(item.id) && item.body.type === "message"
        ? { ...item, body: { ...item.body, blocks } }
        : item,
    ),
  };
}

describe("Web history actions through Runtime", () => {
  const fixture = useRuntimeFixture("history-actions", { packages: ["providers"] });

  it("refuses a replacement preview that lost the identity of the session it would overwrite", async () => {
    const { card } = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const archive = await readArchive(fixture.client, card.session.id);
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "history.previewRestore") {
        return response;
      }
      const body = (await response.json()) as { result: RestorePreview };
      expect(body.result.existing?.sessionId).toBe(card.session.id);
      delete body.result.existing;
      return Response.json(body, response);
    });
    try {
      await expect(reviewRestore(client, fixture.workspaceId, archive)).rejects.toBeInstanceOf(
        RpcProtocolError,
      );
    } finally {
      await client.close();
    }
  });

  it("forks only from the observed Session and confirms the displayed preview", async () => {
    const created = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Reviewed source",
    });
    const sessionId = asSessionId(created.card.session.id);
    const run = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "Keep this turn in the fork." }],
    });
    await awaitRun(fixture.client, run);
    const archive = await readArchive(fixture.client, sessionId);
    const methods: string[] = [];
    const client = fixture.createRuntimeClient((url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "sessions.get" || method?.startsWith("history.")) methods.push(method);
      return fetch(url, init);
    });
    const web = openWebSession(client, sessionId);
    const { access, dependencies } = web.agent;
    const { runtime } = dependencies;
    const sessions = [sessionId];
    try {
      if (!run.userItemId) throw new Error("missing source opening");
      await expect(
        access.rollbackSessionFromMessage(sessionId, {
          id: run.userItemId,
          runId: run.runId,
        }),
      ).resolves.toEqual({ status: "unavailable" });
      await expect(access.synchronizeRewrittenSessionView(sessionId)).resolves.toBe(true);
      const source = access.activeAgentConversation()?.session;
      if (!source) throw new Error("the observed Session is missing");
      const preview = await previewSessionFork(runtime, source, "shared");
      expect(preview.review.proposal).toMatchObject({
        sourceVersion: source.version,
        destination: { workspaceId: source.workspaceId, isolated: source.isolated },
        boundary: { position: "latest" },
      });
      await fixture.client.sessions.update({
        sessionId,
        version: source.version,
        title: "Changed after review",
      });
      const conflict = { data: { code: "version_conflict" } };
      await expect(forkSession(dependencies, preview.review)).rejects.toMatchObject(conflict);
      await expect(previewSessionFork(runtime, source, "shared")).rejects.toMatchObject(conflict);

      // The replacement has the same Run IDs. The old message cannot select it.
      const replaced = await restoreArchive(fixture.client, fixture.workspaceId, archive);
      expect(replaced.session.historyId).not.toBe(source.historyId);
      const [restored] = (await fixture.client.runs.list({ sessionId })).items;
      expect(restored).toMatchObject({ id: run.runId, openingItemId: run.userItemId });
      expect(restored?.openingKeyDigest).toBeUndefined();
      await expect(
        previewSessionFork(runtime, source, { fromRunId: run.runId }),
      ).rejects.toMatchObject({
        data: { code: "history_changed" },
      });
      expect(access.getActiveSessionId()).toBe(sessionId);
      await expect(access.synchronizeRewrittenSessionView(sessionId)).resolves.toBe(true);
      const current = access.activeAgentConversation()?.session;
      if (!current) throw new Error("missing replacement Session");
      await access.forkAgentSession(current, run.runId);
      const forked = asSessionId(access.getActiveSessionId());
      expect(forked).not.toBe(sessionId);
      sessions.push(forked);
      const copied = (await fixture.client.runs.list({ sessionId: forked })).items;
      expect(copied).toHaveLength(1);
      expect(copied[0]?.openingKeyDigest).toBeUndefined();
      expect(methods).toEqual([
        "history.preview",
        "history.fork",
        "history.preview",
        "history.preview",
        "history.preview",
        "history.fork",
      ]);
    } finally {
      web.dispose();
      await client.close();
      for (const id of sessions) {
        await fixture.client.sessions.delete(await fixture.deletionTarget(id));
      }
    }
  }, 30_000);

  it("reads the oldest turn beside another reader and keeps it through a new turn and a new connection", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const turns = [];
    for (const text of ["The oldest message.", "The second.", "The third.", "The latest."]) {
      const turn = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text }],
      });
      await awaitRun(fixture.client, turn);
      turns.push(turn);
    }
    const [run, ...later] = turns;
    if (!run?.userItemId) throw new Error("expected a persisted turn");
    await restoreArchive(
      fixture.client,
      fixture.workspaceId,
      withLongOpenings(
        await readArchive(fixture.client, sessionId),
        later.flatMap(({ userItemId }) => userItemId ?? []),
      ),
    );

    const firstPageReady = Promise.withResolvers<void>();
    const publishFirstPage = Promise.withResolvers<void>();
    const sending = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    let holdsPage = false;
    const client = fixture.createRuntimeClient(async (input, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "runs.start") {
        sending.resolve();
        await release.promise;
      }
      if (method !== "items.list" || !holdsPage) return fetch(input, init);
      holdsPage = false;
      const response = await fetch(input, init);
      firstPageReady.resolve();
      await publishFirstPage.promise;
      return response;
    });
    const web = await openWebConversation(fixture.baseUrl, client, sessionId);
    const access = web.agent.access;
    const { view } = web.agent.dependencies;
    try {
      await expect.poll(() => Boolean(view.getSession(sessionId)?.actions)).toBe(true);
      const conversation = () => access.activeAgentConversation()?.messages ?? [];
      expect(conversation().some(({ id }) => id === run.userItemId)).toBe(false);

      const sent = view
        .getSession(sessionId)
        ?.actions?.send([{ kind: "text", text: "Still sending while reading the first turn." }]);
      if (!sent) throw new Error("could not send a message while reading history");
      await within(sending.promise, "the next message awaiting delivery");
      const row = view.getCurrentView().messages.at(-1)?.localId;
      expect(row).toBeTruthy();
      let requestedComplete = false;
      holdsPage = true;
      const complete = access.loadEarlierSessionHistory(sessionId, {
        continueReading: () => requestedComplete,
      });
      void complete.catch(() => {});
      try {
        await within(firstPageReady.promise, "the complete transcript reader's first page");
        requestedComplete = true;
        await access.loadEarlierSessionHistory(sessionId);
        expect(conversation().some(({ id }) => id === run.userItemId)).toBe(false);
      } finally {
        publishFirstPage.resolve();
      }
      await within(complete, "the complete transcript reader reaching the oldest page");
      expect(conversation().filter(({ id }) => id === run.userItemId)).toHaveLength(1);
      expect(view.getCurrentView().beforeItems).toBeNull();

      const loaded = view.getCurrentView();
      expect(loaded.messages.find(({ id }) => id === run.userItemId)?.localId).toBeUndefined();
      expect(loaded.messages.at(-1)).toMatchObject({ runId: null, localId: row });
      expect(loaded.runsById.has(run.runId)).toBe(true);
      release.resolve();
      const admission = await within(sent, "delivery after reading the oldest page");
      if (admission.status !== "accepted") throw new Error("the next message was not accepted");
      await expect
        .poll(() => view.getCurrentView().runsById.get(admission.runId)?.status)
        .toBe("finished");
      expect(
        view.getCurrentView().messages.find(({ id }) => id === admission.userItemId)?.localId,
      ).toBe(row);

      const next = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "One more turn." }],
      });
      await awaitRun(fixture.client, next);
      await expect
        .poll(() => view.getCurrentView().runsById.get(next.runId)?.status)
        .toBe("finished");
      expect(conversation().filter(({ id }) => id === run.userItemId)).toHaveLength(1);
      expect(view.getCurrentView().beforeItems).toBeNull();

      const shown = conversation().map(({ id }) => id);
      const connection = web.connection.stream.connectionGeneration();
      if (!connection) throw new Error("the Runtime had no connection");
      web.connection.stream.reportConnectionLoss(connection);
      expect(view.getSession(sessionId)?.actions).toBeNull();
      await web.connection.status.refresh();
      await expect.poll(() => Boolean(view.getSession(sessionId)?.actions)).toBe(true);
      expect(conversation().map(({ id }) => id)).toEqual(shown);

      // A reconnect keeps the row. A restore can reuse every ID in another history.
      const replacement = await restoreArchive(
        fixture.client,
        fixture.workspaceId,
        await readArchive(fixture.client, sessionId),
      );
      await expect
        .poll(() => view.getCurrentView().session?.historyId)
        .toBe(replacement.session.historyId);
      const restored = view.getCurrentView().messages.find(({ id }) => id === admission.userItemId);
      expect(restored?.runId).toBe(admission.runId);
      expect(restored?.localId).toBeUndefined();
    } finally {
      release.resolve();
      publishFirstPage.resolve();
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it.each(["reset", "page"])(
    "follows a replacement history while opening when the %s arrives first",
    async (first) => {
      const { card } = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(card.session.id);
      const turn = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "The original message." }],
      });
      await awaitRun(fixture.client, turn);
      if (!turn.userItemId) throw new Error("missing opening message");
      const original = await readArchive(fixture.client, sessionId);
      await restoreArchive(
        fixture.client,
        fixture.workspaceId,
        withLongOpenings(original, [turn.userItemId]),
      );

      const reading = Promise.withResolvers<void>();
      const restored = Promise.withResolvers<void>();
      const release = Promise.withResolvers<void>();
      let delayReset: Promise<void> | undefined;
      const client = fixture.createRuntimeClient(async (input, init) => {
        const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
        if (method === "sessions.watch" && first === "page" && !delayReset) {
          return holdSessionChanges(await fetch(input, init), () => delayReset);
        }
        if (method === "items.list") {
          delayReset = release.promise;
          reading.resolve();
          await (first === "reset" ? release : restored).promise;
        }
        return fetch(input, init);
      });
      const web = await openWebConversation(fixture.baseUrl, client, sessionId);
      const { view } = web.agent.dependencies;
      try {
        await within(reading.promise, "the opening watch reading earlier history");
        const opening = view.getSession(sessionId)!.synchronize!("after-live");
        const replacement = await restoreArchive(fixture.client, fixture.workspaceId, original);
        restored.resolve();
        expect(await within(opening, "the replacement history becoming actionable", 2_000)).toBe(
          true,
        );
        expect(view.getSession(sessionId)?.actions).toBeTruthy();
        expect(view.getCurrentView().session?.historyId).toBe(replacement.session.historyId);
        expect(view.getCurrentView().messages[0]).toMatchObject({
          id: turn.userItemId,
          blocks: [{ text: "The original message." }],
        });
      } finally {
        restored.resolve();
        release.resolve();
        web.dispose();
        await client.close();
      }
    },
  );

  it("opens a turn longer than a page whole and preserves the exact opening identity", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const earlierRuns: string[] = [];
    for (const prompt of ["An older turn.", "The preceding turn."]) {
      const earlier = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: prompt }],
      });
      earlierRuns.push(earlier.runId);
      await awaitRun(fixture.client, earlier);
    }
    const opening = "E2E_HISTORY_PAGE open the Run.";
    const gate = createProviderGate("E2E_HISTORY_PAGE");
    fixture.providerGate = gate;
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: opening }],
    });
    const runId = asRunId(started.runId);
    const finished = awaitRun(fixture.client, started);
    void finished.catch(() => {});
    let appliedId: string;
    try {
      await within(gate.arrived.promise, "the Run waiting for its provider");
      const accepted = await fixture.client.runs.steer({
        ...(await fixture.steerTarget(session.card.session, runId)),
        input: [{ kind: "text", text: "Apply only this later instruction." }],
      });
      appliedId = accepted.userItemId;
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
    await within(finished, "the Run applying its later instruction");

    const openingId = started.userItemId;
    if (!openingId) throw new Error("expected the committed opening item");
    await restoreArchive(
      fixture.client,
      fixture.workspaceId,
      withLongOpenings(await readArchive(fixture.client, sessionId), [openingId]),
    );
    let historyQueries = 0;
    const client = fixture.createRuntimeClient((input, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "items.list") historyQueries++;
      return fetch(input, init);
    });
    const web = await openWebConversation(fixture.baseUrl, client, sessionId);
    const access = web.agent.access;
    try {
      await expect
        .poll(() => Boolean(web.agent.dependencies.view.getSession(sessionId)?.actions))
        .toBe(true);
      expect(historyQueries).toBe(1);
      const conversation = access.activeAgentConversation()!;
      const steer = conversation.messages.find(({ id }) => id === appliedId);
      if (!steer) throw new Error("expected the applied steer in the last turn");
      expect(
        messageContextMenuModel({
          msg: steer,
          copyText: "",
          canRestoreFilesBeforeRun: false,
          conversation,
        }).user,
      ).toMatchObject({ edit: false, restore: false });

      expect([...web.agent.dependencies.view.getCurrentView().runsById.keys()]).toEqual([
        ...earlierRuns,
        runId,
      ]);
      expect(
        conversation.messages.filter(
          ({ role, runId: owner }) => role === "user" && owner === runId,
        ),
      ).toMatchObject([
        { id: openingId, inputOrigin: "opening" },
        { id: appliedId, inputOrigin: "steer" },
      ]);
      await access.loadEarlierSessionHistory(sessionId);
      expect(historyQueries).toBe(1);
      await expect(
        access.rollbackSessionFromMessage(sessionId, { id: appliedId, runId }),
      ).resolves.toEqual({ status: "unavailable" });
      const beforeRollback = await fixture.client.sessions.snapshot({ sessionId });
      const firstPage = {
        sessionId,
        historyId: beforeRollback.info.card.session.historyId,
        limit: 1,
      };
      const { next } = await fixture.client.items.list(firstPage);
      expect(next).toBeTruthy();
      await expect(
        access.rollbackSessionFromMessage(sessionId, { id: openingId, runId }),
      ).resolves.toMatchObject({ status: "committed" });
      const afterRollback = await fixture.client.sessions.snapshot({ sessionId });
      expect(afterRollback.info.card.session.historyId).not.toBe(
        beforeRollback.info.card.session.historyId,
      );
      await expect(
        fixture.client.items.list({ ...firstPage, cursor: next! }),
      ).rejects.toMatchObject({ data: { code: "history_changed" } });
      await expect(
        fixture.client.items.get({
          sessionId,
          historyId: beforeRollback.info.card.session.historyId,
          itemId: openingId,
        }),
      ).rejects.toMatchObject({ data: { code: "history_changed" } });
      await expect(
        fixture.client.inputs.get({
          sessionId,
          historyId: beforeRollback.info.card.session.historyId,
          userItemId: openingId,
        }),
      ).rejects.toMatchObject({ data: { code: "history_changed" } });
      await expect(
        fixture.client.inputs.get({
          sessionId,
          historyId: afterRollback.info.card.session.historyId,
          userItemId: openingId,
        }),
      ).rejects.toMatchObject({ data: { code: "input_unavailable" } });
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: earlierRuns.toReversed().map((id) => ({ id })),
      });
    } finally {
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it("rewinds only from the chosen opening and keeps its preceding Run", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    onTestFinished(async () => {
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    });

    const first = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "Keep this turn." }],
    });
    await awaitRun(fixture.client, first);

    const marker = "E2E_STEER_HISTORY";
    const openingText = marker + " Open the second turn.";
    const gate = createProviderGate(marker);
    fixture.providerGate = gate;
    const second = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: openingText }],
    });
    const secondRunId = asRunId(second.runId);
    const events = awaitRun(fixture.client, second);
    void events.catch(() => {});
    try {
      await within(gate.arrived.promise, "the second Run reaching its model");
      await fixture.client.runs.steer({
        ...(await fixture.steerTarget(session.card.session, secondRunId)),
        input: [{ kind: "text", text: "This instruction joins the second turn." }],
      });
    } finally {
      gate.release.resolve();
    }
    await within(events, "the steered Run finishing");

    const artifact = await readArchive(fixture.client, sessionId);
    if (!artifact || artifact.runs.length !== 2) throw new Error("missing the two original Runs");
    const secondOfSession = artifact.session.createdAt.slice(0, 19);
    const createdAt = (runId: string) => secondOfSession + (runId === secondRunId ? ".11Z" : ".1Z");
    const finishedAt = secondOfSession + ".9Z";
    await restoreArchive(fixture.client, fixture.workspaceId, {
      ...artifact,
      runs: artifact.runs.map((run) => ({
        ...run,
        startedAt: createdAt(run.id),
        endedAt: finishedAt,
      })),
      inputs: artifact.inputs.map((entry) => ({
        ...entry,
        delivery: {
          ...entry.delivery,
          acceptedAt: createdAt(entry.delivery.rootRunId),
          resolvedAt: createdAt(entry.delivery.rootRunId),
        },
      })),
      items: artifact.items.map((item) => {
        const at = createdAt(item.runId);
        const body = item.body;
        return {
          ...item,
          createdAt: at,
          finishedAt: at,
          body:
            body.type === "message" && body.delivery
              ? { ...body, delivery: { ...body.delivery, acceptedAt: at, resolvedAt: at } }
              : body,
        };
      }),
    });

    const web = await openWebConversation(fixture.baseUrl, fixture.client, sessionId);
    const { composer } = web;
    const access = web.agent.access;
    try {
      await expect
        .poll(() => selectCurrentRootRun(web.agent.dependencies.view.getCurrentView())?.id)
        .toBe(secondRunId);
      const conversation = access.activeAgentConversation()!;
      const messages = conversation.messages;
      const [opening, steer] = messages.filter(
        ({ role, runId }) => role === "user" && runId === secondRunId,
      );
      if (!opening || !steer) throw new Error("missing the committed Steer in the Web transcript");
      const menu = (msg: typeof opening) =>
        messageContextMenuModel({
          msg,
          copyText: "",
          canRestoreFilesBeforeRun: true,
          conversation,
        }).user;
      expect(menu(opening)).toMatchObject({ edit: true, restore: true });
      expect.soft(menu(steer)).toMatchObject({ edit: false, restore: false });
      await resendWebMessage(web, composer, steer, "Take only this instruction back.");
      await expect(
        access.rollbackSessionFromMessage(sessionId, { id: steer.id, runId: secondRunId }),
      ).resolves.toEqual({ status: "unavailable" });
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [{ id: secondRunId }, { id: first.runId }],
      });

      const revised = "Open the second turn another way.";
      await resendWebMessage(web, composer, opening, revised);
      const { items: runs } = await fixture.client.runs.list({ sessionId });
      expect(runs).toMatchObject([{}, { id: first.runId }]);
      const { id: rerunId, historyId } = runs[0]!;
      expect(rerunId).not.toBe(secondRunId);
      await awaitRun(fixture.client, { sessionId, historyId, runId: rerunId });
      expect(
        access
          .activeAgentConversation()
          ?.messages.filter(({ role }) => role === "user")
          .map(({ blocks }) => blocks),
      ).toMatchObject([[{ text: "Keep this turn." }], [{ text: revised }]]);
    } finally {
      web.dispose();
    }
  }, 30_000);

  it("stops the turn under way for a message that is sent again with other words", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    onTestFinished(async () => {
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    });
    const gate = createProviderGate("E2E_EDIT_DURING_TURN");
    fixture.providerGate = gate;
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: gate.marker }],
    });
    const web = await openWebConversation(fixture.baseUrl, fixture.client, sessionId);
    const { access, dependencies } = web.agent;
    try {
      await within(gate.arrived.promise, "the turn waiting for its provider");
      const opening = () =>
        access
          .activeAgentConversation()
          ?.messages.find(({ role, runId }) => role === "user" && runId === started.runId);
      await expect.poll(() => Boolean(opening())).toBe(true);

      const revised = "Answer this instead.";
      await resendWebMessage(web, web.composer, opening()!, revised);
      await within(gate.closed.promise, "the first turn giving up its provider");
      const { items: runs } = await fixture.client.runs.list({ sessionId });
      const [rerun] = runs;
      if (runs.length !== 1 || !rerun || rerun.id === started.runId) {
        throw new Error("the edited message did not replace the turn");
      }
      await awaitRun(fixture.client, { sessionId, historyId: rerun.historyId, runId: rerun.id });
      await expect
        .poll(() => selectCurrentRootRun(dependencies.view.getCurrentView())?.status)
        .toBe("finished");
      const [message, reply] = access.activeAgentConversation()?.messages ?? [];
      expect(message).toMatchObject({ role: "user", blocks: [{ text: revised }] });
      expect(reply).toMatchObject({ role: "assistant", runId: rerun.id });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
      web.dispose();
    }
  }, 30_000);

  it("gives back the words of the message that a restored conversation no longer has", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    onTestFinished(async () => {
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    });
    const texts = ["Keep this turn.", "Say it differently.", "Take this one back."];
    for (const text of texts) {
      const run = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text }],
      });
      await awaitRun(fixture.client, run);
    }
    let restored = 0;
    const web = await openWebConversation(fixture.baseUrl, fixture.client, sessionId, () => {
      restored += 1;
    });
    const { access } = web.agent;
    const composer = openWebComposer(web, sessionId);
    const sent = () =>
      (access.activeAgentConversation()?.messages ?? []).filter(({ role }) => role === "user");
    const restoreBefore = async (index: number) => {
      await expect.poll(() => sent().length).toBe(index + 1);
      const before = restored;
      restoreCheckpoint(web.notifications, access, composer.access, sent()[index]!, "history");
      await expect.poll(() => restored).toBe(before + 1);
      expect(sent()).toHaveLength(index);
      expect(access.pendingHistory(sessionId)).toEqual([]);
    };
    const written = () => composer.access.captureSubmission().draft.value;
    try {
      await restoreBefore(2);
      expect(written()).toBe(texts[2]);

      const unsent = "Something else entirely.";
      composer.access.checkpoint(DraftContent.fromText(unsent));
      await restoreBefore(1);
      expect(written()).toBe(unsent);
      const { items: runs } = await fixture.client.runs.list({ sessionId });
      expect(runs).toHaveLength(1);
    } finally {
      composer.dispose();
      web.dispose();
    }
  }, 30_000);
});
