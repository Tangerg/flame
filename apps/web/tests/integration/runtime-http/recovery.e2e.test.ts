import { readArchive, restoreArchive, pixel } from "./transfer";

import { stageInput } from "@/features/agent/adapters/runtimeContent";
import { createMessageSave } from "@/app/messageSave";
import { mkdtemp, readFile, rename, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { describe, expect, it, onTestFinished } from "vitest";
import { install } from "dougong";
import { batch } from "@dougongjs/reactive";
import { QueryObserver } from "@tanstack/react-query";
import {
  applySessionChange,
  withEarlierHistory,
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
  createSidecarClient,
  mutationSettlementIsUnknown,
  type FlameClient,
  type SessionId,
} from "@flame/runtime-client";
import { HTTP_ENDPOINTS, HTTP_HEADERS } from "@flame/runtime-client/wire";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { DATA_PROVIDER } from "@/extensions/dataProvider";
import { parameterizedQuery } from "@/extensions/dataQuery";
import { definePlugin } from "@/extensions/definePlugin";
import { lookupExtensionOwner } from "@/extensions/selectors/extensions";
import { registerAgentDataProviders } from "@/features/agent/adapters/runtimeDataProviders";
import {
  readRuntimeSessionSummaries,
  readRuntimeSessionSummary,
} from "@/features/agent/adapters/runtimeSessionSummary";
import { APPROVAL_MODE_KEY } from "@/features/agent/public/approvalPolicy";
import { buildWorkIndex } from "@/features/navigation/application/buildWorkIndex";
import { sessionPlace } from "@/features/agent/application/session/sessionPlace";
import {
  AGENT_SESSIONS_KEY,
  AGENT_SESSION_SUMMARY_KEY,
  type AgentSessionSummary,
} from "@/features/agent/application/session/sessionQueries";
import { regenerateMessage } from "@/features/chat/message-actions/public/messageActions";
import { DraftContent } from "@/features/composer/domain/draft";
import { createRuntimeConnectionProjection } from "@/features/connection/adapters/runtimeConnectionProjection";
import { runtimeServiceInspector } from "@/features/connection/adapters/runtimeServiceInspector";
import { GenerationRetiredError } from "@/lib/asyncOwnership";
import { sessionSearchCatalog } from "../../../../../plugins/session-search/component/catalog";
import { createSessionImport } from "../../../../../plugins/trajectory/component/importSession";
import { queryClient } from "@/lib/queryClient";
import {
  type ProviderGate,
  compactionCutpointMarker,
  compactionRecoveryMarker,
  compactionSummaryMarker,
  createProviderGate,
} from "./fakeProvider";
import {
  awaitRun,
  awaitSession,
  currentPlan,
  nextSingleSessionChange,
  processStartupMilliseconds,
  watchGoal,
  watchCatalog,
  within,
  sessionKey,
  waitingSet,
} from "./observation";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { gitIn } from "./gitCrash";
import { MemoryMutationStorage } from "./mutationStorage";
import {
  observeWebCatalog,
  openWebComposer,
  openWebConversation,
  openWebSession,
  resendWebMessage,
  sendWebInput,
} from "./webSessionFixture";
import { faultUnaryResponse, lookupKey } from "./transportFaults";

const compactionCutpointDeadlineMilliseconds = 15_000;

function cachedSessionSummary(sessionId: string) {
  return queryClient.fetchQuery(
    parameterizedQuery<string, AgentSessionSummary | null>(AGENT_SESSION_SUMMARY_KEY, sessionId),
  );
}

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: restart and crash recovery", () => {
  // Bound startup work to the owners exercised at the crash boundaries.
  const fixture = useRuntimeFixture("recovery", {
    packages: ["goals", "memory", "plans", "providers", "schedules", "skills"],
  });

  it(
    "restores Memory and Schedules tools from the same bundled installations after a crash",
    async () => {
      const offeredBy = async (name: string, tool: string, readyBefore: number) => {
        const installation = await fixture.packageNamed(name);
        expect(installation.enabled).toBe(true);
        await fixture.awaitTool({ installationId: installation.id }, tool, readyBefore);
        return installation.id;
      };
      const sources = async (readyBefore: number) => [
        await offeredBy("flame.memory", "memory_search", readyBefore),
        await offeredBy("flame.schedules", "schedules_list", readyBefore),
      ];

      const original = await sources(Date.now() + processStartupMilliseconds);
      await fixture.client.close();
      await fixture.killRuntimeProcess();
      const readyBefore = Date.now() + processStartupMilliseconds;
      await fixture.startRuntimeProcess({ readyBefore });
      expect(await sources(readyBefore)).toEqual(original);
    },
    2 * processStartupMilliseconds,
  );

  async function expectOneCompletedTurn(sessionId: SessionId) {
    const finished = await awaitSession(
      fixture.client,
      sessionId,
      "the first turn to finish",
      (view) => view.items.runs.find((run) => run.status === "finished"),
    );
    const { items } = await fixture.client.runs.list({ sessionId });
    expect(items).toMatchObject([
      { id: finished.id, status: "finished", outcome: { kind: "completed" } },
    ]);
  }

  const selectCompaction = async () => {
    const plans = await fixture.packageNamed("flame.plans");
    const role = "flame.compaction.v1";
    const [current] = await fixture.client.bindings.roles({ role }).autoPagingToArray();
    const selected = current?.candidates.find(
      (row) => row.installationId === plans.id && row.contributionId === "plan-compaction",
    );
    if (!current || !selected)
      throw new Error("the recovery fixture requires the Plans compaction provider");
    await fixture.client.bindings.choose({ role, version: current.version, selected });
  };

  it("keeps a followed Session equal to a fresh read until it is deleted", async () => {
    const { client } = fixture;
    const session = await client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Followed",
    });
    const sessionId = asSessionId(session.card.session.id);
    const signal = AbortSignal.timeout(15_000);
    const watch = await client.sessions.watch({ sessionId, previews: false }, signal);
    const events = watch.events[Symbol.asyncIterator]();
    const started = await client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "Answer this while someone follows." }],
    });
    await awaitRun(client, started);
    const { version } = (await client.sessions.get(sessionId)).card.session;
    await client.sessions.update({ sessionId, version, title: "Read to here" });
    let view = watch.result;
    while (view.info.card.session.title !== "Read to here") {
      const { value } = await events.next();
      if (!value?.change) throw new Error("the watch ended before the last change");
      view = applySessionChange(view, value.change);
    }
    expect(view.items.items.map(({ kind }) => kind)).toEqual(["assistant", "user"]);
    expect(view).toEqual(await client.sessions.snapshot({ sessionId }, signal));
    await client.sessions.delete(await fixture.deletionTarget(sessionId));
    await expect(events.next()).resolves.toEqual({
      done: false,
      value: { reset: { reason: "deleted" } },
    });
    await expect(events.next()).resolves.toMatchObject({ done: true });
  }, 30_000);

  it("preserves the Runtime clock precision for recents, inherited Runs and read markers", async () => {
    const { client } = fixture;
    const origin = "2026-01-02T03:04:05";
    const older = origin + ".1Z";
    const later = origin + ".100000001Z";
    const ids: string[] = [];
    onTestFinished(async () => {
      for (const id of ids)
        await client.sessions.delete(await fixture.deletionTarget(asSessionId(id)));
    });
    const create = async (
      favorite: boolean,
      createdAt: string,
      updatedAt: string,
      inherited = false,
    ) => {
      const session = await client.sessions.create({ workspaceId: fixture.workspaceId });
      ids.push(session.card.session.id);
      const id = asSessionId(session.card.session.id);
      const started = await client.runs.start({
        target: await fixture.startTarget(id),
        input: [{ kind: "text", text: "Clock check." }],
      });
      await awaitRun(fixture.client, started);
      const artifact = await readArchive(client, id);
      if (!artifact) throw new Error("missing completed Session artifact");
      // Import into an empty slot so Runtime retains the source update instant.
      await client.sessions.delete(await fixture.deletionTarget(id));
      await restoreArchive(
        client,
        fixture.workspaceId,
        {
          ...artifact,
          session: {
            ...artifact.session,
            createdAt,
            updatedAt,
            ...(inherited && { inheritedThrough: started.runId }),
          },
          runs: artifact.runs.map((run) => ({
            ...run,
            startedAt: origin + "Z",
            endedAt: older,
          })),
        },
        "create",
      );
      const imported = await client.sessions.get(id);
      if (!favorite) return imported;
      await client.sessions.setFavorite({
        sessionId: id,
        version: imported.card.preferences.version,
        favorite,
      });
      return client.sessions.get(id);
    };
    const pinned = await create(true, origin + "Z", older);
    const recent = await create(false, later, later, true);
    expect([pinned.card.session.updatedAt, recent.card.session.updatedAt]).toEqual([older, later]);
    const catalog = sessionSearchCatalog(
      [pinned.card, recent.card],
      await client.workspaces.list().autoPagingToArray(),
      "Untitled",
      (id) => `Worktree ${id}`,
    );
    expect(catalog.matches("").map(({ id }) => id)).toEqual([
      recent.card.session.id,
      pinned.card.session.id,
    ]);
    expect(
      (
        await client.runs
          .get({
            sessionId: recent.card.session.id,
            historyId: recent.card.session.historyId,
            runId: asRunId(recent.card.lastRoot!.id),
          })
          .then(({ run }) => run)
      ).finishedAt,
    ).toBe(older);
    const summaries = (await readRuntimeSessionSummaries(client, undefined)).filter(({ id }) =>
      ids.includes(id),
    );
    expect(
      summaries.find(({ id }) => id === recent.card.session.id)?.lastRootOutcome,
    ).toBeUndefined();
    expect(
      summaries.find(({ id }) => id === pinned.card.session.id)?.lastRootOutcome?.activityAt,
    ).toBe(older);
    const index = buildWorkIndex({
      sessions: summaries,
      keptSessions: new Set(),
      hiddenSessions: {},
      folders: [
        {
          id: pinned.card.session.workspaceId!,
          path: await fixture.workspacePath(pinned.card.session.workspaceId),
          name: "Clock",
          sessionCount: 2,
        },
      ],
      projects: [],
      readOutcomes: { [pinned.card.session.id]: pinned.card.lastRoot!.ordinal },
      childFailureReads: {},
      pendingReviews: new Map([[recent.card.session.id, 1]]),
    });
    expect(index.recents.map(({ id }) => id)).toEqual([
      recent.card.session.id,
      pinned.card.session.id,
    ]);
    expect(index.groups?.[0]?.sessions.map(({ id }) => id)).toEqual([
      pinned.card.session.id,
      recent.card.session.id,
    ]);
    expect(index.recents[0]?.pendingReviews).toBe(1);
    expect(
      index.recents.find(({ id }) => id === pinned.card.session.id)?.unreadOutcome,
    ).toBeUndefined();
  }, 30_000);

  it("recognizes unread work across equal timestamps, a rollback and a new admission", async () => {
    const { client } = fixture;
    const created = await client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(created.card.session.id);
    onTestFinished(async () => {
      await client.sessions.delete(await fixture.deletionTarget(sessionId));
    });
    const start = async (text: string) => {
      const opening = await client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text }],
      });
      await awaitRun(client, opening);
      return opening.runId;
    };
    const first = await start("Earlier turn.");
    const latest = await start("Recent turn.");
    const artifact = await readArchive(client, sessionId);
    if (!artifact) throw new Error("Missing completed history");
    // A later admission has an earlier clock reading and both end at the same instant.
    const instant = artifact.runs[0]!.endedAt;
    await restoreArchive(client, fixture.workspaceId, {
      ...artifact,
      runs: artifact.runs.map((run) => ({
        ...run,
        startedAt: run.id === first ? instant : artifact.runs[0]!.startedAt,
        endedAt: instant,
      })),
    });
    const view = await client.sessions.snapshot({ sessionId, itemLimit: 2 });
    const page = await client.items.list({
      sessionId,
      historyId: view.info.card.session.historyId,
      cursor: view.items.next!,
      order: "desc",
    });
    const { items } = withEarlierHistory(view, page);
    expect(items.runs.map((run) => run.id)).toEqual([first, latest]);
    const [earlier, read] = items.runs;
    expect(view.info.card.lastRoot).toMatchObject({
      id: latest,
      ordinal: read!.ordinal,
      inherited: false,
    });
    const work = async (through: string) => {
      const session = await readRuntimeSessionSummary(client, sessionId);
      if (!session) throw new Error("Missing Session");
      return buildWorkIndex({
        sessions: [session],
        folders: [],
        projects: [],
        keptSessions: new Set(),
        hiddenSessions: { [sessionId]: through },
        readOutcomes: { [sessionId]: through },
        childFailureReads: {},
        pendingReviews: new Map(),
      });
    };
    expect((await work(earlier!.ordinal)).recents[0]?.unreadOutcome?.runId).toBe(latest);
    await client.history.rollback(
      await client.history.preview({
        sessionId,
        historyId: view.info.card.session.historyId,
        kind: "rollback",
        scope: "history",
        boundary: { position: "through", runId: first },
      }),
    );
    const rolled = await work(read!.ordinal);
    expect(rolled.recents).toEqual([]);
    expect(rolled.hidden[0]).toMatchObject({ id: sessionId, lastRootId: first });
    expect(rolled.hidden[0]?.unreadOutcome).toBeUndefined();
    const next = await start("A new turn after rollback.");
    expect((await work(read!.ordinal)).recents[0]?.unreadOutcome?.runId).toBe(next);
  }, 30_000);

  it("refuses a favorite change from a superseded catalog even when the flag has changed back", async () => {
    const client = fixture.client;
    const { card } = await client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Pin from the catalog",
    });
    const sessionId = asSessionId(card.session.id);
    const web = openWebSession(client, sessionId);
    try {
      const listed = (await readRuntimeSessionSummaries(client)).find(({ id }) => id === sessionId);
      if (!listed) throw new Error("created Session is absent from the catalog");
      expect(listed.preferences).toEqual(card.preferences);
      const pin = { sessionId, version: listed.preferences.version, favorite: true };
      const pinned = await client.sessions.setFavorite(pin);
      const current = await client.sessions.setFavorite({
        sessionId,
        version: pinned.version,
        favorite: false,
      });
      await expect(web.agent.dependencies.runtime.setFavorite(pin)).rejects.toMatchObject({
        data: { code: "version_conflict" },
      });
      expect((await client.sessions.get(sessionId)).card.preferences).toEqual(current);
    } finally {
      web.dispose();
      await client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  });

  it("keeps the latest Session list when an older edit acknowledgement arrives", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const recorded = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "sessions.setFavorite") {
        recorded.resolve();
        await release.promise;
      }
      return response;
    });
    const web = openWebSession(client, sessionId);
    const { commands, runtime } = web.agent.dependencies;
    const queryKey = [AGENT_SESSIONS_KEY];
    const edit = commands.current().serializeSessionEdit(sessionId, () =>
      runtime.setFavorite({
        sessionId,
        version: session.card.preferences.version,
        favorite: true,
      }),
    );
    try {
      await within(recorded.promise, "recording the first Session edit");
      const saved = await fixture.client.sessions.get(sessionId);
      const latest = await fixture.client.sessions.update({
        sessionId,
        version: saved.card.session.version,
        title: "A newer title from the other client",
      });
      const sessions = await queryClient.fetchQuery({
        queryKey,
        queryFn: ({ signal }) => readRuntimeSessionSummaries(client, signal),
      });
      expect(sessions.find(({ id }) => id === sessionId)).toMatchObject({
        id: latest.id,
        title: latest.title,
        time: latest.lastActivityAt,
        version: latest.version,
      });

      release.resolve();
      await edit;
      expect(queryClient.getQueryState(queryKey)?.isInvalidated).toBe(false);
      expect(
        queryClient
          .getQueryData<AgentSessionSummary[]>(queryKey)
          ?.find(({ id }) => id === sessionId),
      ).toMatchObject({
        id: latest.id,
        title: latest.title,
        time: latest.lastActivityAt,
        version: latest.version,
      });
    } finally {
      release.resolve();
      await edit.catch(() => {});
      queryClient.removeQueries({ queryKey });
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30_000);

  it.each(["create", "fork"] as const)(
    "%s opens a Session with a pending catalog read",
    async (action) => {
      const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
      const sessionId = asSessionId(session.card.session.id);
      const opening = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "A conversation that should stay open in its own tab." }],
      });
      await awaitRun(fixture.client, opening);

      const listing = Promise.withResolvers<void>();
      const release = Promise.withResolvers<void>();
      const client = fixture.createRuntimeClient(async (url, init) => {
        const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
        const response = await fetch(url, init);
        if (method === "sessions.list") {
          listing.resolve();
          await release.promise;
        }
        return response;
      });
      const web = await openWebConversation(fixture.baseUrl, client, sessionId);
      const access = web.agent.access;
      const advance = await observeWebCatalog(fixture.client, web);
      const queryKey = [AGENT_SESSIONS_KEY];
      let initialRead: AbortSignal | undefined;
      const observer = new QueryObserver(queryClient, {
        queryKey,
        queryFn: ({ signal }) => {
          initialRead ??= signal;
          return readRuntimeSessionSummaries(client, signal);
        },
      });
      const unsubscribe = observer.subscribe(() => {});
      let openingSession: Promise<string> | undefined;
      const openFromDraft = async () => {
        access.startDraft();
        await access.openDraft({ workspaceId: fixture.workspaceId }, (draft) => draft.show());
      };
      try {
        await within(listing.promise, "the pending Session catalog read");
        const forkFromMessage = async () => {
          await expect.poll(() => access.activeAgentConversation()?.session.id).toBe(sessionId);
          const conversation = access.activeAgentConversation();
          if (!conversation) throw new Error("the source is not on the page");
          await access.forkAgentSession(conversation.session, opening.runId);
        };
        openingSession = (action === "create" ? openFromDraft() : forkFromMessage()).then(
          access.getActiveSessionId,
        );
        const newId = await within(
          openingSession,
          "opening a Session while its catalog read is held",
        );
        if (!newId) throw new Error("new Session ID is missing");
        expect(newId).not.toBe(sessionId);
        expect(access.getActiveSessionId()).toBe(newId);
        expect(observer.getCurrentResult().data).toBeUndefined();
        await expect(fixture.client.sessions.get(asSessionId(newId))).resolves.toMatchObject({
          card: {
            session: {
              id: newId,
            },
          },
        });
        await advance("sessions");
        expect(initialRead?.aborted).toBe(true);
        const refreshed = Promise.withResolvers<void>();
        const stop = observer.subscribe((result) => {
          if (result.data?.some(({ id }) => id === newId)) refreshed.resolve();
          if (result.error) refreshed.reject(result.error);
        });
        try {
          release.resolve();
          await within(refreshed.promise, "publishing the replacement Session list");
          expect(observer.getCurrentResult().data?.map(({ id }) => id)).toContain(newId);
        } finally {
          stop();
        }
        await expect(access.synchronizeRewrittenSessionView(newId)).resolves.toBe(true);
      } finally {
        release.resolve();
        const newId = await openingSession?.catch(() => null);
        unsubscribe();
        queryClient.removeQueries({ queryKey });
        web.dispose();
        await client.close();
        if (newId && newId !== sessionId)
          await fixture.client.sessions.delete(await fixture.deletionTarget(asSessionId(newId)));
        await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
      }
    },
    30_000,
  );

  it("checks file results against a moved Session and follows the refreshed catalog for drafts", async () => {
    const path = await mkdtemp(join(fixture.root, "session-destination-"));
    const workspaceId = await fixture.resolveWorkspaceId(path);
    const created = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const { id, version } = created.card.session;
    const sessionId = asSessionId(id);
    const web = openWebSession(fixture.client, id);
    const { access } = web.agent;
    const catalogKey = [AGENT_SESSIONS_KEY];
    const detailKey = [AGENT_SESSION_SUMMARY_KEY, id];
    onTestFinished(async () => {
      web.dispose();
      queryClient.removeQueries({ queryKey: catalogKey });
      queryClient.removeQueries({ queryKey: detailKey });
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    });
    const advance = await observeWebCatalog(fixture.client, web);
    const catalog = () =>
      queryClient.fetchQuery({
        queryKey: catalogKey,
        queryFn: ({ signal }) => readRuntimeSessionSummaries(fixture.client, signal),
      });
    await Promise.all([
      catalog(),
      queryClient.fetchQuery({
        queryKey: detailKey,
        queryFn: ({ signal }) => readRuntimeSessionSummary(fixture.client, id, signal),
      }),
    ]);
    await fixture.client.sessions.update({ sessionId, version, workspaceId });
    await expect(access.isActiveFolder(id, fixture.workspaceId)).resolves.toBe(false);
    await expect(access.isActiveFolder(id, workspaceId)).resolves.toBe(true);
    await advance("sessions");
    expect((await catalog()).find((row) => row.id === id)?.workspace.id).toBe(workspaceId);
    access.startDraft();
    expect(access.getDraftPlace()?.folder?.workspaceId).toBe(workspaceId);
    await expect(access.isActiveFolder(id, workspaceId)).resolves.toBe(false);
    await expect(access.isActiveFolder("", workspaceId)).resolves.toBe(true);
  });

  it("starts the next conversation somewhere else when a Session loses its folder", async () => {
    const path = await mkdtemp(join(fixture.root, "missing-new-session-"));
    const project = await fixture.client.projects.create({ name: "Project with a moved folder" });
    const usable = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const session = await fixture.client.sessions.create({
      projectId: project.id,
      workspaceId: await fixture.resolveWorkspaceId(path),
    });
    const web = openWebSession(fixture.client, session.card.session.id);
    const { access } = web.agent;
    const queryKey = [AGENT_SESSIONS_KEY];
    const nextFolder = async () => {
      await queryClient.fetchQuery({
        queryKey,
        queryFn: ({ signal }) => readRuntimeSessionSummaries(fixture.client, signal),
        staleTime: 0,
      });
      access.selectAgentSession(session.card.session.id);
      access.startDraft();
      expect(access.getDraftPlace()?.projectId).toBe(project.id);
      return access.getDraftPlace()?.folder?.workspaceId;
    };
    try {
      await expect(
        readRuntimeSessionSummary(fixture.client, session.card.session.id),
      ).resolves.toMatchObject({
        workspace: { id: session.card.session.workspaceId, repositoryId: undefined },
      });
      expect(await nextFolder()).toBe(session.card.session.workspaceId);
      await rename(path, `${path}-moved`);
      const next = await nextFolder();
      expect(next).toBeTruthy();
      expect(next).not.toBe(session.card.session.workspaceId);
    } finally {
      queryClient.removeQueries({ queryKey });
      web.dispose();
      for (const { card } of [usable, session])
        await fixture.client.sessions.delete(
          await fixture.deletionTarget(asSessionId(card.session.id)),
        );
    }
  });

  it("takes an unsent message along when a Session loses its folder", async () => {
    const path = await mkdtemp(join(fixture.root, "missing-folder-"));
    const project = await fixture.client.projects.create({ name: "Project of a missing folder" });
    const { card } = await fixture.client.sessions.create({
      projectId: project.id,
      workspaceId: await fixture.resolveWorkspaceId(path),
    });
    const left = asSessionId(card.session.id);
    const web = await openWebConversation(fixture.baseUrl, fixture.client, left);
    const { composer } = web;
    const { access } = web.agent;
    const sessions = [left];
    const text = "E2E_RUN written while the folder was moved";
    try {
      await rename(path, `${path}-moved`);
      composer.access.checkpoint(DraftContent.fromText(text));
      await expect.poll(() => web.agent.dependencies.view.getSession(left)?.actions).toBeTruthy();
      sendWebInput(web, composer);
      expect(composer.access.captureSubmission().draft.hasInput).toBe(false);
      await expect.poll(() => composer.access.captureSubmission().draft.value).toBe(text);

      const summary = await readRuntimeSessionSummary(fixture.client, left);
      if (!summary) throw new Error("the Session without a folder is gone");
      composer.access.moveDraft(left, "");
      access.startDraft({ place: sessionPlace(summary) });
      expect(access.getDraftPlace()).toEqual({ projectId: project.id });
      expect(composer.access.captureSubmission(left).draft.hasInput).toBe(false);

      const shown = Promise.withResolvers<string>();
      const stopPage = access.subscribeActiveSessionId(shown.resolve);
      sendWebInput(web, composer, {
        choose: ({ chosen }) => chosen({ workspaceId: fixture.workspaceId, path: fixture.root }),
      });
      const next = asSessionId(await within(shown.promise, "the message sent from another folder"));
      sessions.push(next);
      stopPage();
      await expectOneCompletedTurn(next);
      expect((await fixture.client.sessions.get(next)).card.session).toMatchObject({
        projectId: project.id,
        workspaceId: fixture.workspaceId,
      });
      expect((await fixture.client.runs.list({ sessionId: left })).items).toEqual([]);
    } finally {
      web.dispose();
      for (const id of sessions)
        await fixture.client.sessions.delete(await fixture.deletionTarget(id));
    }
  }, 30_000);

  it("keeps a first message whose Session could not be confirmed and sends it once", async () => {
    const existing = new Set(
      (await fixture.client.sessions.list().autoPagingToArray()).map(({ session: { id } }) => id),
    );
    const fault = faultUnaryResponse("sessions.create", "afterCommit");
    let loseResponse = true;
    const client = fixture.createRuntimeClient((url, init) => {
      if (
        loseResponse &&
        fault.attempts() > 0 &&
        ["sessions.create", "commands.get"].includes(
          new Headers(init?.headers).get(HTTP_HEADERS.method) ?? "",
        )
      )
        throw new Error("disconnected before the original creation could be reobserved");
      return fault.fetch(url, init);
    });
    const reported: string[] = [];
    const web = await openWebConversation(fixture.baseUrl, client, "", ({ message }) =>
      reported.push(message),
    );
    const { composer } = web;
    const { access } = web.agent;
    const created = async () =>
      (await fixture.client.sessions.list().autoPagingToArray()).filter(
        ({ session: { id } }) => !existing.has(id),
      );
    const text = "E2E_RUN a first message sent while the connection drops";
    try {
      access.startDraft({
        place: { folder: { workspaceId: fixture.workspaceId, path: fixture.root } },
      });
      composer.access.checkpoint(DraftContent.fromText(text));
      sendWebInput(web, composer);
      await expect.poll(() => composer.store.getState().heldDraft?.value).toBe(text);
      expect(access.getActiveSessionId()).toBe("");
      expect(composer.access.captureSubmission().draft.value).toBe(text);

      loseResponse = false;
      await expect.poll(() => web.connection.stream.connectionGeneration()).toBeTruthy();
      const shown = Promise.withResolvers<string>();
      const stopPage = access.subscribeActiveSessionId(shown.resolve);
      sendWebInput(web, composer);
      const sessionId = asSessionId(await within(shown.promise, "the repeated first message"));
      stopPage();
      await expectOneCompletedTurn(sessionId);
      expect(composer.access.captureSubmission().draft.hasInput).toBe(false);

      const summaries = await readRuntimeSessionSummaries(client, undefined);
      const { recents } = buildWorkIndex({
        sessions: summaries.filter(({ id }) => !existing.has(asSessionId(id))),
        keptSessions: new Set(),
        hiddenSessions: {},
        folders: [],
        projects: [],
        readOutcomes: {},
        childFailureReads: {},
        pendingReviews: new Map(),
      });
      expect(recents.map(({ id }) => id)).toEqual([sessionId]);
      expect(reported).toEqual([]);
    } finally {
      web.dispose();
      await client.close();
      for (const { session } of await created())
        await fixture.client.sessions.delete(await fixture.deletionTarget(asSessionId(session.id)));
    }
  }, 30_000);

  it("refreshes the Session summary when the same provider is republished or changes owner", async () => {
    const session = await fixture.client.sessions.create({ title: "Original title" });
    const sessionId = asSessionId(session.card.session.id);
    onTestFinished(async () => {
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    });
    const provider = {
      key: AGENT_SESSION_SUMMARY_KEY,
      fetcher: () => readRuntimeSessionSummary(fixture.client, sessionId),
    };
    let republish!: () => void;
    const plugin = definePlugin({
      name: "flame.test.summary",
      setup({ contributions }) {
        let registration = contributions.add(DATA_PROVIDER, provider);
        republish = () =>
          batch(() => {
            registration.remove();
            registration = contributions.add(DATA_PROVIDER, provider);
          });
      },
    });
    const host = await startKernel([plugin]);
    onTestFinished(() => stopKernel(host));
    await expect(cachedSessionSummary(sessionId)).resolves.toMatchObject({
      title: session.card.session.title,
    });
    const updated = await fixture.client.sessions.update({
      sessionId,
      version: session.card.session.version,
      title: "Updated title",
    });

    republish();
    await expect(cachedSessionSummary(sessionId)).resolves.toMatchObject({
      id: updated.id,
      title: updated.title,
      time: updated.lastActivityAt,
      version: updated.version,
    });

    const latest = await fixture.client.sessions.update({
      sessionId,
      version: updated.version,
      title: "Replacement title",
    });
    await host.apply(await host.plan([install("flame.test.replacement", { plugin })]));
    expect(lookupExtensionOwner(DATA_PROVIDER, provider.key)).toBe("flame.test.replacement");
    await expect(cachedSessionSummary(sessionId)).resolves.toMatchObject({
      id: latest.id,
      title: latest.title,
      time: latest.lastActivityAt,
      version: latest.version,
    });
  }, 30_000);

  it("shares one Runtime inspection with a refresh triggered by checking", async () => {
    const requests: string[] = [];
    const client = fixture.createRuntimeClient((input, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      requests.push(method ?? new URL(String(input)).pathname);
      return fetch(input, init);
    });
    const connection = createRuntimeConnectionProjection();
    const sidecar = createSidecarClient({ baseUrl: fixture.baseUrl });
    onTestFinished(async () => {
      connection.dispose();
      await client.close();
    });
    connection.start(runtimeServiceInspector({ endpoint: fixture.baseUrl, client, sidecar }));
    await connection.status.refresh();
    const initial = connection.stream.connectionGeneration();
    expect(initial).not.toBeNull();

    requests.length = 0;
    let nested: Promise<void> | undefined;
    const stop = connection.store.subscribe(({ service }) => {
      if (service.phase !== "checking") return;
      stop();
      nested = connection.status.refresh();
    });
    const refresh = connection.status.refresh();
    await Promise.all([refresh, nested]);
    expect(nested).toBeDefined();
    expect(requests).toEqual([HTTP_ENDPOINTS.info.path, "runtime.describe"]);
    expect(connection.stream.connectionGeneration()).toBe(initial);
  });

  it("retires an approval policy read that completes after reconnection", async () => {
    const received = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (input, init) => {
      const response = await fetch(input, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "policy.get") {
        received.resolve();
        await release.promise;
      }
      return response;
    });
    const connection = createRuntimeConnectionProjection();
    const sidecar = createSidecarClient({ baseUrl: fixture.baseUrl });
    connection.start(runtimeServiceInspector({ endpoint: fixture.baseUrl, client, sidecar }));
    onTestFinished(async () => {
      release.resolve();
      connection.dispose();
      await client.close();
    });
    const kernel = await startKernel([
      definePlugin({
        name: "flame.test.approval-policy-reconnection",
        setup({ contributions }) {
          registerAgentDataProviders(
            contributions,
            () => client,
            connection.stream.connectionGeneration,
          );
        },
      }),
    ]);
    onTestFinished(() => stopKernel(kernel));

    await connection.status.refresh();
    const initial = connection.stream.connectionGeneration();
    if (!initial) throw new Error("missing the initial Runtime connection");
    const retired = expect(
      queryClient.fetchQuery(parameterizedQuery(APPROVAL_MODE_KEY, undefined)),
    ).rejects.toBeInstanceOf(GenerationRetiredError);
    try {
      await within(received.promise, "the approval policy response");
      connection.stream.reportConnectionLoss(initial);
      await connection.status.refresh();
    } finally {
      release.resolve();
    }
    await retired;
    const reconnected = connection.stream.connectionGeneration();
    expect(reconnected).not.toBe(initial);
    expect(reconnected?.process).toBe(initial.process);
    await expect(
      queryClient.fetchQuery(parameterizedQuery(APPROVAL_MODE_KEY, undefined)),
    ).resolves.toEqual(await fixture.client.approval.getMode());
  }, 30_000);

  it("opens a JSON import after reconnect and refreshes an existing view on reimport", async () => {
    const title = "Conversation imported before its view mounts";
    const destination = await fixture.resolveWorkspaceId(
      await mkdtemp(join(fixture.root, "import-destination-")),
    );
    const destinationPath = await fixture.workspacePath(destination);
    const source = await fixture.client.sessions.create({
      title,
      workspaceId: fixture.workspaceId,
    });
    const sourceId = asSessionId(source.card.session.id);
    const prompt = "This input survives an export and reimport.";
    const run = await fixture.client.runs.start({
      target: await fixture.startTarget(sourceId),
      input: [{ kind: "text", text: prompt }],
    });
    await awaitRun(fixture.client, run);
    const artifact = await readArchive(fixture.client, sourceId);
    if (!artifact) throw new Error("JSON export omitted its Session artifact");
    await fixture.client.sessions.delete(await fixture.deletionTarget(sourceId));

    const committed = Promise.withResolvers<number>();
    const release = Promise.withResolvers<void>();
    const listing = Promise.withResolvers<void>();
    const releaseCatalog = Promise.withResolvers<void>();
    let importsSent = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      const response = await fetch(url, init);
      if (method === "history.restore" && ++importsSent === 1) {
        committed.resolve(response.status);
        await release.promise;
      }
      if (method === "sessions.list" && importsSent > 0) {
        listing.resolve();
        await releaseCatalog.promise;
      }
      return response;
    });
    const web = openWebSession(client, "");
    const access = web.agent.access;
    const sidecar = createSidecarClient({ baseUrl: fixture.baseUrl });
    web.connection.start(runtimeServiceInspector({ endpoint: fixture.baseUrl, client, sidecar }));
    const importOwner = new AbortController();
    const { signal } = importOwner;
    const importer = createSessionImport(async ({ existingTitle, originals, review, folder }) => {
      expect(folder).toBe(destinationPath);
      expect(review.workspaceId).toBe(destination);
      expect(existingTitle).toBe(review.existing ? title : undefined);
      return originals.length ? { original: originals[0]!.id } : "new";
    });
    const importContext = {
      runtime: client,
      track: <P extends Promise<unknown>>(operation: (signal: AbortSignal) => P) =>
        operation(signal),
      openSession: (sessionId: string, options?: { refreshHistory?: boolean }) =>
        access.openExistingAgentSession(sessionId, signal, options),
    };
    const importSession = () => {
      const sessionId = access.getActiveSessionId();
      return importer(
        importContext,
        {
          signal,
          ...(sessionId ? { sessionId } : { draftWorkspaceId: destination }),
          pickTextFile: async () => JSON.stringify(artifact),
        },
        (key) => key,
      );
    };
    const kernel = await startKernel([
      definePlugin({
        name: "flame.test.session-summary-query",
        setup({ contributions }) {
          registerAgentDataProviders(
            contributions,
            () => client,
            web.connection.stream.connectionGeneration,
          );
        },
      }),
    ]);
    const queryKey = [AGENT_SESSIONS_KEY];
    const catalog = new QueryObserver(queryClient, {
      queryKey,
      queryFn: ({ signal }) => readRuntimeSessionSummaries(client, signal),
    });
    const unsubscribe = catalog.subscribe(() => {});
    try {
      await web.connection.status.refresh();
      await catalog.refetch({ throwOnError: true });
      await expect(cachedSessionSummary(sourceId)).resolves.toBeNull();
      const generation = web.connection.stream.connectionGeneration();
      if (!generation) throw new Error("the Runtime had no initial connection");
      const importing = importSession();
      void importing.catch(committed.reject);
      await expect(within(committed.promise, "the import receipt")).resolves.toBe(200);
      web.connection.stream.reportConnectionLoss(generation);
      expect(web.connection.stream.connectionGeneration()).toBeNull();
      await web.connection.status.refresh();
      const restored = web.connection.stream.connectionGeneration();
      expect(restored?.process).toBe(generation.process);
      expect(restored).not.toBe(generation);
      release.resolve();
      await within(listing.promise, "the catalog read after import");
      await within(importing, "opening the imported Session while its catalog read is held");
      expect(access.getActiveSessionId()).toBe(sourceId);
      expect(catalog.getCurrentResult().data?.map(({ id }) => id)).not.toContain(sourceId);
      await expect(cachedSessionSummary(sourceId)).resolves.toMatchObject({
        id: sourceId,
        title,
        workspace: { path: destinationPath },
      });
      expect(web.agent.dependencies.view.getSession(sourceId)).toBeUndefined();
      await expect(
        fixture.client.sessions.snapshot({ sessionId: sourceId }),
      ).resolves.toMatchObject({
        info: { card: { session: { id: sourceId, title }, lastRoot: { id: run.runId } } },
      });
      expect(importsSent).toBe(1);
      releaseCatalog.resolve();
      await expect
        .poll(() => catalog.getCurrentResult().data?.map(({ id }) => id))
        .toContain(sourceId);

      await fixture.client.history.rollback(
        await fixture.client.history.preview({
          sessionId: sourceId,
          historyId: (await fixture.client.sessions.get(sourceId)).card.session.historyId,
          kind: "rollback",
          scope: "history",
          boundary: { position: "beginning" },
        }),
      );
      web.agent.projection.store.getState().ensureSession(sourceId);
      await expect(access.synchronizeRewrittenSessionView(sourceId)).resolves.toBe(true);
      expect(access.activeAgentConversation()?.messages).toEqual([]);
      await expect(importSession()).resolves.toBe("import.success");
      await expect
        .poll(() => access.activeAgentConversation()?.messages)
        .toContainEqual(expect.objectContaining({ role: "user", runId: run.runId }));
    } finally {
      release.resolve();
      releaseCatalog.resolve();
      unsubscribe();
      queryClient.removeQueries({ queryKey });
      importOwner.abort();
      await stopKernel(kernel);
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sourceId));
    }
  }, 30_000);

  it("recovers an unconfirmed import after reloading the installed command", async () => {
    const source = await fixture.client.sessions.create({
      title: "Original export",
      workspaceId: fixture.workspaceId,
    });
    const sessionId = asSessionId(source.card.session.id);
    const artifact = await readArchive(fixture.client, sessionId);
    if (!artifact) throw new Error("JSON export omitted its Session artifact");
    const storage = new MemoryMutationStorage();
    const keys: string[] = [];
    const checked: string[] = [];
    const client = (loseReceipt: boolean) =>
      createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken: fixture.localToken,
          fetch: async (url, init) => {
            const response = await fetch(url, init);
            const headers = new Headers(init?.headers);
            const lookup = lookupKey(init);
            if (lookup) {
              if (loseReceipt) throw new TypeError("import lookup unavailable");
              checked.push(lookup);
            }
            if (headers.get(HTTP_HEADERS.method) === "history.restore") {
              const key = rpcCommandKey(init?.body);
              if (!key) throw new Error("the import command omitted its key");
              keys.push(key);
              if (loseReceipt && response.ok) {
                await response.arrayBuffer();
                throw new Error("the original import reply was lost");
              }
            }
            return response;
          },
        }),
        { capabilities: () => fixture.discovery, mutationStorage: storage },
      );
    const first = client(true);
    const reopened = client(false);
    const importFromPicker = (runtime: FlameClient, choice: "new" | "original" = "new") => {
      const { signal } = new AbortController();
      return createSessionImport(async ({ title, existingTitle, review, originals }) => {
        const current = (await fixture.client.sessions.get(sessionId)).card.session;
        expect(title).toBe(source.card.session.title);
        expect(existingTitle).toBe(current.title);
        expect(existingTitle).not.toBe(title);
        expect(review.existing?.historyId).toBe(current.historyId);
        if (runtime === first) {
          expect(originals).toHaveLength(0);
          return "new";
        }
        expect(originals).toEqual([{ id: keys[0], mode: "replace" }]);
        expect(review.existing?.historyId).not.toBe(source.card.session.historyId);
        return choice === "original" ? { original: originals[0]!.id } : "new";
      })(
        { runtime, track: (start) => start(signal) },
        { signal, pickTextFile: async () => JSON.stringify(artifact) },
        (key) => key,
      );
    };
    const rename = async (title: string) => {
      const current = await fixture.client.sessions.get(sessionId);
      return fixture.client.sessions.update({
        sessionId,
        title,
        version: current.card.session.version,
      });
    };
    try {
      await rename("Awaiting imported history");
      await expect(importFromPicker(first)).rejects.toThrow("import.unconfirmed");
      await first.close();
      expect(storage.size).toBe(1);
      expect(JSON.stringify(storage.snapshot())).not.toContain(source.card.session.title);
      await expect(fixture.client.sessions.get(sessionId)).resolves.toMatchObject({
        card: {
          session: {
            title: source.card.session.title,
          },
        },
      });
      await rename("A new target for the same archive");
      await expect(importFromPicker(reopened)).resolves.toBe("import.success");
      expect(new Set(keys).size).toBe(2);
      expect(checked).toEqual([]);
      expect(storage.size).toBe(1);
      await rename("Edited after the original import");
      await expect(importFromPicker(reopened, "original")).resolves.toBe("import.confirmed");
      expect(keys).toHaveLength(2);
      expect(checked).toEqual([keys[0]]);
      expect(storage.size).toBe(0);
      await expect(fixture.client.sessions.get(sessionId)).resolves.toMatchObject({
        card: {
          session: {
            title: "Edited after the original import",
          },
        },
      });
    } finally {
      await Promise.all([first.close(), reopened.close()]);
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30_000);

  it("keeps separate fork destinations while an earlier confirmation is unresolved", async () => {
    const { client } = fixture;
    const {
      card: { session },
    } = await client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.id);
    const storage = new MemoryMutationStorage();
    const writes: string[] = [];
    const forks = [sessionId];
    let loseFirst = true;
    const remote = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        localToken: fixture.localToken,
        fetch: async (url, init) => {
          const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
          if (loseFirst && method === "commands.get") throw new Error("lookup offline");
          const response = await fetch(url, init);
          if (method === "history.fork") {
            const key = rpcCommandKey(init?.body);
            if (!key) throw new Error("missing fork identity");
            writes.push(key);
            if (loseFirst) {
              await response.arrayBuffer();
              throw new Error("connection closed");
            }
          }
          return response;
        },
      }),
      { capabilities: () => fixture.discovery, mutationStorage: storage },
    );
    const web = openWebSession(remote, sessionId);
    const { access, dependencies } = web.agent;
    try {
      const started = await client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "Fork this turn" }],
      });
      await awaitRun(client, started);
      const preview = (title: string) =>
        remote.history.preview({
          sessionId,
          historyId: session.historyId,
          kind: "fork",
          boundary: { position: "through", runId: started.runId },
          destination: { workspaceId: fixture.workspaceId, title },
        });
      const first = "First private fork title";
      const next = "Second destination";
      const review = await preview(first);
      await expect(dependencies.runtime.forkSession(review)).rejects.toSatisfy(
        mutationSettlementIsUnknown,
      );
      loseFirst = false;
      const [original] = remote.history.pendingForks(sessionId);
      expect(original?.intent).toMatchObject({
        kind: "fork",
        historyId: session.historyId,
        workspaceId: fixture.workspaceId,
      });
      expect(JSON.stringify(original)).not.toContain(review.preview.id);
      expect(JSON.stringify(storage.snapshot())).not.toContain(first);
      await expect(async () => remote.history.fork(await preview(first))).rejects.toThrow(
        /original history command/,
      );
      const second = await remote.history.fork(await preview(next));
      forks.push(asSessionId(second.session.id));
      expect(second.session.title).toBe(next);
      const pending = access.pendingHistory(sessionId);
      expect(pending).toMatchObject([
        {
          kind: "fork",
          key: writes[0],
          newTask: false,
          runId: started.runId,
          historyId: session.historyId,
        },
      ]);
      const { forkedId } = await pending[0]!.recover();
      if (!forkedId) throw new Error("Missing recovered copy");
      forks.push(asSessionId(forkedId));
      expect(access.getActiveSessionId()).toBe(forkedId);
      const { card } = await client.sessions.get(asSessionId(forkedId));
      expect(card.session.title).toBe(first);
      expect(card.session.id).not.toBe(second.session.id);
      expect(access.pendingHistory(sessionId)).toEqual([]);
      expect(writes).toHaveLength(2);
      expect(new Set(writes).size).toBe(2);
      expect(storage.size).toBe(0);
    } finally {
      web.dispose();
      await remote.close();
      for (const id of forks.reverse())
        await client.sessions.delete(await fixture.deletionTarget(id));
    }
  }, 30000);

  it("restores files before handing off a lost history decision and a failed cold attachment read", async () => {
    const { client } = fixture;
    const root = await mkdtemp(join(fixture.root, "rollback-"));
    const file = join(root, "message.txt");
    const git = gitIn(root);
    await git("init", "--quiet", "--template=");
    await writeFile(file, "checkpoint\n");
    await git("add", "--", "message.txt");
    await git("commit", "--quiet", "-m", "capture opening");
    const session = await client.sessions.create({
      workspaceId: await fixture.resolveWorkspaceId(root),
    });
    const sessionId = asSessionId(session.card.session.id);
    expect((await readRuntimeSessionSummary(client, sessionId))?.workspace.repositoryId).toBe(
      session.card.session.workspaceId,
    );
    const text = "Original rollback text";
    const input = await stageInput(client, [
      { kind: "text", text },
      { kind: "image", mime: pixel.mime, data: pixel.data },
    ]);
    const run = await client.runs.start({ target: await fixture.startTarget(sessionId), input });
    await awaitRun(client, run);
    const initial = await client.sessions.snapshot({ sessionId });
    await writeFile(file, "new edit\n");
    const files = await client.history.preview({
      ...sessionKey(run),
      kind: "rollback",
      scope: "files",
      boundary: { position: "through", runId: run.runId },
    });
    await expect(client.history.rollback(files)).resolves.toMatchObject({
      maintenance: { priorHistoryId: run.historyId, state: "committed" },
      unavailable: "noOpening",
    });
    expect(await readFile(file, "utf8")).toBe("checkpoint\n");
    const unchanged = await client.sessions.snapshot({ sessionId });
    expect(unchanged.info.card.session.historyId).toBe(run.historyId);
    expect(unchanged.items).toEqual(initial.items);
    await writeFile(file, "preserve this later edit\n");
    const observer = await client.sessions.watch({ sessionId });
    const reset = within(
      (async () => {
        for await (const event of observer.events) if (event.reset) return event.reset;
        throw new Error("history watch ended without a reset");
      })(),
      "the other window observing the new history",
    );
    const storage = new MemoryMutationStorage();
    const writes: string[] = [];
    const open = (loss: "decision" | "attachment" | undefined) => {
      const remote = createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken: fixture.localToken,
          fetch: async (url, init) => {
            const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
            if (loss === "decision" && method === "commands.get")
              throw new Error("receipt unavailable");
            if (loss === "attachment" && String(url).includes("/content/"))
              throw new Error("attachment offline");
            const response = await fetch(url, init);
            if (method === "history.rollback") {
              writes.push(rpcCommandKey(init?.body)!);
              if (loss === "decision") {
                await response.arrayBuffer();
                throw new Error("rollback committed but response lost");
              }
            }
            return response;
          },
        }),
        { capabilities: () => fixture.discovery, mutationStorage: storage },
      );
      const web = openWebSession(remote, sessionId);
      return {
        web,
        access: web.agent.access,
        async close() {
          web.dispose();
          await remote.close();
        },
      };
    };
    const first = open("decision");
    try {
      await expect(first.access.synchronizeRewrittenSessionView(sessionId)).resolves.toBe(true);
      await expect(
        first.access.resendRunMessage(sessionId, run.runId, {
          handBack: () => {
            throw new Error("the lost decision cannot hand anything back");
          },
        }),
      ).rejects.toThrow();
      expect(writes).toHaveLength(1);
      expect(await reset).toEqual({ reason: "historyChanged" });
      const changed = await client.sessions.snapshot({ sessionId });
      expect(changed.info.card.session.historyId).not.toBe(run.historyId);
      expect(changed.items.items).toEqual([]);
      expect(storage.size).toBe(1);
    } finally {
      await first.close();
    }
    const second = open("attachment");
    try {
      const originals = second.access.pendingHistory(sessionId);
      expect(originals).toMatchObject([
        { kind: "rollback", key: writes[0], historyId: run.historyId, runId: run.runId },
      ]);
      await expect(originals[0]!.recover()).rejects.toThrow();
      expect(storage.size).toBe(1);
    } finally {
      await second.close();
    }
    const third = open(undefined);
    const composer = openWebComposer(third.web, sessionId);
    try {
      const newer = "Draft written after rollback";
      composer.access.checkpoint(DraftContent.fromText(newer));
      const deliver = composer.access.captureDraftRecovery(sessionId);
      const original = third.access.pendingHistory(sessionId)[0]!;
      const draft = await original.recover();
      expect(draft.userInput).toMatchObject([
        { kind: "text", text },
        { kind: "image", data: pixel.data },
      ]);
      expect(storage.size).toBe(1);
      expect(deliver(draft.userInput!, draft.draftId, draft.acknowledge)).toBe(true);
      expect(storage.size).toBe(0);
      expect(deliver(draft.userInput!, draft.draftId, draft.acknowledge)).toBe(true);
      expect(composer.access.captureSubmission().draft.toInput()).toMatchObject([
        { kind: "text", text },
        { kind: "image", data: pixel.data },
        { kind: "text", text: newer },
      ]);
      expect(third.access.pendingHistory(sessionId)).toEqual([]);
      expect(writes).toHaveLength(1);
      expect((await client.sessions.snapshot({ sessionId })).items.items).toEqual([]);
      expect((await client.runs.list({ sessionId })).items).toEqual([]);
      expect(await readFile(file, "utf8")).toBe("preserve this later edit\n");
    } finally {
      composer.dispose();
      await third.close();
      await client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30000);

  it("reports a restored Session that could not be read again", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const run = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "This turn is taken back." }],
    });
    await awaitRun(fixture.client, run);
    const { runId, userItemId } = run;
    if (!userItemId) throw new Error("the Run did not acknowledge its opening message");

    const refreshing = Promise.withResolvers<void>();
    let rewinding = false;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (rewinding && (method === "sessions.snapshot" || method === "sessions.watch")) {
        refreshing.resolve();
        return new Response(null, { status: 500 });
      }
      // The Session can be read again before the reply to the rollback arrives.
      if (method === "history.rollback") rewinding = true;
      return fetch(url, init);
    });
    const { agent, notifications, dispose } = await openWebConversation(
      fixture.baseUrl,
      client,
      sessionId,
    );
    try {
      await expect
        .poll(() => Boolean(agent.dependencies.view.getSession(sessionId)?.actions))
        .toBe(true);
      await expect(
        agent.access.rollbackSessionFromMessage(sessionId, { id: userItemId, runId }),
      ).resolves.toEqual({ status: "committed" });
      await within(refreshing.promise, "Session refresh after the committed rollback");
      await expect(fixture.client.sessions.snapshot({ sessionId })).resolves.toMatchObject({
        info: { card: { activity: "idle" } },
        items: { items: [] },
      });
      await expect
        .poll(() => notifications.snapshot().some(({ level }) => level === "error"))
        .toBe(true);
    } finally {
      dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30_000);

  it("hands an edited message and its references back beside a draft written meanwhile", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const originalReference = { label: "notes.md:1", text: "Reference from the original input" };
    const report = Buffer.from("%PDF-1.7");
    const { value: file } = await fixture.client.content.stage({
      purpose: "attachment",
      mediaType: "application/pdf",
      name: "report.pdf",
      data: report,
    });
    const { value: copy } = await fixture.client.content.stage({
      purpose: "attachment",
      mediaType: "application/octet-stream",
      name: "copy.bin",
      data: report,
    });
    const run = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [
        ...(await stageInput(fixture.client, [
          { kind: "text", text: "What the message said at first." },
          { kind: "reference", ...originalReference },
        ])),
        { kind: "attachment", ref: file.ref, sha256: file.sha256 },
        { kind: "attachment", ref: copy.ref, sha256: copy.sha256 },
      ],
    });
    await awaitRun(fixture.client, run);

    const committed = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "history.rollback") {
        committed.resolve();
        await release.promise;
      }
      return response;
    });
    const web = openWebSession(client, sessionId);
    const { access } = web.agent;
    const composer = openWebComposer(web, sessionId);
    try {
      await expect(access.synchronizeRewrittenSessionView(sessionId)).resolves.toBe(true);
      const opening = access
        .activeAgentConversation()
        ?.messages.find((message) => message.role === "user" && message.runId === run.runId);
      if (!opening) throw new Error("the Web projection omitted the original message");
      const revised = "What the message says now.";
      const resent = resendWebMessage(web, composer, opening, revised);
      await within(committed.promise, "rollback acknowledgement before draft recovery");

      const laterText = "A new note written while the original command was pending.";
      const laterReference = { label: "notes.md:2", text: "Reference added after dispatch" };
      composer.access.checkpoint(DraftContent.fromText(laterText));
      expect(composer.access.captureAddReference()(laterReference)).toBe(true);
      const scratch = "Draft in the newly selected conversation.";
      access.selectAgentSession("");
      composer.store.getState().loadSession("");
      composer.access.checkpoint(DraftContent.fromText(scratch));
      release.resolve();

      const restoredInput = () =>
        composer.store.getState().composer.activate(sessionId).draft.toInput();
      await expect.poll(restoredInput).toEqual([
        { kind: "text", text: revised },
        { kind: "reference", ...originalReference },
        {
          kind: "attachment",
          label: "report.pdf",
          content: { mediaType: "application/pdf", name: "report.pdf", sha256: file.sha256 },
          data: report.toString("base64"),
        },
        {
          kind: "attachment",
          label: "copy.bin",
          content: { mediaType: "application/octet-stream", name: "copy.bin", sha256: copy.sha256 },
          data: report.toString("base64"),
        },
        { kind: "text", text: laterText },
        { kind: "reference", ...laterReference },
      ]);
      await resent;
      expect(composer.access.captureSubmission().draft.value).toBe(scratch);
      await expect(fixture.client.sessions.snapshot({ sessionId })).resolves.toMatchObject({
        info: { card: { activity: "idle" } },
        items: { items: [] },
      });

      const folder = await mkdtemp(join(fixture.root, "downloads-"));
      const save = createMessageSave(
        () => client,
        web.connection.scope,
        async ({ filename, bytes }) => {
          await writeFile(join(folder, filename), bytes, { flag: "wx" });
          return "saved";
        },
      );
      for (const part of restoredInput()) {
        if (part.kind === "attachment") await save.attachment(part);
      }
      expect(await readFile(join(folder, "report.pdf"))).toEqual(report);
      expect(await readFile(join(folder, "copy.bin"))).toEqual(report);
    } finally {
      release.resolve();
      composer.dispose();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30_000);

  it("retains a regeneration prompt when the restored Session cannot accept a new Run", async () => {
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const original = "Preserve this prompt if it cannot be regenerated.";
    const run = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: original }],
    });
    await awaitRun(fixture.client, run);

    let rewinding = false;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (rewinding && (method === "sessions.snapshot" || method === "sessions.watch"))
        return new Response(null, { status: 500 });
      // The Session can be read again before the reply to the rollback arrives.
      if (method === "history.rollback") rewinding = true;
      return fetch(url, init);
    });
    const web = await openWebConversation(fixture.baseUrl, client, sessionId);
    // Node has no database for the drafts of a window. This composer keeps them in memory.
    const composer = openWebComposer(web, sessionId);
    const access = web.agent.access;
    const unsent = "My separate unsent notes stay in the draft.";
    composer.access.checkpoint(DraftContent.fromText(unsent));
    try {
      await expect
        .poll(() => Boolean(web.agent.dependencies.view.getSession(sessionId)?.actions))
        .toBe(true);
      const reply = access
        .activeAgentConversation()
        ?.messages.find((message) => message.role === "assistant" && message.runId === run.runId);
      if (!reply) throw new Error("the Web projection omitted the reply to regenerate");
      regenerateMessage(web.notifications, access, composer.access, reply);

      await expect
        .poll(() => composer.access.captureSubmission().draft.value)
        .toBe(`${original}\n\n${unsent}`);
      await expect(fixture.client.sessions.snapshot({ sessionId })).resolves.toMatchObject({
        info: { card: { activity: "idle" } },
        items: { items: [] },
      });
    } finally {
      composer.dispose();
      web.dispose();
      await client.close();
      await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
    }
  }, 30_000);

  it("keeps the durable compaction winner when the following provider call fails", async () => {
    await selectCompaction();
    const openingCall = createProviderGate(compactionCutpointMarker, { requiredTool: "get_goal" });
    const failedCall = createProviderGate(compactionSummaryMarker, {
      failure: 401,
      requiredTool: "get_goal",
    });
    let recoveryCall: ProviderGate | undefined;
    fixture.providerGate = openingCall;
    try {
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "HTTP provider failure after compaction commit",
      });
      const sessionId = asSessionId(session.card.session.id);
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [
          {
            kind: "text",
            text: `${compactionCutpointMarker} advance the Plan while processing long context.`,
          },
        ],
      });
      const failedEvents = awaitRun(fixture.client, started);
      onTestFinished(async () => {
        await failedEvents;
      }, compactionCutpointDeadlineMilliseconds);
      await within(openingCall.arrived.promise, "the opening model call");
      fixture.providerGate = failedCall;
      openingCall.release.resolve();
      await within(
        Promise.race([
          failedCall.arrived.promise,
          failedEvents.then((events) => {
            throw new Error(`Run ended before compaction: ${JSON.stringify(events)}`);
          }),
        ]),
        "the post-compaction provider failure cutpoint",
        compactionCutpointDeadlineMilliseconds,
      );
      if (!failedCall.request) throw new Error("provider failure gate did not capture its request");
      const cutpointTranscript = JSON.stringify(failedCall.request.messages ?? []);
      expect(cutpointTranscript).toContain(compactionSummaryMarker);
      expect(cutpointTranscript).not.toContain(compactionCutpointMarker);
      expect(failedCall.request.tools?.some((entry) => entry.function?.name === "get_goal")).toBe(
        true,
      );
      const plan = await currentPlan(fixture.client, sessionId);
      expect(plan?.steps[0]?.description).toMatch(/^Process context batch (?:[2-9]|[1-9]\d+)$/);

      failedCall.release.resolve();
      const terminalEvents = await failedEvents;
      expect(terminalEvents).toMatchObject({ status: "finished", outcome: { kind: "failed" } });

      recoveryCall = createProviderGate(compactionRecoveryMarker, { requiredTool: "get_goal" });
      fixture.providerGate = recoveryCall;
      const recovered = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [
          {
            kind: "text",
            text: `${compactionRecoveryMarker} continue from the only durable history winner.`,
          },
        ],
      });
      const recoveredEvents = awaitRun(fixture.client, recovered);
      onTestFinished(async () => {
        await recoveredEvents;
      }, compactionCutpointDeadlineMilliseconds);
      await within(recoveryCall.arrived.promise, "the provider-failure recovery model call");
      if (!recoveryCall.request) throw new Error("recovery gate did not capture its request");
      const recoveryTranscript = JSON.stringify(recoveryCall.request.messages ?? []);
      expect(recoveryTranscript).toContain(compactionSummaryMarker);
      expect(recoveryTranscript).not.toContain(compactionCutpointMarker);
      expect(recoveryCall.request.tools?.some((entry) => entry.function?.name === "get_goal")).toBe(
        true,
      );
      recoveryCall.release.resolve();
      expect(await recoveredEvents).toMatchObject({
        status: "finished",
        outcome: { kind: "completed" },
      });
      await expect(currentPlan(fixture.client, sessionId)).resolves.toEqual(plan);
    } finally {
      openingCall.release.resolve();
      failedCall.release.resolve();
      recoveryCall?.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("keeps the durable compaction winner after SIGKILL before Strategy settlement", async () => {
    await selectCompaction();
    const openingCall = createProviderGate(compactionCutpointMarker, { requiredTool: "get_goal" });
    const cutpoint = createProviderGate(compactionSummaryMarker, { requiredTool: "get_goal" });
    let recoveryCall: ProviderGate | undefined;
    fixture.providerGate = openingCall;
    try {
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "HTTP SIGKILL after compaction commit",
      });
      const sessionId = asSessionId(session.card.session.id);
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [
          {
            kind: "text",
            text: `${compactionCutpointMarker} reach the compaction crash cutpoint.`,
          },
        ],
      });
      const runId = asRunId(started.runId);
      const runEvents = awaitRun(fixture.client, started);
      const killedStream = runEvents.then(
        () => undefined,
        () => undefined,
      );
      onTestFinished(() => killedStream, compactionCutpointDeadlineMilliseconds);
      await within(openingCall.arrived.promise, "the SIGKILL opening model call");
      fixture.providerGate = cutpoint;
      openingCall.release.resolve();
      await within(
        Promise.race([
          cutpoint.arrived.promise,
          runEvents.then((events) => {
            throw new Error(`Run ended before the crash cutpoint: ${JSON.stringify(events)}`);
          }),
        ]),
        "the post-compaction SIGKILL cutpoint",
        compactionCutpointDeadlineMilliseconds,
      );
      if (!cutpoint.request) throw new Error("SIGKILL gate did not capture its request");
      const cutpointTranscript = JSON.stringify(cutpoint.request.messages ?? []);
      expect(cutpointTranscript).toContain(compactionSummaryMarker);
      expect(cutpointTranscript).not.toContain(compactionCutpointMarker);
      expect(cutpoint.request.tools?.some((entry) => entry.function?.name === "get_goal")).toBe(
        true,
      );
      const plan = await currentPlan(fixture.client, sessionId);
      expect(plan?.steps[0]?.description).toMatch(/^Process context batch (?:[2-9]|[1-9]\d+)$/);

      await fixture.killRuntimeProcess();
      await within(cutpoint.closed.promise, "the compacted provider connection to close");
      cutpoint.release.resolve();
      fixture.providerGate = undefined;
      await within(killedStream, "the compacted Run stream to close after SIGKILL");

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

      recoveryCall = createProviderGate(compactionRecoveryMarker, { requiredTool: "get_goal" });
      fixture.providerGate = recoveryCall;
      const recovered = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [
          {
            kind: "text",
            text: `${compactionRecoveryMarker} continue after the lost in-flight Strategy.`,
          },
        ],
      });
      const recoveredEvents = awaitRun(fixture.client, recovered);
      onTestFinished(async () => {
        await recoveredEvents;
      }, compactionCutpointDeadlineMilliseconds);
      await within(recoveryCall.arrived.promise, "the SIGKILL compaction recovery model call");
      if (!recoveryCall.request) throw new Error("SIGKILL recovery gate omitted its request");
      const recoveryTranscript = JSON.stringify(recoveryCall.request.messages ?? []);
      expect(recoveryTranscript).toContain(compactionSummaryMarker);
      expect(recoveryTranscript).not.toContain(compactionCutpointMarker);
      expect(recoveryCall.request.tools?.some((entry) => entry.function?.name === "get_goal")).toBe(
        true,
      );
      recoveryCall.release.resolve();
      expect(await recoveredEvents).toMatchObject({
        status: "finished",
        outcome: { kind: "completed" },
      });
      await expect(currentPlan(fixture.client, sessionId)).resolves.toEqual(plan);
    } finally {
      openingCall.release.resolve();
      cutpoint.release.resolve();
      recoveryCall?.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("recovers durable HITL, Plan, Goal, Run and Tool reads after SIGKILL", async () => {
    const planSession = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP SIGKILL plan durability",
    });
    const planned = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(planSession.card.session.id)),
      input: [{ kind: "text", text: "E2E_PLAN preserve this plan across SIGKILL." }],
    });
    await awaitRun(fixture.client, planned);
    const committedPlan = await currentPlan(fixture.client, planned.sessionId);
    if (!committedPlan) throw new Error("planned run did not commit a plan");

    const goalSession = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP SIGKILL Goal and HITL durability",
    });
    const goalSessionId = asSessionId(goalSession.card.session.id);
    const goalSessionKey = {
      sessionId: goalSessionId,
      historyId: goalSession.card.session.historyId,
    };
    const waitForGoal = await watchGoal(fixture.client, goalSessionId);
    await fixture.client.goals.start({
      ...goalSessionKey,
      slotVersion: (await fixture.client.goals.get(goalSessionKey)).version,
      objective: "E2E_HITL preserve this Goal wait across SIGKILL.",
    });
    const goal = await waitForGoal("paused");
    expect(goal).toMatchObject({
      status: "paused",
      reason: { code: "awaitingInput" },
    });
    const goalRuns = await fixture.client.runs.list({ sessionId: goalSessionId });
    const waitingRun = goalRuns.items[0];
    if (!waitingRun) throw new Error("SIGKILL fixture omitted the Goal-owned Run");
    const waitingRunId = asRunId(waitingRun.id);
    const pending = await waitingSet(fixture.client, {
      ...sessionKey(waitingRun),
      runId: waitingRunId,
    });
    const [question] = pending.requests;
    if (question?.kind !== "question") {
      throw new Error("SIGKILL fixture omitted the Goal-owned HITL question");
    }

    const activeGoalSession = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "HTTP SIGKILL active Goal recovery",
    });
    const activeGoalSessionId = asSessionId(activeGoalSession.card.session.id);
    const activeGoalSessionKey = {
      sessionId: activeGoalSessionId,
      historyId: activeGoalSession.card.session.historyId,
    };
    const gate = createProviderGate("E2E_FORCE_KILL_GOAL");
    fixture.providerGate = gate;
    try {
      await fixture.client.goals.start({
        ...activeGoalSessionKey,
        slotVersion: (await fixture.client.goals.get(activeGoalSessionKey)).version,
        objective: "E2E_FORCE_KILL_GOAL remain active until process death.",
      });
      await within(gate.arrived.promise, "the SIGKILL Goal model request");
      const activeGoalRuns = await fixture.client.runs.list({ sessionId: activeGoalSessionId });
      const activeGoalRun = activeGoalRuns.items.find((run) => run.status === "running");
      if (!activeGoalRun) throw new Error("SIGKILL fixture omitted the active Goal-owned Run");
      const activeGoalRunId = asRunId(activeGoalRun.id);

      await fixture.killRuntimeProcess();
      await within(gate.closed.promise, "the SIGKILL provider connection to close");
      gate.release.resolve();
      fixture.providerGate = undefined;

      await fixture.startRuntimeProcess();

      const planSnapshot = await fixture.client.sessions.snapshot({
        sessionId: asSessionId(planSession.card.session.id),
      });
      const restoredPlan = planSnapshot.info.current.plan;
      expect(restoredPlan).toEqual(committedPlan);
      expect(restoredPlan?.steps).toMatchObject([
        { description: "Inspect the runtime contract", status: "completed" },
        { description: "Verify frontend reconciliation", status: "in_progress" },
      ]);
      expect(planSnapshot.items.items).toContainEqual(
        expect.objectContaining({
          kind: "tool",
          state: "settled",
          body: expect.objectContaining({
            type: "tool",
            tool: expect.objectContaining({ name: "set_plan" }),
          }),
        }),
      );
      expect((await fixture.client.goals.get(goalSessionKey)).current).toMatchObject({
        status: "paused",
        reason: { code: "awaitingInput" },
      });
      await expect(
        fixture.client.sessions.snapshot({ sessionId: goalSessionId }),
      ).resolves.toMatchObject({
        info: {
          card: { activity: "waiting", activeRootId: waitingRunId },
          current: { goal: { status: "paused", reason: { code: "awaitingInput" } } },
        },
        requests: [{ id: question.id, itemId: question.itemId, kind: "question" }],
      });
      await expect(
        fixture.client.runs
          .get({
            sessionId: activeGoalSessionId,
            historyId: activeGoalSession.card.session.historyId,
            runId: activeGoalRunId,
          })
          .then(({ run }) => run),
      ).resolves.toMatchObject({
        status: "finished",
        outcome: { kind: "lost", lossReason: expect.any(String) },
      });
      expect((await fixture.client.goals.get(activeGoalSessionKey)).current).toMatchObject({
        status: "paused",
        reason: { code: "runNotCompleted", runOutcome: "lost" },
        used: { runs: 1 },
      });
      await expect(
        fixture.client.sessions.snapshot({ sessionId: activeGoalSessionId }),
      ).resolves.toMatchObject({
        info: {
          card: { lastRoot: { id: activeGoalRunId, outcome: { kind: "lost" } } },
          current: {
            goal: {
              status: "paused",
              reason: { code: "runNotCompleted", runOutcome: "lost" },
              used: { runs: 1 },
            },
          },
        },
      });
      const { events } = await watchCatalog(fixture.client, { topics: [{ name: "sessions" }] });
      const created = await fixture.client.sessions.create({
        title: "HTTP SIGKILL recovered event",
      });
      await nextSingleSessionChange(events, "sessions", created.card.session.id);
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);
});
