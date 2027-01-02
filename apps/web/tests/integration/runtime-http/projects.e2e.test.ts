import { lookupKey } from "./transportFaults";

import { mkdtemp } from "node:fs/promises";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { describe, expect, it, onTestFinished } from "vitest";
import { QueryObserver } from "@tanstack/react-query";
import { HTTP_HEADERS, MAXIMUM_PAGINATION_CURSOR_CHARACTERS } from "@flame/runtime-client/wire";
import { asSessionId, type FlameClient } from "@flame/runtime-client";
import type {
  MethodInputs,
  MethodOutputs,
} from "../../../../../plugins/github/package/io.github.tangerg.flame/contracts/methods.generated";
import {
  createRuntimeProjectCommands,
  readRuntimeProjectSummaries,
} from "@/features/projects/adapters/runtimeProjects";
import { PROJECTS_KEY, type ProjectSummary } from "@/features/projects/application/projectQueries";
import { dataKey } from "@/extensions/dataQuery";
import { queryClient } from "@/lib/queryClient";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { nextSingleSessionChange, observeInvalidation, watchCatalog, within } from "./observation";
import { observeWebCatalog, openWebSession } from "./webSessionFixture";
import {
  AGENT_SESSIONS_KEY,
  type AgentSessionSummary,
} from "@/features/agent/application/session/sessionQueries";
import { readRuntimeSessionSummaries } from "@/features/agent/adapters/runtimeSessionSummary";
import { WORKSPACE_FOLDERS_KEY } from "@/features/workspace/application/workspaceQueries";

describe("Go Runtime ↔ HTTP ↔ Web Projects", () => {
  const fixture = useRuntimeFixture({ packages: ["github", "providers"] });

  it("starts a Project Session in its most recently active folder", async () => {
    const project = await fixture.client.projects.create({ name: "Workspace activity precision" });
    const first = await fixture.client.sessions.create({
      projectId: project.id,
      workspaceId: fixture.workspaceId,
    });
    await fixture.client.sessions.setFavorite({
      sessionId: first.card.session.id,
      version: first.card.preferences.version,
      favorite: true,
    });
    const laterPath = await mkdtemp(join(fixture.root, "recent-"));
    const later = await fixture.client.sessions.create({
      title: "Last workspace before restart",
      projectId: project.id,
      workspaceId: await fixture.resolveWorkspaceId(laterPath),
    });

    // Only committed activity should choose the folder, even when an older Session is pinned.
    await fixture.stopRuntimeProcess();
    try {
      const database = new DatabaseSync(join(fixture.runtimeStore, "flame-frame.db"));
      try {
        const update = database.prepare(
          "UPDATE sessions SET created_at = ?, updated_at = ? WHERE id = ?",
        );
        const second = BigInt(Date.parse("2026-01-02T03:04:05Z")) * 1_000_000n;
        update.run(second + 100_000_000n, second + 100_000_000n, first.card.session.id);
        update.run(second + 100_000_001n, second + 100_000_001n, later.card.session.id);
      } finally {
        database.close();
      }
    } finally {
      await fixture.startRuntimeProcess();
    }
    const listed = await fixture.client.sessions.list({ projectId: project.id });
    expect(listed.items.map(({ session: { id, updatedAt } }) => [id, updatedAt])).toEqual([
      [first.card.session.id, "2026-01-02T03:04:05.1Z"],
      [later.card.session.id, "2026-01-02T03:04:05.100000001Z"],
    ]);
    expect(listed.items[1]?.session.title).toBe(later.card.session.title);
    const web = openWebSession(fixture.client, "");
    const queryKey = dataKey(AGENT_SESSIONS_KEY);
    try {
      await queryClient.fetchQuery({
        queryKey,
        queryFn: ({ signal }) => readRuntimeSessionSummaries(fixture.client, signal),
      });
      web.agent.access.startDraft({ projectId: project.id });
      expect(web.agent.access.getDraftPlace()).toMatchObject({
        projectId: project.id,
        folder: { workspaceId: later.card.session.workspaceId },
      });
    } finally {
      queryClient.removeQueries({ queryKey });
      web.dispose();
    }
  }, 30_000);

  it("refreshes Session and folder catalogs from the same observation for local and remote writes", async () => {
    const web = openWebSession(fixture.client, "");
    onTestFinished(() => web.dispose());
    const advance = await observeWebCatalog(fixture.client, web);
    const sessionKey = dataKey(AGENT_SESSIONS_KEY);
    const folderKey = dataKey(WORKSPACE_FOLDERS_KEY);
    const path = await mkdtemp(join(fixture.root, "catalog-"));
    const workspaceId = await fixture.resolveWorkspaceId(path);
    const listed = (id: string) => () =>
      queryClient
        .getQueryData<AgentSessionSummary[]>(sessionKey)
        ?.some((session) => session.id === id);
    const folders = () =>
      queryClient.fetchQuery({
        queryKey: folderKey,
        queryFn: ({ signal }) => fixture.client.workspaces.list({}, signal).autoPagingToArray(),
      });
    const remote = fixture.createRuntimeClient();
    try {
      await Promise.all([
        queryClient.fetchQuery({
          queryKey: sessionKey,
          queryFn: ({ signal }) => readRuntimeSessionSummaries(fixture.client, signal),
        }),
        folders(),
      ]);
      const { id: local } = await web.agent.dependencies.runtime.createSession({ workspaceId });
      expect(queryClient.getQueryState(sessionKey)?.isInvalidated).toBe(false);
      await advance("sessions", "workspaces");
      await expect.poll(listed(local)).toBe(true);
      expect((await folders()).find((row) => row.id === workspaceId)?.sessionCount).toBe(1);

      const other = await remote.sessions.create({ workspaceId });
      await advance("sessions", "workspaces");
      await expect.poll(listed(other.card.session.id)).toBe(true);
      expect((await folders()).find((row) => row.id === workspaceId)?.sessionCount).toBe(2);
    } finally {
      queryClient.removeQueries({ queryKey: sessionKey });
      queryClient.removeQueries({ queryKey: folderKey });
      await remote.close();
    }
  });

  it("keeps a newer observed Project when an earlier edit acknowledgement arrives", async () => {
    const created = await fixture.client.projects.create({
      name: "Project awaiting its edit reply",
    });
    const committed = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    const editing = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "projects.update") {
        committed.resolve();
        await release.promise;
      }
      return response;
    });
    const queryKey = dataKey(PROJECTS_KEY);
    const read = () =>
      queryClient.fetchQuery({
        queryKey,
        queryFn: ({ signal }) => readRuntimeProjectSummaries(fixture.client, signal),
      });
    const commands = createRuntimeProjectCommands(() => editing);
    let edit: ReturnType<typeof commands.update> | undefined;
    try {
      const original = (await read()).find((project) => project.id === created.id);
      if (!original) throw new Error("the Project was not listed");
      edit = commands.update(original, { name: "Earlier Project update" });

      await within(committed.promise, "committing the first Project edit");
      const saved = await fixture.client.projects.get(created.id);
      const latest = await fixture.client.projects.update({
        projectId: saved.id,
        version: saved.version,
        name: "Later Project update by another client",
      });
      await queryClient.invalidateQueries({ queryKey });
      expect((await read()).find((project) => project.id === created.id)).toMatchObject({
        id: latest.id,
        name: latest.name,
        version: latest.version,
      });

      release.resolve();
      await edit;
      expect(queryClient.getQueryState(queryKey)?.isInvalidated).toBe(false);
      expect(queryClient.getQueryData<ProjectSummary[]>(queryKey)).toEqual(
        expect.arrayContaining([
          expect.objectContaining({
            id: latest.id,
            name: latest.name,
            version: latest.version,
          }),
        ]),
      );
      await expect(
        commands.update(original, { instructions: "A draft based on the original version" }),
      ).rejects.toMatchObject({ data: { code: "version_conflict" } });
      await expect(fixture.client.projects.get(created.id)).resolves.toEqual(latest);
    } finally {
      release.resolve();
      await edit?.catch(() => {});
      queryClient.removeQueries({ queryKey });
      await editing.close();
    }
  }, 30_000);

  it("recovers a lost Project creation reply with the original command", async () => {
    const name = "Project with a lost creation reply";
    const web = openWebSession(fixture.client, "");
    onTestFinished(() => web.dispose());
    const advance = await observeWebCatalog(fixture.client, web);
    const keys: string[] = [];
    const lookups: string[] = [];
    const creating = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      const headers = new Headers(init?.headers);
      const lookup = lookupKey(init);
      if (lookup) lookups.push(lookup);
      if (headers.get(HTTP_HEADERS.method) !== "projects.create") return response;
      const key = rpcCommandKey(init?.body);
      if (!key) throw new Error("the Project creation omitted its key");
      keys.push(key);
      if (keys.length === 1) {
        await response.arrayBuffer();
        throw new Error("the first creation reply was lost");
      }
      return response;
    });
    const queryKey = dataKey(PROJECTS_KEY);
    const observer = new QueryObserver(queryClient, {
      queryKey,
      queryFn: ({ signal }) => readRuntimeProjectSummaries(fixture.client, signal),
    });
    const listed = Promise.withResolvers<void>();
    const unsubscribe = observer.subscribe((state) => {
      if (state.data?.some((project) => project.name === name)) listed.resolve();
    });
    try {
      await observer.refetch({ throwOnError: true });
      const commands = createRuntimeProjectCommands(() => creating);
      const original = await commands.create(name);
      if (original.kind !== "unconfirmed") throw new Error("the lost reply settled the command");
      const listMatching = async () =>
        (await fixture.client.projects.list().autoPagingToArray()).filter(
          (project) => project.name === name,
        );
      await advance("projects");
      await within(listed.promise, "listing the Project before receipt recovery");
      const committed = await listMatching();
      expect(committed).toHaveLength(1);
      const saved = committed[0]!;
      const { id } = saved;
      await expect(original.retry()).resolves.toEqual({ kind: "created", id });
      expect(keys).toHaveLength(1);
      expect(lookups).toEqual(keys);
      expect((await listMatching()).map((project) => project.id)).toEqual([id]);
      expect(observer.getCurrentResult().data?.find((project) => project.id === id)).toMatchObject({
        id,
        name: saved.name,
        version: saved.version,
      });
      const independent = await commands.create(name);
      expect(independent).toMatchObject({ kind: "created" });
      expect(keys).toHaveLength(2);
      expect(keys[1]).not.toBe(keys[0]);
      expect(await listMatching()).toHaveLength(2);
    } finally {
      unsubscribe();
      queryClient.removeQueries({ queryKey });
      await creating.close();
    }
  }, 30_000);

  it("announces a committed background policy to other clients", async () => {
    const project = await fixture.client.projects.create({ name: "Background policy" });
    const observer = fixture.createRuntimeClient();
    onTestFinished(() => observer.close());
    const { events } = await watchCatalog(observer, {
      topics: [{ name: "background", projectId: project.id }],
    });
    const { policy } = await observer.projects.background({ projectId: project.id });
    const saved = await fixture.client.projects.setBackground({
      projectId: project.id,
      policy: { ...policy, paused: true },
    });
    const change = await observeInvalidation(events, "background policy change", (event) =>
      event.topic.name === "background" ? event : undefined,
    );
    expect(change.ref).toEqual({ type: "Project", id: project.id });
    expect((await observer.projects.background({ projectId: project.id })).policy).toEqual(saved);
  });

  it("keeps GitHub review links and their original receipt with the captured Project", async () => {
    const project = await fixture.client.projects.create({ name: "Project with saved reviews" });
    const another = await fixture.client.projects.create({ name: "Independent review project" });
    const installation = await fixture.packageNamed("flame.github");
    expect(installation.release.components).toContainEqual(
      expect.objectContaining({
        id: "github-reviews",
        placement: "projectView",
      }),
    );
    await fixture.awaitTool({ installationId: installation.id }, "github_get_review_work");
    const { source } = installation.release.contributions.find(
      (entry) => entry.id === "github-operations",
    )!;
    const route = {
      source,
      target: { scope: "installation", reference: installation.id },
    };
    const read = "flame.github/project-review-links.v1";
    const write = "flame.github/set-project-review-links.v1";
    const call = async <M extends typeof read | typeof write>(
      client: FlameClient,
      method: M,
      input: MethodInputs[M],
      key?: string,
    ) => {
      const request = { ...route, operation: method, input };
      const response =
        key === undefined
          ? await client.plugins.call(request)
          : await client.plugins.invoke(request, { idempotencyKey: key });
      const output = response.output;
      return output as MethodOutputs[M];
    };
    const policy = (await fixture.client.projects.background({ projectId: project.id })).policy;
    const original = {
      projectId: project.id,
      revision: 0,
      links: [{ repository: "Owner/Repo", number: 42 }],
    };
    const originalKey = crypto.randomUUID();
    const saved = await call(fixture.client, write, original, originalKey);
    expect(saved).toEqual({ revision: 1, links: [{ repository: "owner/repo", number: 42 }] });
    const emptied = await call(
      fixture.client,
      write,
      {
        projectId: project.id,
        revision: saved.revision,
        links: [],
      },
      crypto.randomUUID(),
    );
    expect(emptied).toEqual({ revision: 2, links: [] });
    const reconnected = fixture.createRuntimeClient();
    try {
      const lookup = await reconnected.commands.get({ key: originalKey });
      expect(lookup).toMatchObject({
        state: "accepted",
        receipt: { source, operation: write, key: originalKey },
        decision: { state: "done", value: { output: saved } },
      });
      await expect(call(reconnected, read, { projectId: project.id })).resolves.toEqual(emptied);
      await expect(call(reconnected, read, { projectId: another.id })).resolves.toEqual({
        revision: 0,
        links: [],
      });
      expect((await reconnected.projects.background({ projectId: project.id })).policy).toEqual(
        policy,
      );
    } finally {
      await reconnected.close();
    }
  }, 30_000);
});

describe("Go Runtime with an empty plugin distribution", () => {
  const fixture = useRuntimeFixture({ packages: [], instructions: "" });

  it("lets an empty Session survive a refused Run without an installed model provider", async () => {
    expect((await fixture.client.plugins.list()).items).toEqual([]);
    const project = await fixture.client.projects.create({ name: "Core Project" });
    await expect(fixture.client.projects.get(project.id)).resolves.toEqual(project);
    const session = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      projectId: project.id,
    });
    const sessionId = asSessionId(session.card.session.id);
    await expect(
      fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "Start without a provider." }],
      }),
    ).rejects.toMatchObject({ data: { code: "model_unavailable" } });
    const snapshot = await fixture.client.sessions.snapshot({ sessionId });
    expect(snapshot.info).toEqual(session);
    expect(snapshot.info.card.activeRootId).toBeUndefined();
    expect(snapshot.info.card.lastRoot).toBeUndefined();
    expect(snapshot.items.items).toEqual([]);
    expect((await fixture.client.sessions.list()).items).toEqual([session.card]);
  });

  it("invalidates existing openings and rejects new roots in an archived Project", async () => {
    const { client } = fixture;
    const project = await client.projects.create({ name: "Archive admission" });
    const opening = { projectId: project.id, workspaceId: fixture.workspaceId };
    const { card } = await client.sessions.create(opening);
    const sessionId = asSessionId(card.session.id);
    const existing = await fixture.startTarget(sessionId);
    const { events } = await watchCatalog(client, { topics: [{ name: "sessions", sessionId }] });
    const archived = await client.projects.update({
      projectId: project.id,
      version: project.version,
      archived: true,
    });
    await nextSingleSessionChange(events, "sessions", sessionId);
    const current = await client.sessions.get(sessionId);
    expect(current.current.start).toEqual({ reason: "binding_invalid" });
    const input = [{ kind: "text" as const, text: "must stay unstarted" }];
    for (const target of [existing, { kind: "new" as const, opening }]) {
      await expect(client.runs.start({ target, input })).rejects.toMatchObject({
        data: { code: "binding_invalid" },
      });
    }
    expect((await client.runs.list({ sessionId })).items).toEqual([]);
    await client.projects.update({
      projectId: project.id,
      version: archived.version,
      archived: false,
    });
    const reopened = await fixture.startTarget(sessionId);
    expect(reopened.condition).not.toEqual(existing.condition);
    await expect(client.runs.start({ target: existing, input })).rejects.toMatchObject({
      data: { code: "condition_stale" },
    });
  }, 30000);

  it("observes a Project once when it moves between active and archived", async () => {
    const project = await fixture.client.projects.create({ name: "Archive during a catalog read" });
    const activeRead = Promise.withResolvers<void>();
    const releaseArchived = Promise.withResolvers<void>();
    const scopes: Array<boolean | undefined> = [];
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method !== "projects.list") return fetch(url, init);
      const request = JSON.parse(String(init?.body)) as { params: { archived?: boolean } };
      const archived = request.params.archived;
      scopes.push(archived);
      if (archived === true) await releaseArchived.promise;
      const response = await fetch(url, init);
      if (archived !== true) activeRead.resolve();
      return response;
    });
    const reading = readRuntimeProjectSummaries(client);
    try {
      await within(activeRead.promise, "the first valid catalog response");
      await fixture.client.projects.update({
        projectId: project.id,
        version: project.version,
        archived: true,
      });
      releaseArchived.resolve();

      const visible = (await reading).filter(({ id }) => id === project.id);
      expect(visible).toHaveLength(1);
      expect(scopes).toEqual([undefined]);
      expect(
        (await readRuntimeProjectSummaries(fixture.client)).find(({ id }) => id === project.id),
      ).toMatchObject({ archived: true });
    } finally {
      releaseArchived.resolve();
      await reading.catch(() => {});
      await client.close();
    }
  }, 30_000);

  it("keeps continuation cursors in the chosen archive scope", async () => {
    const active = await fixture.client.projects.create({ name: "Active Project catalog entry" });
    const archived = await fixture.client.projects.create({
      name: "Archived Project catalog entry",
    });
    await fixture.client.projects.update({
      projectId: archived.id,
      version: archived.version,
      archived: true,
    });

    const catalog = fixture.client.projects.list({ limit: 1 });
    const first = await catalog;
    const { next } = first;
    delete first.next;
    if (!next) throw new Error("the full catalog should span two pages");
    await expect(
      fixture.client.projects.list({ limit: 1, cursor: next, archived: false }),
    ).rejects.toMatchObject({ data: { code: "cursor_invalid" } });
    await expect(
      fixture.client.projects.list({ limit: 1, cursor: next, archived: true }),
    ).rejects.toMatchObject({ data: { code: "cursor_invalid" } });
    // This fits the wire length in characters. Runtime owns the token format.
    await expect(
      fixture.client.projects.list({ cursor: "📄".repeat(MAXIMUM_PAGINATION_CURSOR_CHARACTERS) }),
    ).rejects.toMatchObject({ data: { code: "cursor_invalid" } });

    const ids = async (scope: { archived: boolean }) =>
      (await fixture.client.projects.list({ limit: 1, ...scope }).autoPagingToArray()).map(
        ({ id }) => id,
      );
    const all = (await catalog.autoPagingToArray()).map(({ id }) => id);
    expect(all.filter((id) => id === active.id || id === archived.id)).toEqual([
      archived.id,
      active.id,
    ]);
    expect(all).toHaveLength(new Set(all).size);
    const activeIds = await ids({ archived: false });
    expect(activeIds).toContain(active.id);
    expect(activeIds).not.toContain(archived.id);
    const archivedIds = await ids({ archived: true });
    expect(archivedIds).toContain(archived.id);
    expect(archivedIds).not.toContain(active.id);
  }, 30_000);
});
