import { readArchive, restoreArchive } from "./transfer";

import type { DraftPart } from "@/features/agent/public/contentBlock";
import { stageInput } from "@/features/agent/adapters/runtimeContent";
import { asItemId, asRunId, asSessionId } from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { describe, expect, it, onTestFinished } from "vitest";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";
import { messageContextMenuModel } from "@/features/chat/message-actions/application/messageContextMenuModel";
import {
  editAndRerunMessage,
  editMessageInComposer,
} from "@/features/chat/message-actions/public/messageActions";
import { DraftContent } from "@/features/composer/domain/draft";
import { createProviderGate } from "./fakeProvider";
import { useRuntimeFixture } from "./fixture";
import { awaitRun, within } from "./observation";
import { openWebComposer, openWebSession } from "./webSessionFixture";

describe("Web history actions through Runtime", () => {
  const fixture = useRuntimeFixture("history-actions", { packages: ["providers"] });

  it("reads the oldest transcript page when another reader advances the cursor", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const run = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "The oldest message in this transcript." }],
    });
    await awaitRun(fixture.client, run);
    const artifact = await readArchive(fixture.client, sessionId);
    const reply = artifact.items.find((item) => item.kind === "assistant");
    if (!artifact || !reply || !run.userItemId) throw new Error("expected a persisted turn");
    await restoreArchive(fixture.client, fixture.workspaceId, {
      ...artifact,
      items: [
        ...artifact.items,
        ...Array.from({ length: 420 }, (_, index) => ({
          ...reply,
          id: asItemId(`history-${index}`),
          ordinal: String(BigInt(artifact.items.at(-1)!.ordinal) + BigInt(index + 1)),
        })),
      ],
    });

    const firstPageReady = Promise.withResolvers<void>();
    const publishFirstPage = Promise.withResolvers<void>();
    let pages = 0;
    const client = fixture.createRuntimeClient(async (input, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "items.list" || ++pages !== 1)
        return fetch(input, init);
      const response = await fetch(input, init);
      firstPageReady.resolve();
      await publishFirstPage.promise;
      return response;
    });
    const web = openWebSession(client, sessionId);
    const access = web.agent.access;
    try {
      expect(await access.synchronizeRewrittenSessionView(sessionId)).toBe(true);
      const conversation = () => access.activeAgentConversation()?.messages ?? [];
      expect(conversation().some(({ id }) => id === run.userItemId)).toBe(false);

      let requestedComplete = false;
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
      expect(web.agent.dependencies.view.getCurrentView().beforeItems).toBeNull();
    } finally {
      web.dispose();
      await client.close();
    }
  }, 30_000);

  it("reopens before reading old pages and preserves the exact opening identity", async () => {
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

    const artifact = await readArchive(fixture.client, sessionId);
    if (!artifact) throw new Error("expected the steered Run to be exportable");
    const openingId = started.userItemId;
    if (!openingId) throw new Error("expected the committed opening item");
    const blocks = [{ kind: "text" as const, text: opening + "Earlier content. ".repeat(70_000) }];
    await restoreArchive(fixture.client, fixture.workspaceId, {
      ...artifact,
      inputs: artifact.inputs.map((entry) =>
        entry.delivery.userItemId === openingId ? { ...entry, blocks } : entry,
      ),
      items: artifact.items.map((item) =>
        item.id === openingId && item.body.type === "message"
          ? { ...item, body: { ...item.body, blocks } }
          : item,
      ),
    });
    let historyQueries = 0;
    const client = fixture.createRuntimeClient((input, init) => {
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "items.list") historyQueries++;
      return fetch(input, init);
    });
    const web = openWebSession(client, sessionId);
    const access = web.agent.access;
    try {
      await expect(access.synchronizeRewrittenSessionView(sessionId)).resolves.toBe(true);
      expect(historyQueries).toBe(0);
      const recent = access.activeAgentConversation()?.messages ?? [];
      expect(recent.some(({ id }) => id === openingId)).toBe(false);
      expect([...web.agent.dependencies.view.getCurrentView().runsById.keys()]).toEqual([
        earlierRuns.at(-1),
        runId,
      ]);
      const steer = recent.find(({ id }) => id === appliedId);
      if (!steer) throw new Error("expected the applied steer in the recent window");
      expect(
        messageContextMenuModel({
          msg: steer,
          copyText: "",
          canRestoreFilesBeforeRun: false,
          conversation: recent,
        }).user,
      ).toMatchObject({ editInComposer: true, editRerun: false, restore: false });

      await access.loadEarlierSessionHistory(sessionId);
      expect(historyQueries).toBe(1);
      expect([...web.agent.dependencies.view.getCurrentView().runsById.keys()]).toEqual([
        ...earlierRuns,
        runId,
      ]);
      expect(
        access
          .activeAgentConversation()
          ?.messages.filter(({ role, runId: owner }) => role === "user" && owner === runId),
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
    const steerText = "This instruction joins the second turn.";
    const steerInput: DraftPart[] = [
      { kind: "reference", label: "Review notes", text: "Read the preceding turn first." },
      { kind: "text", text: steerText },
    ];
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
        input: await stageInput(fixture.client, steerInput),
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

    const web = openWebSession(fixture.client, sessionId);
    const composer = openWebComposer(web, sessionId);
    const access = web.agent.access;
    try {
      await expect(access.synchronizeRewrittenSessionView(sessionId)).resolves.toBe(true);
      expect(selectCurrentRootRun(web.agent.dependencies.view.getCurrentView())?.id).toBe(
        secondRunId,
      );
      const messages = access.activeAgentConversation()?.messages ?? [];
      const [opening, steer] = messages.filter(
        ({ role, runId }) => role === "user" && runId === secondRunId,
      );
      if (!opening || !steer) throw new Error("missing the committed Steer in the Web transcript");
      const menu = (msg: typeof opening) =>
        messageContextMenuModel({
          msg,
          copyText: "",
          canRestoreFilesBeforeRun: true,
          conversation: messages,
        }).user;
      expect(menu(opening)).toMatchObject({ editInComposer: true, editRerun: true, restore: true });
      expect.soft(menu(steer)).toMatchObject({
        editInComposer: true,
        editRerun: false,
        restore: false,
      });
      let steerConfirmation = false;
      editAndRerunMessage(web.notifications, access, composer.access, steer, "history", () => {
        steerConfirmation = true;
      });
      expect.soft(steerConfirmation).toBe(false);
      await expect(
        access.rollbackSessionFromMessage(sessionId, { id: steer.id, runId: secondRunId }),
      ).resolves.toEqual({ status: "unavailable" });
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [{ id: secondRunId }, { id: first.runId }],
      });

      const unsent = "These notes have not been sent.";
      composer.access.checkpoint(DraftContent.fromText(unsent));
      let replaceDraft: (() => boolean) | undefined;
      editMessageInComposer(composer.access, steer, (apply) => {
        replaceDraft = apply;
      });
      expect(composer.access.captureSubmission().draft.value).toBe(unsent);
      expect(replaceDraft?.()).toBe(true);
      editMessageInComposer(composer.access, steer, () => {
        throw new Error("the message is already in the composer");
      });
      expect(composer.access.captureSubmission().draft.toInput()).toEqual(steerInput);

      const personalNote = { label: "Draft notes", text: "These notes have not been sent." };
      expect(composer.access.captureAddReference()(personalNote)).toBe(true);
      let replaceWithDifferentAttachments: (() => boolean) | undefined;
      editMessageInComposer(composer.access, steer, (apply) => {
        replaceWithDifferentAttachments = apply;
      });
      expect(composer.access.captureSubmission().draft.toInput()).toEqual([
        ...steerInput,
        { kind: "reference", ...personalNote },
      ]);
      expect(replaceWithDifferentAttachments?.()).toBe(true);
      expect(composer.access.captureSubmission().draft.toInput()).toEqual(steerInput);

      let rewind: (() => boolean) | undefined;
      editAndRerunMessage(
        web.notifications,
        access,
        composer.access,
        opening,
        "history",
        (_scope, apply) => {
          rewind = apply;
        },
      );
      expect(composer.access.captureSubmission().draft.value).toBe(steerText);
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [{ id: secondRunId }, { id: first.runId }],
      });
      expect(rewind?.()).toBe(true);
      await expect.poll(() => composer.access.captureSubmission().draft.value).toBe(openingText);
      await expect(fixture.client.runs.list({ sessionId })).resolves.toMatchObject({
        items: [{ id: first.runId }],
      });
    } finally {
      composer.dispose();
      web.dispose();
    }
  }, 30_000);
});
