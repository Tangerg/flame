import { describe, expect, it } from "vitest";
import { QueryObserver } from "@tanstack/react-query";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { type FlameClient } from "@flame/runtime-client";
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
import { useRuntimeFixture } from "./fixture";
import { within } from "./observation";

describe("Go Runtime ↔ HTTP ↔ Web Projects", () => {
  const fixture = useRuntimeFixture("projects");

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
      ).rejects.toMatchObject({ data: { type: "revision_conflict" } });
      await expect(fixture.client.projects.get(created.id)).resolves.toEqual(latest);
    } finally {
      release.resolve();
      await edit?.catch(() => {});
      queryClient.removeQueries({ queryKey });
      await editing.close();
    }
  }, 30_000);

  it("rereads the open Project catalog before returning a created identity", async () => {
    const queryKey = [PROJECTS_KEY];
    const observer = new QueryObserver(queryClient, {
      queryKey,
      queryFn: ({ signal }) => readRuntimeProjectSummaries(fixture.client, signal),
    });
    const unsubscribe = observer.subscribe(() => {});
    try {
      await observer.refetch({ throwOnError: true });
      const commands = createRuntimeProjectCommands(() => fixture.client);
      const id = await commands.create("New Project from the real command binding");
      const saved = await fixture.client.projects.get(id);
      expect(observer.getCurrentResult().data?.find((project) => project.id === id)).toMatchObject({
        id,
        name: saved.name,
        revision: saved.revision,
      });
    } finally {
      unsubscribe();
      queryClient.removeQueries({ queryKey });
    }
  }, 30_000);

  it("keeps GitHub review links and their original receipt with the captured Project", async () => {
    const project = await fixture.client.projects.create({ name: "Project with saved reviews" });
    const another = await fixture.client.projects.create({ name: "Independent review project" });
    const rows = await fixture.client.plugins.list();
    const installation = rows.data.find((item) => item.selected.name === "flame.github");
    if (!installation) throw new Error("the GitHub package was not installed");
    expect(installation.selected.components).toContainEqual(
      expect.objectContaining({
        id: "github-reviews",
        placement: "projectView",
      }),
    );
    await fixture.awaitMCPTools(
      { origin: { type: "installation", installationId: installation.id }, name: "github" },
      (tools) => tools.some((tool) => tool.name === "review_work"),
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

  it("opens a fresh core store and refuses new Sessions that need a model provider", async () => {
    expect((await fixture.client.plugins.list()).data).toEqual([]);
    const project = await fixture.client.projects.create({ name: "Core Project" });
    await expect(fixture.client.projects.get(project.id)).resolves.toEqual(project);
    await expect(
      fixture.client.sessions.create({ workspace: { path: fixture.root }, projectId: project.id }),
    ).rejects.toMatchObject({ data: { type: "plugin_unavailable" } });
    expect((await fixture.client.sessions.list()).data).toEqual([]);
  });
});
