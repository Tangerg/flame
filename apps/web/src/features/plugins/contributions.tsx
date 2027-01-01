import { SharedEffects } from "./ui/SharedEffects";
import { PendingTranscriptFind } from "./ui/PendingTranscriptFind";
import type { WorkspaceAccess } from "@/features/workspace/public/workspace";
import type { ThemeAccess } from "@/features/theme/public/theme";
import { ComponentModules } from "@/features/plugins/adapters/componentModules";
import { componentFailureScope } from "@/features/plugins/ui/InstalledComponent";
import { isCancellationReason, type ChildLifetime } from "dougong";
import { type FlameClient, RpcConnectionError } from "@flame/runtime-client";
import type { PluginInstallation, ReleaseID, Source } from "@flame/runtime-client/wire";
import type { ContributionScope } from "@/extensions/definePlugin";
import { DATA_PROVIDER, requiredParams } from "@/extensions/dataProvider";
import { ComponentCompositions } from "@/features/plugins/ui/ComponentCompositions";
import { PACKAGE_ID_PREFIX } from "@flame/component-sdk/view-reference";
import type { WorkbenchContext } from "@flame/component-sdk";
import { replaceCachedRead } from "@/lib/queryClient";
import { settleBeforeAbort } from "@/lib/asyncOwnership";
import { failureMessage } from "@/lib/diagnostics";
import { retainThemeSelection } from "@/features/theme/public/appearance";
import { reportPluginError } from "@/extensions/errors";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { createLocaleReconciler } from "@/features/i18n/public/locales";
import type { RuntimeProcess, RuntimeStream } from "@/features/connection/public/services";
import { TrackedCommands } from "@/features/plugins/application/trackedCommands";
import { PendingPluginCommands } from "@/features/plugins/application/pendingPluginCommands";
import {
  type InstalledPackage,
  BACKENDS_KEY,
  CATALOG_KEY,
  type InstalledPackageState,
  type PackageRealizationFailure,
  type PackageRealizationSettlement,
  INSTALLED_PLUGIN_LOADER,
  isPresented,
  PACKAGES_KEY,
  releaseID,
  operationBinding,
  packageScopedId,
  PROVIDERS_KEY,
  RELEASE_KEY,
  REQUIREMENTS_KEY,
} from "@/features/plugins/application/packages";
import { contributeComponent, contributeThemes, localeSources } from "./contributionKinds";

interface PackageHost {
  client: FlameClient;
  modules: ComponentModules;
  process: RuntimeProcess;
  workspace: WorkspaceAccess;
  themeAccess: ThemeAccess;
  saveFile: WorkbenchContext["saveFile"];
}

function createPackageReconciler({
  client,
  modules,
  process,
  workspace,
  themeAccess,
  saveFile,
  scope,
  moduleScope,
}: PackageHost & {
  scope: ContributionScope;
  /** Outlives one realization of the packages. */
  moduleScope: ContributionScope;
}) {
  const compositions = new ComponentCompositions(client, modules, process, moduleScope);
  const resources = new Map<string, { signature: string; lifetime: ChildLifetime }>();
  const reconcileLocales = createLocaleReconciler(scope, (error) =>
    reportPluginError(INSTALLED_PLUGIN_LOADER, "setup", error),
  );
  const contributeInstallation = (lifetime: ContributionScope, installation: InstalledPackage) => {
    const release = installation.release;
    for (const entry of release.components) {
      if (entry.placement === "export") continue;
      const component = {
        installationId: installation.id,
        release: release.release,
        componentId: entry.id,
      };
      const hosted = modules.component(moduleScope, process, installation, entry);
      contributeComponent(
        {
          lifetime,
          installation,
          entry,
          id: packageScopedId(installation.id, entry.id),
          failureScope: componentFailureScope(component, process),
          modules,
          rendering: {
            entry: hosted.component,
            reload: hosted.reload,
            component,
            process,
            compose: compositions.renderer(lifetime, [component]),
            saveFile,
            resources: hosted.signal,
            runtime: client,
            binding: operationBinding(installation, entry),
            lifetime,
          },
        },
        workspace,
      );
    }
    contributeThemes(themeAccess, lifetime, installation);
  };
  return async (
    installations: InstalledPackage[],
    failed: (installation: InstalledPackage, error: unknown) => void,
  ) => {
    const admitted = installations.filter((item) => item.presentation === "admitted");
    // Withholding an enabled package leaves its language eligible for the
    // dictionary the window already has.
    const offered = new Set(
      installations
        .filter((item) => item.enabled)
        .flatMap((item) => item.release.locales.map((locale) => locale.tag)),
    );
    await reconcileLocales(localeSources(client, admitted), offered);
    retainThemeSelection(
      themeAccess.preference,
      admitted.flatMap((item) =>
        item.release.themes.map((theme) => packageScopedId(item.id, theme.id)),
      ),
      PACKAGE_ID_PREFIX,
    );
    const presented = installations.filter(isPresented);
    const ids = new Set(presented.map((item) => item.id));
    for (const [id, resource] of resources) {
      if (!ids.has(id)) {
        resources.delete(id);
        await resource.lifetime.dispose();
      }
    }
    for (const installation of presented) {
      if (scope.lifetime.signal.aborted) return;
      const signature = installation.selected.digest;
      const previous = resources.get(installation.id);
      if (previous?.signature === signature) continue;
      if (previous) {
        resources.delete(installation.id);
        await previous.lifetime.dispose();
      }
      if (scope.lifetime.signal.aborted) return;
      const contributions = scope.child(installation.id);
      const { lifetime } = contributions;
      try {
        contributeInstallation(contributions, installation);
        resources.set(installation.id, { signature, lifetime });
      } catch (error) {
        await lifetime.dispose();
        failed(installation, error);
      }
    }
  };
}

/** What takes longer to close keeps the plugin in use, as the Runtime will say. */
const CLOSING_MS = 5_000;

export function registerPackageContributions(
  packages: InstalledPackageState,
  scope: ContributionScope,
  runtime: Pick<RuntimeStream, "connectionGeneration" | "reportConnectionLoss">,
  host: PackageHost,
): void {
  const { client, modules, process } = host;
  contributeLayout(scope, "chat.search", {
    id: "pending-transcript-find",
    component: PendingTranscriptFind,
  });
  contributeLayout(scope, "app.overlay", {
    id: "installed-shared-effects",
    component: SharedEffects,
  });
  const { lifetime, track } = scope;
  const { signal } = lifetime;
  const pendingCommands = new PendingPluginCommands(
    signal,
    client.plugins,
    client.componentCommands,
    track,
  );
  let pending = Promise.withResolvers<void>();
  const requestPresentation = () => {
    if (signal.aborted) return;
    pending.resolve();
    void replaceCachedRead({ queryKey: [PACKAGES_KEY] });
  };
  const withdrawn = new Set<string>();
  signal.addEventListener(
    "abort",
    packages.publishOperations({
      plugins: client.plugins,
      backends: client.backends,
      bindings: client.bindings,
      content: client.content,
      signal,
      track,
      commands: new TrackedCommands({ signal, track }),
      pendingCommands,
      holdsPanel: modules.holdsPanel,
      withdrawn: async (id, change) => {
        withdrawn.add(id);
        requestPresentation();
        try {
          const closing = AbortSignal.any([signal, AbortSignal.timeout(CLOSING_MS)]);
          await settleBeforeAbort(modules.released(id), closing);
          return await change();
        } finally {
          withdrawn.delete(id);
          requestPresentation();
        }
      },
    }),
  );
  const releases = new Map<string, Promise<InstalledPackage["release"]>>();
  // Declarations are immutable for this exact installation and release.
  const readRelease = (target: ReleaseID) => {
    const key = JSON.stringify(target);
    const known = releases.get(key);
    if (known) return known;
    const release = track((signal) => client.plugins.release(target, signal));
    releases.set(key, release);
    void release.catch(() => {
      if (releases.get(key) === release) releases.delete(key);
    });
    return release;
  };
  const unavailable = (row: PluginInstallation, error: unknown): PackageRealizationFailure => ({
    label: row.selected,
    reason: failureMessage(error),
    retry: requestRefresh,
  });
  const readCatalog = () => {
    const controller = new AbortController();
    const result = track(async (owned) => {
      const rows = await client.plugins.list({}, owned).autoPagingToArray();
      const keep = new Set(rows.map((item) => JSON.stringify(releaseID(item))));
      for (const id of releases.keys()) {
        if (!keep.has(id)) releases.delete(id);
      }
      const results = await Promise.allSettled(
        rows.map(async (item) => ({ ...item, release: await readRelease(releaseID(item)) })),
      );
      owned.throwIfAborted();
      const installations: InstalledPackage[] = [];
      const failures = new Map<string, PackageRealizationFailure>();
      results.forEach((result, index) => {
        if (result.status === "fulfilled") {
          installations.push(result.value);
        } else {
          const row = rows[index]!;
          failures.set(row.id, unavailable(row, result.reason));
          reportPluginError(packageScopedId(row.id, "release"), "setup", result.reason);
        }
      });
      return { installations, failures };
    }, controller.signal);
    return { controller, result };
  };

  // Settings and contributions share the read for one catalog announcement.
  // Withdrawing a package changes only its presentation in this window.
  let catalog: ReturnType<typeof readCatalog> | undefined;
  const currentCatalog = () => (catalog ??= readCatalog());
  const requestRefresh = () => {
    catalog?.controller.abort();
    catalog = undefined;
    requestPresentation();
  };
  const presented = (rows: InstalledPackage[]) =>
    rows.map((row) => (withdrawn.has(row.id) ? { ...row, isWithdrawn: true } : row));

  scope.add(DATA_PROVIDER, {
    key: PACKAGES_KEY,
    fetcher: async () => presented((await currentCatalog().result).installations),
  });
  scope.add(DATA_PROVIDER, {
    key: BACKENDS_KEY,
    fetcher: (_params?: unknown, caller?: AbortSignal) =>
      track((owned) => client.backends.list({}, owned).autoPagingToArray(), caller),
  });
  scope.add(DATA_PROVIDER, {
    key: PROVIDERS_KEY,
    fetcher: (_params?: unknown, caller?: AbortSignal) =>
      track((owned) => client.bindings.roles({}, owned).autoPagingToArray(), caller),
  });
  scope.add(DATA_PROVIDER, {
    key: CATALOG_KEY,
    fetcher: (_params?: unknown, caller?: AbortSignal) =>
      track((owned) => client.plugins.catalog({}, owned).autoPagingToArray(), caller),
  });
  scope.add(DATA_PROVIDER, {
    key: RELEASE_KEY,
    fetcher: (params?: unknown) => readRelease(requiredParams<ReleaseID>(RELEASE_KEY, params)),
  });
  scope.add(DATA_PROVIDER, {
    key: REQUIREMENTS_KEY,
    fetcher: (params?: unknown, caller?: AbortSignal) => {
      const owner = requiredParams<Source>(REQUIREMENTS_KEY, params);
      return track(async (owned) => {
        const { requirements } = await client.bindings.resolve(
          { kind: "requirements", owner },
          owned,
        );
        return requirements;
      }, caller);
    },
  });

  lifetime.defer(
    process.followCatalogs((topics) => {
      if (topics.includes("bindings")) {
        for (const key of [PROVIDERS_KEY, REQUIREMENTS_KEY]) {
          void replaceCachedRead({ queryKey: [key] });
        }
      }
      if (topics.includes("backends")) void replaceCachedRead({ queryKey: [BACKENDS_KEY] });
      if (topics.includes("plugins")) requestRefresh();
    }),
  );

  let settlement: PackageRealizationSettlement | null = null;
  const publishSettlement = (outcome: PackageRealizationSettlement) => {
    settlement = outcome;
    packages.publishSettlement(settlement);
  };
  const withdrawSettlement = () => {
    const previous = settlement;
    settlement = null;
    if (previous) packages.withdrawSettlement(previous);
  };
  lifetime.defer(withdrawSettlement);
  const realize = () => {
    withdrawSettlement();
    const contributions = scope.child("package-realization");
    const reconcile = createPackageReconciler({
      ...host,
      scope: contributions,
      moduleScope: scope,
    });
    // The process owns the task so it can join its contribution scope on failure.
    lifetime.spawn(async () => {
      try {
        while (!signal.aborted) {
          await settleBeforeAbort(pending.promise, signal);
          if (signal.aborted) return;
          // Capture changes during the read before yielding to the transport.
          pending = Promise.withResolvers<void>();
          const connection = runtime.connectionGeneration();
          const observed = currentCatalog();
          const [read] = await Promise.allSettled([observed.result]);
          if (signal.aborted) return;
          if (observed !== catalog) continue;
          if (read.status === "rejected") {
            if (!(read.reason instanceof RpcConnectionError)) throw read.reason;
            // The next connection announces every catalog, which asks for this read again.
            if (connection) runtime.reportConnectionLoss(connection);
            continue;
          }
          const installations = presented(read.value.installations);
          const failures = new Map(read.value.failures);
          withdrawSettlement();
          await reconcile(installations, (row, error) => {
            failures.set(row.id, unavailable(row, error));
          });
          if (signal.aborted) return;
          if (observed !== catalog) continue;
          publishSettlement({ installations, failures, failure: null });
        }
      } catch (error) {
        const reasons = [error];
        let released = false;
        try {
          await contributions.lifetime.dispose();
          released = true;
        } catch (cleanupError) {
          reasons.push(cleanupError);
        }
        if (signal.aborted) {
          const unexpected = reasons.filter(
            (cause) => !isCancellationReason(lifetime.signal, cause),
          );
          if (unexpected.length === 1) throw unexpected[0];
          if (unexpected.length > 1) {
            throw new AggregateError(unexpected, "Package realization retirement failed");
          }
          return;
        }
        const failed: PackageRealizationFailure = {
          reason: reasons.map(failureMessage).join("; "),
          retry: released
            ? () => {
                if (settlement?.failure !== failed || lifetime.signal.aborted) return;
                requestRefresh();
                realize();
              }
            : undefined,
        };
        publishSettlement({ failure: failed });
      }
    });
  };
  realize();
}
