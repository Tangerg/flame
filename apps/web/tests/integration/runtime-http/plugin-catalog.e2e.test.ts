import { appendFile, cp, readFile } from "node:fs/promises";
import { join } from "node:path";
import { authorTestPackage, uploadTestPackage } from "./transfer";
import { lookupKey } from "./transportFaults";

import { readComponentModule } from "./componentRealm";
import { QueryObserver } from "@tanstack/react-query";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ContributionScope } from "@/extensions/contributionScope";
import { usePluginErrorStore } from "@/extensions/errors";
import { createRuntimeConnectionProjection } from "@/features/connection/adapters/runtimeConnectionProjection";
import { createSidecarClient, type FlameClient } from "@flame/runtime-client";
import { HTTP_HEADERS, type PluginInstallation } from "@flame/runtime-client/wire";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { DATA_PROVIDER } from "@/extensions/dataProvider";
import { dataKey } from "@/extensions/dataQuery";
import { definePlugin } from "@/extensions/definePlugin";
import { contributionsTo } from "@/extensions/kernel";
import { runtimeServiceInspector } from "@/features/connection/adapters/runtimeServiceInspector";
import { RUNTIME_SERVER_SCOPE, RUNTIME_STREAM } from "@/features/connection/public/services";
import { createInstalledPluginLoader } from "@/features/plugins";
import { createInstalledPlugins } from "@/features/plugins/installedPlugins";
import {
  PACKAGES_KEY,
  type PackageOperations,
  PROVIDERS_KEY,
  installationTarget,
  packageScopedId,
} from "@/features/plugins/application/packages";
import { WORKSPACE_VIEW } from "@/features/workspace/public/views";
import {
  acceptRelease,
  discardRelease,
  setPluginEnabled,
  stageRelease,
} from "@/features/plugins/application/pluginTasks";
import { createAppearanceStore } from "@/features/theme/adapters/appearanceStore";
import { createWorkspaceEventsPlugin } from "@/features/workspace/events";
import { createWorkspace } from "@/features/workspace/adapters/workspace";
import { createAppearanceProjection } from "@/lib/appearance";
import { createMemoryNavigator } from "@/test/memoryNavigator";
import { queryClient } from "@/lib/queryClient";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { awaitRun, within } from "./observation";
import { TOOL_RESULT_RENDERER } from "@/features/chat/public/tools/types";
import { toolRenderers } from "@/features/chat/tools/application/toolResultRenderer";
import { openWebSession } from "./webSessionFixture";

describe("Go Runtime ↔ HTTP ↔ Web: installed package catalogs", () => {
  const fixture = useRuntimeFixture({
    packages: ["memory", "project-background", "trajectory", "providers", "deliverables"],
  });

  beforeEach(() => localStorage.clear());

  function createCatalog(client: () => FlameClient) {
    const workspace = createWorkspace(
      createMemoryNavigator(),
      { kind: "web", openPath: async () => false, revealPath: async () => false },
      () => false,
    );
    const appearance = createAppearanceStore();
    const namespace = fixture.discovery.scope;
    const installed = createInstalledPlugins(
      {
        client,
        useStoreNamespace: () => namespace,
        openBrowserRealmClient: async (_generation, browser, source, signal) =>
          browser && source
            ? fixture.openBrowserClient(browser, source, signal)
            : fixture.createRuntimeClient(undefined, browser),
      },
      workspace.access,
      {
        preference: {
          read: appearance.getState,
          edit: appearance.getState,
          subscribe: appearance.subscribe,
        },
        appearance: createAppearanceProjection(),
        system: { scheme: () => "light", subscribe: () => () => {} },
        fonts: { isAvailable: () => false, hasTabularFigures: () => false },
      },
      async () => {
        throw new Error("the test does not save files");
      },
    );
    return { installed, workspace };
  }

  async function startCatalog(client: FlameClient, sessionId = "") {
    const web = openWebSession(client, sessionId);
    const sidecar = createSidecarClient({ baseUrl: fixture.baseUrl });
    web.connection.start(runtimeServiceInspector({ endpoint: fixture.baseUrl, client, sidecar }));
    const { installed, workspace } = createCatalog(() => client);
    const host = await startKernel([
      definePlugin({
        name: "flame.test.runtime-stream",
        provides: { stream: RUNTIME_STREAM, scope: RUNTIME_SERVER_SCOPE },
        setup: () => ({ stream: web.connection.stream, scope: web.connection.scope }),
      }),
      createWorkspaceEventsPlugin(web.agent.access, web.connection.capabilities, () => client),
      createInstalledPluginLoader(installed),
    ]);
    return {
      web,
      installed,
      async closeCatalog() {
        await stopKernel(host);
        queryClient.removeQueries({ queryKey: dataKey(PACKAGES_KEY) });
        await installed.dispose();
        workspace.dispose();
        web.dispose();
      },
    };
  }

  it("installs the background panel separately from the Project policy", async () => {
    const panel = await fixture.packageNamed("flame.project-background");
    if (!panel?.enabled) throw new Error("Background work was not installed and enabled");
    const component = panel.release.components.find(
      ({ id, placement, scope }) =>
        id === "background" && placement === "projectView" && scope === "client",
    );
    if (!component) throw new Error("Background work was not declared for Project Home");
    const resource = {
      installationId: panel.id,
      release: panel.selected.digest,
      componentId: component.id,
      path: component.entry,
    };
    const module = await readComponentModule(fixture, resource, {
      scope: "client",
      clientId: crypto.randomUUID(),
    });
    expect(module.length).toBeGreaterThan(0);

    const { id } = await fixture.client.projects.create({ name: "Independent background policy" });
    const { policy } = await fixture.client.projects.background({ projectId: id });
    expect(policy).toEqual({ version: "0", paused: false, maxActive: 2, maxDailyRuns: 20 });
    const rejected = await fixture.postRPC(
      "projects.setBackground",
      { projectId: id, policy: { ...policy, maxActive: 33, maxDailyRuns: 1001 } },
      { commandKey: crypto.randomUUID() },
    );
    expect(await rejected.json()).toMatchObject({
      error: {
        data: {
          code: "policy_invalid",
          field: "/policy/maxActive",
          message: expect.stringContaining("/policy/maxDailyRuns"),
        },
      },
    });
    await expect(fixture.client.projects.background({ projectId: id })).resolves.toMatchObject({
      policy,
    });

    const paused = { ...policy, paused: true, maxActive: 32, maxDailyRuns: 1000 };
    const saved = await fixture.client.projects.setBackground({
      projectId: id,
      policy: paused,
    });
    expect(saved).toEqual({ ...paused, version: expect.any(String) });
    expect(saved.version).not.toEqual(policy.version);
    const disabled = await fixture.client.plugins.setEnabled({
      ...installationTarget(panel),
      enabled: false,
    });
    try {
      expect(
        (await fixture.client.plugins.list()).items.find(({ id }) => id === panel.id)?.enabled,
      ).toBe(false);
      await expect(fixture.client.plugins.asset(resource)).rejects.toMatchObject({
        data: { code: "asset_forbidden" },
      });
      await expect(fixture.client.projects.background({ projectId: id })).resolves.toMatchObject({
        policy: saved,
      });
    } finally {
      await fixture.client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
    }
  });

  it.each(["initial", "connected", "failed cleanup"] as const)(
    "retires a rejected installed generation (%s)",
    async (phase) => {
      const connection = createRuntimeConnectionProjection();
      const client = fixture.client;
      const sidecar = createSidecarClient({ baseUrl: fixture.baseUrl });
      const inspector = runtimeServiceInspector({
        endpoint: fixture.baseUrl,
        client,
        sidecar,
      });
      const admit = Promise.withResolvers<void>();
      let restarts = 0;
      connection.start({
        async inspect(signal) {
          await admit.promise;
          const inspection = await inspector.inspect(signal);
          return {
            ...inspection,
            processGeneration: `${inspection.processGeneration}.${restarts}`,
          };
        },
      });
      const rollback = Promise.withResolvers<void>();
      const retiring = Promise.withResolvers<void>();
      const retried = Promise.withResolvers<void>();
      const cleanupError = "generation resource refused release";
      const cleanupReported = Promise.withResolvers<void>();
      const stopReports = usePluginErrorStore.subscribe(({ log }) => {
        if (
          log.at(-1)?.message.includes(cleanupError) ||
          log.at(-1)?.detail?.includes(cleanupError)
        ) {
          cleanupReported.resolve();
        }
      });
      let attempts = 0;
      const unavailable = new Proxy(client, {
        get(target, key) {
          if (key === "plugins") throw new Error("injected generation registration failure");
          return Reflect.get(target, key);
        },
      });
      const { installed, workspace } = createCatalog(() => {
        if (++attempts === 1) return unavailable;
        retried.resolve();
        return client;
      });
      const scopeFor = ContributionScope.prototype.within;
      let armed = true;
      const inject = vi.spyOn(ContributionScope.prototype, "within").mockImplementation(function (
        this: ContributionScope,
        lifetime,
      ) {
        if (armed && connection.stream.connectionGeneration()) {
          armed = false;
          lifetime.defer(async () => {
            retiring.resolve();
            await rollback.promise;
            if (phase === "failed cleanup") throw new Error(cleanupError);
          });
        }
        return scopeFor.call(this, lifetime);
      });
      let host: Awaited<ReturnType<typeof startKernel>> | undefined;
      try {
        if (phase !== "connected") {
          admit.resolve();
          await connection.status.refresh();
        }
        host = await startKernel([
          definePlugin({
            name: "test.runtime-generations",
            provides: { stream: RUNTIME_STREAM },
            setup: () => ({ stream: connection.stream }),
          }),
          createInstalledPluginLoader(installed),
        ]);
        if (phase === "connected") {
          admit.resolve();
          await connection.status.refresh();
        }
        await within(retiring.promise, "generation rollback");
        const previous = connection.stream.connectionGeneration();
        if (!previous) throw new Error("missing first generation");
        restarts++;
        connection.stream.reportConnectionLoss(previous);
        await connection.status.refresh();
        expect(attempts).toBe(1);
        rollback.resolve();
        if (phase === "failed cleanup") {
          await within(cleanupReported.promise, "failed retirement diagnostic");
          await expect(installed.dispose()).rejects.toThrow();
          expect(installed.access.captureOperations()).toBeNull();
          expect(attempts).toBe(1);
        } else {
          await within(retried.promise, "next installed generation");
          expect(installed.access.captureOperations()).not.toBeNull();
          const reader = contributionsTo(DATA_PROVIDER)
            .get()
            .find(({ key }) => key === PACKAGES_KEY);
          await expect(reader?.value.fetcher()).resolves.not.toHaveLength(0);
        }
      } finally {
        admit.resolve();
        rollback.resolve();
        try {
          if (host && phase === "failed cleanup") {
            await expect(stopKernel(host)).rejects.toThrow();
          } else if (host) {
            await stopKernel(host);
          }
        } finally {
          inject.mockRestore();
          stopReports();
          workspace.dispose();
          connection.dispose();
        }
      }
    },
    30_000,
  );

  async function packageOperations(installed: ReturnType<typeof createInstalledPlugins>) {
    const ready = Promise.withResolvers<PackageOperations>();
    const check = () => {
      const operations = installed.access.captureOperations();
      if (operations) ready.resolve(operations);
    };
    const stop = contributionsTo(DATA_PROVIDER).subscribe(check);
    try {
      check();
      return await within(ready.promise, "the package commands to be installed");
    } finally {
      stop();
    }
  }

  it("retires the plugin task before the answer to a committed command arrives", async () => {
    const plugin = await fixture.packageNamed("flame.trajectory");
    if (!plugin.enabled) throw new Error("the bundled trajectory package is disabled");
    const pending = Promise.withResolvers<AbortSignal | null | undefined>();
    const release = Promise.withResolvers<void>();
    const keys: (string | null)[] = [];
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "plugins.setEnabled") {
        keys.push(rpcCommandKey(init?.body));
        pending.resolve(init?.signal);
        await release.promise;
      }
      return response;
    });
    const { installed, closeCatalog } = await startCatalog(client);
    try {
      const operations = await packageOperations(installed);
      const task = setPluginEnabled(operations, plugin, false);
      const request = await within(pending.promise, "the plugin change to commit");
      await within(installed.dispose(), "the package commands to retire");
      await expect(within(task, "the plugin task to retire")).resolves.toBeUndefined();
      expect(request?.aborted).toBe(true);
      expect(keys).toEqual([expect.any(String)]);
      await expect(fixture.client.commands.get({ key: keys[0]! })).resolves.toMatchObject({
        state: "accepted",
      });
    } finally {
      release.resolve();
      await closeCatalog();
      await client.close();
      const changed = await fixture.getInstallation(plugin.id);
      await fixture.client.plugins.setEnabled({ ...installationTarget(changed), enabled: true });
    }
  }, 30_000);

  it.each(["check", "retire"] as const)(
    "settles the task waiting for an unanswered provider selection (%s)",
    async (action) => {
      const [provider] = await fixture.client.bindings
        .roles({ role: "flame.compaction.v1" })
        .autoPagingToArray();
      if (!provider?.resolved) {
        throw new Error("Runtime did not select its bundled compaction provider");
      }
      const request = {
        role: provider.role,
        version: provider.version,
        selected: provider.resolved,
      };
      const checking = Promise.withResolvers<void>();
      const releaseCheck = Promise.withResolvers<void>();
      const commandKeys: (string | null)[] = [];
      const lookupKeys: string[] = [];
      let loseOriginal = true;
      let continued = 0;
      const client = fixture.createRuntimeClient(async (url, init) => {
        const headers = new Headers(init?.headers);
        const lookup = lookupKey(init);
        if (lookup) {
          if (loseOriginal) throw new TypeError("selection lookup unavailable");
          lookupKeys.push(lookup);
          checking.resolve();
          await releaseCheck.promise;
          return fetch(url, init);
        }
        if (headers.get(HTTP_HEADERS.method) !== "bindings.choose") return fetch(url, init);
        commandKeys.push(rpcCommandKey(init?.body));
        const response = await fetch(url, init);
        await response.arrayBuffer();
        throw new TypeError("the original provider selection response was lost");
      });
      const { installed, closeCatalog } = await startCatalog(client);
      try {
        const { commands } = await packageOperations(installed);
        const unanswered = Promise.withResolvers<() => void>();
        const unsubscribe = commands.subscribe(() => {
          const state = commands.snapshot().get(provider.role);
          if (state?.phase === "unanswered" && !state.isChecking) unanswered.resolve(state.check);
        });
        const choose = () =>
          commands.run(provider.role, async (send) => {
            const selection = await send(client.bindings.choose, request);
            continued++;
            return selection;
          });
        const task = choose();
        const check = await within(unanswered.promise, "the lost answer being noticed");
        unsubscribe();
        expect(continued).toBe(0);
        loseOriginal = false;
        if (action === "retire") {
          await installed.dispose();
          await expect(
            within(task, "the waiting task to retire with its owner"),
          ).resolves.toBeUndefined();
          check();
          expect(continued).toBe(0);
          expect(commandKeys).toEqual([expect.any(String)]);
          expect(lookupKeys).toEqual([]);
          await expect(
            fixture.client.commands.get({ key: commandKeys[0]! }),
          ).resolves.toMatchObject({
            state: "accepted",
          });
          return;
        }
        check();
        await within(checking.promise, "the original selection check");
        check();
        await expect(choose()).resolves.toBeUndefined();
        expect(continued).toBe(0);
        releaseCheck.resolve();
        await expect(within(task, "the accepted provider selection")).resolves.toMatchObject({
          role: request.role,
          resolved: request.selected,
        });
        expect(commandKeys).toEqual([expect.any(String)]);
        expect(lookupKeys).toEqual(commandKeys);
        expect(commands.snapshot().has(provider.role)).toBe(false);
        expect(continued).toBe(1);
        await expect(fixture.client.bindings.roles({ role: request.role })).resolves.toMatchObject({
          items: [expect.objectContaining({ role: request.role, resolved: request.selected })],
        });
      } finally {
        releaseCheck.resolve();
        await closeCatalog();
        await client.close();
      }
    },
    30_000,
  );

  it("keeps healthy views live when one release and the role catalog fail independently", async () => {
    const failed = await fixture.packageNamed("flame.project-background");
    const healthy = await fixture.packageNamed("flame.trajectory");
    const memory = await fixture.packageNamed("flame.memory");
    const healthyID = packageScopedId(healthy.id, "trajectory");
    const failedID = packageScopedId(failed.id, "background");
    let roles = 0;
    let failRelease = true;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "bindings.roles") {
        roles++;
        return new Response(null, { status: 503 });
      }
      if (
        method === "plugins.release" &&
        failRelease &&
        (JSON.parse(String(init?.body)) as { params: { installationId: string } }).params
          .installationId === failed.id
      ) {
        return new Response(null, { status: 503 });
      }
      return fetch(url, init);
    });
    const views = contributionsTo(WORKSPACE_VIEW);
    const view = (id: string) => views.get().find((row) => row.value.id === id);
    const admitted = Promise.withResolvers<void>();
    const recovered = Promise.withResolvers<void>();
    const observe = () => {
      if (view(healthyID)) admitted.resolve();
      if (view(failedID)) recovered.resolve();
    };
    const stop = views.subscribe(observe);
    const { closeCatalog } = await startCatalog(client);
    try {
      observe();
      await within(admitted.promise, "the unaffected view being installed");
      expect(view(failedID)).toBeUndefined();
      expect(roles).toBe(0);
      const original = view(healthyID);
      const providers = contributionsTo(DATA_PROVIDER)
        .get()
        .find(({ key }) => key === PROVIDERS_KEY);
      if (!providers) throw new Error("missing independent role reader");
      await expect(providers.value.fetcher()).rejects.toThrow();
      expect(roles).toBe(1);
      expect(view(healthyID)).toBe(original);
      failRelease = false;
      const disabled = await fixture.client.plugins.setEnabled({
        ...installationTarget(memory),
        enabled: false,
      });
      try {
        await within(
          recovered.promise,
          "the unavailable release being admitted on a catalog change",
        );
        expect(view(healthyID)).toBe(original);
        expect(roles).toBe(1);
      } finally {
        await fixture.client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
      }
    } finally {
      stop();
      await closeCatalog();
      await client.close();
    }
  }, 30_000);

  function packageQuery() {
    const providers = contributionsTo(DATA_PROVIDER);
    const packageProvider = () => providers.get().find(({ key }) => key === PACKAGES_KEY);
    const options = {
      queryKey: dataKey(PACKAGES_KEY),
      queryFn: ({ signal }: { signal: AbortSignal }) => {
        const current = packageProvider();
        if (!current) throw new Error("the Runtime package provider was removed");
        return current.value.fetcher(undefined, signal) as Promise<PluginInstallation[]>;
      },
      staleTime: Infinity,
    };
    return { packageProvider, options };
  }

  it("keeps the catalog read from observation when the plugin change answers later", async () => {
    const plugin = await fixture.packageNamed("flame.trajectory");
    if (!plugin.enabled) throw new Error("the bundled trajectory package is disabled");
    const release = Promise.withResolvers<void>();
    let lists = 0;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
      if (method === "plugins.list") lists++;
      const response = await fetch(url, init);
      if (method === "plugins.setEnabled") {
        await release.promise;
      }
      return response;
    });
    const { installed, closeCatalog } = await startCatalog(client);
    const { options } = packageQuery();
    try {
      const operations = await packageOperations(installed);
      let reads = 0;
      const observer = new QueryObserver(queryClient, {
        ...options,
        queryFn: ({ signal }) => {
          reads++;
          return options.queryFn({ signal });
        },
      });
      const ready = Promise.withResolvers<void>();
      const updated = Promise.withResolvers<void>();
      const close = observer.subscribe(({ data, error, isFetching }) => {
        if (error) {
          if (data) updated.reject(error);
          else ready.reject(error);
          return;
        }
        if (isFetching) return;
        const item = data?.find(({ id }) => id === plugin.id);
        if (item?.enabled) ready.resolve();
        if (item?.enabled === false) updated.resolve();
      });
      try {
        await within(ready.promise, "the initial plugin settings");
        const before = lists;
        const change = setPluginEnabled(operations, plugin, false);
        await within(updated.promise, "the observed plugin change before its reply");
        const afterChange = reads;
        release.resolve();
        await expect(change).resolves.toMatchObject({ id: plugin.id, enabled: false });
        expect(reads).toBe(afterChange);
        await expect(setPluginEnabled(operations, plugin, true)).resolves.toBeUndefined();
        expect(reads).toBe(afterChange);
        expect(lists - before).toBe(1);
        expect(observer.getCurrentResult().data?.find(({ id }) => id === plugin.id)?.enabled).toBe(
          false,
        );
      } finally {
        close();
      }
    } finally {
      release.resolve();
      await closeCatalog();
      await client.close();
      const changed = await fixture.getInstallation(plugin.id);
      await fixture.client.plugins.setEnabled({ ...installationTarget(changed), enabled: true });
    }
  }, 30_000);

  it("does not publish a stale catalog after a newer settings query or a lost connection", async () => {
    const initial = await fixture.packageNamed("flame.trajectory");
    if (!initial.enabled) throw new Error("the bundled trajectory package is not enabled");
    const oldRead = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    let heldFirstRead = false;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const isCatalog = new Headers(init?.headers).get(HTTP_HEADERS.method) === "plugins.list";
      const response = await fetch(url, init);
      if (isCatalog && !heldFirstRead) {
        heldFirstRead = true;
        oldRead.resolve();
        await release.promise;
      }
      return response;
    });
    const healthy = await fixture.packageNamed("flame.project-background");
    const healthyID = packageScopedId(healthy.id, "background");
    const viewID = packageScopedId(initial.id, "trajectory");
    const views = contributionsTo(WORKSPACE_VIEW);
    const ready = Promise.withResolvers<void>();
    const admitted: string[] = [];
    const stop = views.subscribe(() => {
      const rows = views.get();
      if (rows.some(({ value }) => value.id === viewID)) admitted.push(viewID);
      if (rows.some(({ value }) => value.id === healthyID)) ready.resolve();
    });
    const { web, closeCatalog } = await startCatalog(client);
    try {
      await within(oldRead.promise, "the original realization catalog read");
      const { packageProvider, options } = packageQuery();
      const publication = packageProvider();
      if (!publication) throw new Error("the package query did not register its Runtime provider");
      const observed: boolean[] = [];
      const observer = new QueryObserver(queryClient, options);
      const refreshed = Promise.withResolvers<void>();
      const close = observer.subscribe(({ data, error, isFetchedAfterMount, isFetching }) => {
        const installation = data?.find(({ id }) => id === initial.id);
        if (installation) observed.push(installation.enabled);
        if (error) {
          refreshed.reject(error);
        } else if (isFetchedAfterMount && !isFetching) {
          refreshed.resolve();
        }
      });
      try {
        const disabled = await fixture.client.plugins.setEnabled({
          ...installationTarget(initial),
          enabled: false,
        });
        await within(
          Promise.all([refreshed.promise, ready.promise]),
          "settings and views to receive the new catalog while the original reply is held",
        );
        const fresh = await queryClient.fetchQuery(options);
        expect(fresh.find(({ id }) => id === initial.id)?.enabled).toBe(false);
        release.resolve();

        // A gap in the connection must not take away what the Runtime already installed.
        const original = web.connection.stream.connectionGeneration();
        if (!original) throw new Error("the installed catalog lost its connection");
        web.connection.stream.reportConnectionLoss(original);
        expect(packageProvider()).toBe(publication);
        await web.connection.status.refresh();
        expect(web.connection.stream.connectionGeneration()).not.toBe(original);
        expect(packageProvider()).toBe(publication);
        const rows = (await publication.value.fetcher()) as PluginInstallation[];
        expect(rows.find(({ id }) => id === initial.id)?.enabled).toBe(false);
        expect(observed).toContain(false);
        expect(observed).not.toContain(true);
        expect(admitted).toEqual([]);
        expect(observer.getCurrentResult().data?.find(({ id }) => id === initial.id)?.enabled).toBe(
          false,
        );
        await fixture.client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
      } finally {
        close();
      }
    } finally {
      stop();
      release.resolve();
      await closeCatalog();
      await client.close();
    }
  }, 30_000);

  it("acts on the release reviewed in this task when the staged release changes elsewhere", async () => {
    const original = await fixture.packageNamed("flame.trajectory");
    const directory = join(fixture.root, "trajectory-update");
    await cp(join(fixture.shippedPluginsDirectory, "trajectory"), directory, { recursive: true });
    const manifest = join(directory, "plugin.json");
    const archive = directory + "-reviewed.zip";
    await appendFile(manifest, "\n");
    await authorTestPackage(directory, "-archive", archive);
    const choice = new File([new Uint8Array(await readFile(archive))], "update.zip");
    const { installed, closeCatalog } = await startCatalog(fixture.client);
    try {
      const operations = await packageOperations(installed);
      const reviewed = await stageRelease(operations, original, choice);
      if (!reviewed?.staged) throw new Error("missing the staged trajectory update");
      const installationId = original.id;
      const release = await fixture.client.plugins.release({
        installationId,
        release: reviewed.staged.digest,
      });
      await appendFile(manifest, "\n");
      const replacement = await fixture.client.plugins.stage({
        installationId,
        version: reviewed.version,
        source: await uploadTestPackage(fixture.client, directory),
      });
      expect(replacement.staged?.digest).not.toBe(release.release);
      await expect(
        acceptRelease(operations, reviewed, release, { pause: false }),
      ).resolves.toBeUndefined();
      await expect(discardRelease(operations, reviewed)).resolves.toBeUndefined();
      const latest = await fixture.getInstallation(installationId);
      expect(latest.selected.digest).toBe(original.selected.digest);
      expect(latest.staged?.digest).toBe(replacement.staged!.digest);
      const next = await fixture.client.plugins.release({
        installationId,
        release: latest.staged!.digest,
      });
      const result = await acceptRelease(operations, latest, next, { pause: false });
      expect(result?.selected.digest).toBe(next.release);
      expect(result?.release).toEqual(next);
      expect((await fixture.getInstallation(installationId)).selected.digest).toBe(next.release);
    } finally {
      await closeCatalog();
    }
  }, 30_000);

  it("offers the document renderer only for results from its own release", async () => {
    const original = await fixture.packageNamed("flame.deliverables");
    const { identity: tool } = await fixture.awaitTool(
      { installationId: original.id },
      "deliverables_create",
    );
    await fixture.client.rules.put({
      spec: { tool, scope: "global", subject: { kind: "all" }, decision: "allow" },
    });
    const started = await fixture.client.runs.start({
      target: { kind: "new", opening: { workspaceId: fixture.workspaceId } },
      input: [{ kind: "text", text: "E2E_PUBLISH_DOCUMENT" }],
    });
    await awaitRun(fixture.client, started);
    const id = packageScopedId(original.id, "result-create");
    const candidates = async () => {
      const renderers = contributionsTo(TOOL_RESULT_RENDERER);
      const ready = Promise.withResolvers<void>();
      const observe = () => {
        if (renderers.get().some(({ value }) => value.id === id)) ready.resolve();
      };
      const stop = renderers.subscribe(observe);
      const { web, closeCatalog } = await startCatalog(fixture.client, started.sessionId);
      try {
        observe();
        await within(ready.promise, "the document renderer to be registered");
        await web.agent.access.synchronizeRewrittenSessionView(started.sessionId);
        const { toolCalls } = web.agent.dependencies.view.getCurrentView();
        const call = Object.values(toolCalls).find((item) => item.name === tool.name);
        if (!call) throw new Error("Missing document result");
        expect(call.source).toEqual(tool);
        return toolRenderers(
          renderers.get().map(({ value }) => value),
          call,
        )?.candidates.map(({ id }) => id);
      } finally {
        stop();
        await closeCatalog();
      }
    };

    expect(await candidates()).toEqual([id]);
    await fixture.stopRuntimeProcess();
    await fixture.rebuildPackage("deliverables");
    await fixture.startRuntimeProcess();
    const updated = await fixture.packageNamed("flame.deliverables");
    expect(updated.id).toBe(original.id);
    expect(updated.selected.digest).not.toBe(original.selected.digest);
    expect(await candidates()).toEqual([]);
  }, 30_000);
});
