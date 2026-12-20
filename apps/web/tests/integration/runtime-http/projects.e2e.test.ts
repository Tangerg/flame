import { mkdtemp } from "node:fs/promises";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { describe, expect, it, onTestFinished } from "vitest";
import { QueryObserver } from "@tanstack/react-query";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { asSessionId, type FlameClient } from "@flame/runtime-client";
import { parseJSON, stringifyJSON } from "@frame/sdk/json";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../../../../../plugins/github/package/io.github.tangerg.flame/contracts/methods.generated";
import {
  createRuntimeProjectCommands,
  readRuntimeProjectSummaries,
} from "@/features/projects/adapters/runtimeProjects";
import { PROJECTS_KEY, type ProjectSummary } from "@/features/projects/application/projectQueries";
import { queryClient } from "@/lib/queryClient";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import {
  nextSingleSessionChange,
  observeRuntimeEvent,
  watchRuntimeEvents,
  within,
} from "./observation";
import { openWebSession } from "./webSessionFixture";

describe("Go Runtime ↔ HTTP ↔ Web Projects", () => {
  const fixture = useRuntimeFixture("projects", { packages: ["github", "providers"] });

  it("creates a Project Session in the most recently active available workspace", async () => {
    const project = await fixture.client.projects.create({ name: "Workspace activity precision" });
    const first = await fixture.client.sessions.create({
      projectId: project.id,
      workspaceId: fixture.workspaceId,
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
          "UPDATE sessions SET created_at = ?, updated_at = ?, favorite = ? WHERE id = ?",
        );
        const second = BigInt(Date.parse("2026-01-02T03:04:05Z")) * 1_000_000n;
        update.run(second + 100_000_000n, second + 100_000_000n, 1, first.card.session.id);
        update.run(second + 100_000_001n, second + 100_000_001n, 0, later.card.session.id);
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
    const { events } = await watchRuntimeEvents(fixture.client, { topics: ["sessions.changed"] });
    const web = openWebSession(fixture.client, "");
    try {
      const created = await web.agent.access.createSession({ projectId: project.id });
      expect(created.kind).toBe("selected");
      if (created.kind === "selected") {
        await nextSingleSessionChange(events, "sessions.changed", created.sessionId);
        const session = await fixture.client.sessions.get(asSessionId(created.sessionId));
        expect(session.card.session.workspaceId).toBe(later.card.session.workspaceId);
      }
    } finally {
      web.dispose();
    }
  }, 30_000);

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
    const queryKey = [PROJECTS_KEY];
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
        expectedRevision: saved.revision,
        name: "Later Project update by another client",
      });
      await queryClient.invalidateQueries({ queryKey });
      expect((await read()).find((project) => project.id === created.id)).toMatchObject({
        id: latest.id,
        name: latest.name,
        revision: latest.revision,
      });

      release.resolve();
      await edit;
      expect(queryClient.getQueryData<ProjectSummary[]>(queryKey)).toEqual(
        expect.arrayContaining([
          expect.objectContaining({
            id: latest.id,
            name: latest.name,
            revision: latest.revision,
          }),
        ]),
      );
      await expect(
        commands.update(original, { instructions: "A draft based on the original revision" }),
      ).rejects.toMatchObject({ data: { type: "version_conflict" } });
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
    const keys: string[] = [];
    const creating = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      const headers = new Headers(init?.headers);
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
    const queryKey = [PROJECTS_KEY];
    const observer = new QueryObserver(queryClient, {
      queryKey,
      queryFn: ({ signal }) => readRuntimeProjectSummaries(fixture.client, signal),
    });
    const unsubscribe = observer.subscribe(() => {});
    try {
      await observer.refetch({ throwOnError: true });
      const commands = createRuntimeProjectCommands(() => creating);
      const original = await commands.create(name);
      if (original.kind !== "unconfirmed") throw new Error("the lost reply settled the command");
      const listMatching = async () =>
        (await fixture.client.projects.list().autoPagingToArray()).filter(
          (project) => project.name === name,
        );
      const committed = await listMatching();
      expect(committed).toHaveLength(1);
      const saved = committed[0]!;
      const { id } = saved;
      await expect(original.retry()).resolves.toEqual({ kind: "created", id });
      expect(keys).toEqual([keys[0], keys[0]]);
      expect((await listMatching()).map((project) => project.id)).toEqual([id]);
      expect(observer.getCurrentResult().data?.find((project) => project.id === id)).toMatchObject({
        id,
        name: saved.name,
        revision: saved.revision,
      });
      const independent = await commands.create(name);
      expect(independent).toMatchObject({ kind: "created" });
      expect(keys).toHaveLength(3);
      expect(keys[2]).not.toBe(keys[0]);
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
    const { events } = await watchRuntimeEvents(observer, { topics: ["projects.changed"] });
    const { policy } = await observer.projects.background.get(project.id);
    const saved = await fixture.client.projects.background.setPolicy({
      projectId: project.id,
      policy: { ...policy, paused: true },
    });
    await observeRuntimeEvent(events, "background policy change", (event) =>
      event.type === "projects.changed" ? event : undefined,
    );
    expect((await observer.projects.background.get(project.id)).policy).toEqual(saved);
  });

  it("keeps GitHub review links and their original receipt with the captured Project", async () => {
    const project = await fixture.client.projects.create({ name: "Project with saved reviews" });
    const another = await fixture.client.projects.create({ name: "Independent review project" });
    const rows = await fixture.client.plugins.list();
    const installation = rows.items.find((item) => item.selected.name === "flame.github");
    if (!installation) throw new Error("the GitHub package was not installed");
    expect(installation.selected.components).toContainEqual(
      expect.objectContaining({
        id: "github-reviews",
        placement: "projectView",
      }),
    );
    await fixture.awaitMCPTools(
      { origin: { type: "installation", installationId: installation.id }, name: "github" },
      (tools) => tools.some((tool) => tool.name === "get_review_work"),
    );
    const route = {
      installationId: installation.id,
      digest: installation.selected.digest,
      contribution: "github-operations",
      contract: CAPABILITY_JSON,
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
      const response = await client.plugins.call(
        { route: { ...route, method }, input: stringifyJSON(input) },
        key === undefined ? undefined : { idempotencyKey: key },
      );
      if (response.failure) throw new Error(response.failure.message);
      if (response.output === undefined) throw new Error("the GitHub operation omitted its output");
      const output: unknown = parseJSON(response.output);
      return output as MethodOutputs[M];
    };
    const policy = (await fixture.client.projects.background.get(project.id)).policy;
    const original = {
      projectId: project.id,
      revision: 0,
      links: [{ repository: "Owner/Repo", number: 42 }],
    };
    const saved = await call(fixture.client, write, original, "first-saved-review");
    expect(saved).toEqual({ revision: 1, links: [{ repository: "owner/repo", number: 42 }] });
    const emptied = await call(
      fixture.client,
      write,
      {
        projectId: project.id,
        revision: saved.revision,
        links: [],
      },
      "remove-saved-review",
    );
    expect(emptied).toEqual({ revision: 2, links: [] });
    const reconnected = fixture.createRuntimeClient();
    try {
      await expect(call(reconnected, write, original, "first-saved-review")).resolves.toEqual(
        saved,
      );
      await expect(call(reconnected, read, { projectId: project.id })).resolves.toEqual(emptied);
      await expect(call(reconnected, read, { projectId: another.id })).resolves.toEqual({
        revision: 0,
        links: [],
      });
      expect((await reconnected.projects.background.get(project.id)).policy).toEqual(policy);
    } finally {
      await reconnected.close();
    }
  }, 30_000);
});

describe("Go Runtime with an empty plugin distribution", () => {
  const fixture = useRuntimeFixture("empty-distribution", { packages: [], instructions: "" });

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
        sessionId,
        input: [{ type: "text", text: "Start without a provider." }],
      }),
    ).rejects.toMatchObject({ data: { type: "model_unavailable" } });
    const snapshot = await fixture.client.sessions.snapshot({ sessionId });
    expect(snapshot.info).toEqual(session);
    expect(snapshot.runs).toEqual([]);
    expect(snapshot.items).toEqual([]);
    expect((await fixture.client.sessions.list()).items).toEqual([session.card]);
  });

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
        expectedRevision: project.revision,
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
      expectedRevision: archived.revision,
      archived: true,
    });

    const { next } = await fixture.client.projects.list({ limit: 1 });
    if (!next) throw new Error("the full catalog should span two pages");
    await expect(
      fixture.client.projects.list({ limit: 1, cursor: next, archived: false }),
    ).rejects.toMatchObject({ data: { type: "invalid_params" } });
    await expect(
      fixture.client.projects.list({ limit: 1, cursor: next, archived: true }),
    ).rejects.toMatchObject({ data: { type: "invalid_params" } });

    const ids = async (scope?: { archived: boolean }) =>
      (await fixture.client.projects.list({ limit: 1, ...scope }).autoPagingToArray()).map(
        ({ id }) => id,
      );
    const all = await ids();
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
