import { asRunId, asSegmentId, asSessionId } from "@flame/runtime-client";
import { describe, expect, it, onTestFinished } from "vitest";
import { selectCurrentRootRun } from "@/features/agent/application/view/runTree";
import { messageContextMenuModel } from "@/features/chat/message-actions/application/messageContextMenuModel";
import {
  editAndRerunMessage,
  editMessageInComposer,
} from "@/features/chat/message-actions/public/messageActions";
import { createProviderGate } from "./fakeProvider";
import { useRuntimeFixture } from "./fixture";
import { collectRunEvents, originalOpeningEvents, within } from "./observation";
import { openWebComposer, openWebSession } from "./webSessionFixture";

describe("Web history actions through Runtime", () => {
  const fixture = useRuntimeFixture("history-actions", { packages: ["providers"] });

  it("rewinds only from the chosen opening and keeps its preceding Run", async () => {
    const session = await fixture.client.sessions.create({ workspace: { path: fixture.root } });
    const sessionId = asSessionId(session.id);
    onTestFinished(async () => {
      await fixture.client.sessions.delete(sessionId);
    });

    const first = await fixture.client.runs.start({
      sessionId,
      input: [{ type: "text", text: "Keep this turn." }],
    });
    await collectRunEvents(originalOpeningEvents(first));

    const marker = "E2E_STEER_HISTORY";
    const openingText = marker + " Open the second turn.";
    const steerText = "This instruction joins the second turn.";
    const gate = createProviderGate(marker);
    fixture.providerGate = gate;
    const second = await fixture.client.runs.start({
      sessionId,
      input: [{ type: "text", text: openingText }],
    });
    const secondRunId = asRunId(second.result.runId);
    const events = collectRunEvents(originalOpeningEvents(second));
    void events.catch(() => {});
    try {
      await within(gate.arrived.promise, "the second Run reaching its model");
      await fixture.client.runs.steer(secondRunId, asSegmentId(second.result.segmentId), [
        { type: "text", text: steerText },
      ]);
    } finally {
      gate.release.resolve();
    }
    await within(events, "the steered Run finishing");

    const { artifact } = await fixture.client.sessions.export(sessionId, "json");
    if (!artifact || artifact.runs.length !== 2) throw new Error("missing the two original Runs");
    const secondOfSession = artifact.session.createdAt.slice(0, 19);
    const createdAt = (runId: string) => secondOfSession + (runId === secondRunId ? ".11Z" : ".1Z");
    const finishedAt = secondOfSession + ".9Z";
    await fixture.client.sessions.import({
      ...artifact,
      runs: artifact.runs.map((run) => ({
        ...run,
        createdAt: createdAt(run.id),
        finishedAt,
        updatedAt: finishedAt,
      })),
      items: artifact.items.map((item) =>
        "createdAt" in item ? { ...item, createdAt: createdAt(item.runId) } : item,
      ),
    });

    const web = openWebSession(fixture.client, fixture.baseUrl, sessionId);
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
          copy: { canCopy: true, plain: "" },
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
      await expect(fixture.client.sessions.snapshot({ sessionId })).resolves.toMatchObject({
        runs: [{ id: first.result.runId }, { id: secondRunId }],
      });

      editMessageInComposer(composer.access, steer, (apply) => apply());
      expect(composer.access.captureSubmission().value).toBe(steerText);
      composer.store.getState().clear();
      editAndRerunMessage(
        web.notifications,
        access,
        composer.access,
        opening,
        "history",
        (_scope, apply) => expect(apply()).toBe(true),
      );
      await expect.poll(() => composer.access.captureSubmission().value).toBe(openingText);
      await expect(fixture.client.sessions.snapshot({ sessionId })).resolves.toMatchObject({
        runs: [{ id: first.result.runId }],
      });
    } finally {
      composer.dispose();
      web.dispose();
    }
  }, 30_000);
});
