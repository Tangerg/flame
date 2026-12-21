import type { InstalledPackage } from "@/features/plugins/adapters/packages";
import { SharedEffects } from "./ui/SharedEffects";
import { PendingTranscriptFind } from "./ui/PendingTranscriptFind";
import type { WorkspaceAccess } from "@/features/workspace/public/workspace";
import { type ThemeAccess } from "@/features/theme/public/theme";
import { ComponentModules } from "@/features/plugins/adapters/componentModules";
import { componentFailureScope } from "@/features/plugins/ui/InstalledComponent";
import { asyncDisposeSymbol, isCancellationReason } from "dougong";
import { type FlameClient } from "@flame/runtime-client";
import { type ContributionScope } from "@/extensions/definePlugin";
import { DATA_PROVIDER } from "@/extensions/dataProvider";
import { ComponentCompositions } from "@/features/plugins/ui/ComponentCompositions";
import { type ComponentContext } from "@flame/component-sdk";
import { replaceCachedRead } from "@/lib/queryClient";
import { failureMessage } from "@/lib/diagnostics";
import { retainThemeSelection } from "@/features/theme/public/appearance";
import { reportPluginError } from "@/extensions/errors";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { createLocaleReconciler } from "@/features/i18n/public/locales";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { ProviderSelectionCommands } from "@/features/plugins/adapters/providerSelectionCommands";
import { PendingPluginCommands } from "@/features/plugins/adapters/pendingPluginCommands";
import {
  type InstalledPackageState,
  type PackageRealizationFailure,
  type PackageRealizationOutcome,
  type PackageRealizationSettlement,
  INSTALLED_PLUGIN_LOADER,
  PACKAGE_ID_PREFIX,
  PACKAGES_KEY,
  releaseID,
  operationBinding,
  packageScopedId,
  PROVIDERS_KEY,
} from "@/features/plugins/adapters/packages";
import { contributeComponent, contributeThemes, localeSources } from "./contributionKinds";

function createPackageReconciler(
  scope: ContributionScope,
  client: FlameClient,
  modules: ComponentModules,
  generation: RuntimeConnectionGeneration,
  moduleScope: ContributionScope,
  workspace: WorkspaceAccess,
  themeAccess: ThemeAccess,
  saveFile: ComponentContext["saveFile"],
): (installations: InstalledPackage[]) => Promise<void> {
  const compositions = new ComponentCompositions(client, modules, generation, moduleScope);
  const resources = new Map<string, { signature: string; lifetime: AsyncDisposable }>();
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
      const compose = compositions.renderer(lifetime, [component]);
      const binding = operationBinding(installation, entry);
      contributeComponent(
        {
          lifetime,
          installation,
          entry,
          id: packageScopedId(installation.id, entry.id),
          failureScope: componentFailureScope(component, generation),
          modules,
          load: async () => {
            const loaded = await modules.component(moduleScope, generation, installation, entry);
            return {
              entry: loaded.component,
              reload: loaded.reload,
              component,
              generation,
              compose,
              saveFile,
              resources: loaded.signal,
              runtime: client,
              binding,
              lifetime,
            };
          },
        },
        workspace,
      );
    }
    contributeThemes(themeAccess, lifetime, installation);
  };
  return async (installations: InstalledPackage[]) => {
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
    const ids = new Set(admitted.map((item) => item.id));
    for (const [id, resource] of resources) {
      if (!ids.has(id)) {
        resources.delete(id);
        await resource.lifetime[asyncDisposeSymbol]();
      }
    }
    for (const installation of admitted) {
      if (scope.lifetime.signal.aborted) return;
      const signature = installation.selected.digest;
      const previous = resources.get(installation.id);
      if (previous?.signature === signature) continue;
      if (previous) {
        resources.delete(installation.id);
        await previous.lifetime[asyncDisposeSymbol]();
      }
      if (scope.lifetime.signal.aborted) return;
      const lifetime = scope.child(installation.id);
      resources.set(installation.id, { signature, lifetime });
      contributeInstallation(lifetime, installation);
    }
  };
}

export function registerPackageContributions(
  packages: InstalledPackageState,
  scope: ContributionScope,
  client: FlameClient,
  modules: ComponentModules,
  generation: RuntimeConnectionGeneration,
  workspace: WorkspaceAccess,
  themeAccess: ThemeAccess,
  saveFile: ComponentContext["saveFile"],
): void {
  contributeLayout(scope, "chat.search", {
    id: "pending-transcript-find",
    component: PendingTranscriptFind,
  });
  contributeLayout(scope, "app.overlay", {
    id: "installed-shared-effects",
    component: SharedEffects,
  });
  const { abortSignal: signal, lifetime, track } = scope;
  const pendingCommands = new PendingPluginCommands(
    signal,
    client.plugins,
    client.componentCommands,
    track,
  );
  const providerSelections = new ProviderSelectionCommands({
    signal,
    select: (request) => track((owned) => client.bindings.choose(request, owned)),
    retry: (original) => track((owned) => original.retry({ signal: owned })),
    refreshCatalog: () => void replaceCachedRead({ queryKey: [PROVIDERS_KEY] }),
  });
  lifetime.signal.onAbort(
    packages.publishOperations({
      plugins: client.plugins,
      bindings: client.bindings,
      content: client.content,
      signal,
      track,
      providerSelections,
      pendingCommands,
    }),
  );
  const releases = new Map<string, Promise<InstalledPackage["release"]>>();
  const fetcher = (_params?: unknown, caller?: AbortSignal) =>
    track(async (owned) => {
      const rows = await client.plugins.list({}, owned).autoPagingToArray();
      const keep = new Set(rows.map((item) => JSON.stringify(releaseID(item))));
      for (const id of releases.keys()) if (!keep.has(id)) releases.delete(id);
      return Promise.all(
        rows.map(async (item) => {
          const target = releaseID(item);
          const key = JSON.stringify(target);
          let release = releases.get(key);
          if (!release) {
            // Declarations are immutable for this exact installation and release.
            release = track((signal) => client.plugins.release(target, signal));
            releases.set(key, release);
            void release.catch(() => {
              if (releases.get(key) === release) releases.delete(key);
            });
          }
          return { ...item, release: await release };
        }),
      );
    }, caller);
  scope.add(DATA_PROVIDER, { key: PACKAGES_KEY, fetcher });
  const fetchProviders = (_params?: unknown, caller?: AbortSignal) =>
    track((owned) => client.bindings.roles({}, owned).autoPagingToArray(), caller);
  scope.add(DATA_PROVIDER, { key: PROVIDERS_KEY, fetcher: fetchProviders });

  let settlement: PackageRealizationSettlement | null = null;
  const publishSettlement = (outcome: PackageRealizationOutcome) => {
    settlement = { generation, ...outcome };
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
    contributions.lifetime.defer(() => packages.workflows.publish([]));
    const reconcile = createPackageReconciler(
      contributions,
      client,
      modules,
      generation,
      scope,
      workspace,
      themeAccess,
      saveFile,
    );
    // The generation owns the task so it can join its contribution scope on failure.
    lifetime.spawn(async () => {
      const refresh = async () => {
        // Cache cancellation cannot retire the generation's presentation resources.
        const rows = await fetcher();
        if (signal.aborted) return;
        // Missing views must be explained by the release used to settle the registry.
        withdrawSettlement();
        await reconcile(rows);
        if (signal.aborted) return;
        publishSettlement({ installations: rows, failure: null });
        const choices = await fetchProviders();
        if (!signal.aborted) packages.workflows.publish(choices);
      };
      try {
        const subscription = await client.runtime.watch({ topics: [{ name: "plugins" }] }, signal);
        const events = subscription.events[Symbol.asyncIterator]();
        if (signal.aborted) {
          await events.return?.();
          return;
        }
        const closeEvents = contributions.lifetime.defer(() => events.return?.());
        await refresh();
        while (!(await events.next()).done) {
          void replaceCachedRead({
            predicate: ({ queryKey: [key] }) => key === PACKAGES_KEY || key === PROVIDERS_KEY,
          });
          await refresh();
        }
        await closeEvents[asyncDisposeSymbol]();
      } catch (error) {
        const reasons = [error];
        let released = false;
        try {
          await contributions[asyncDisposeSymbol]();
          released = true;
        } catch (cleanupError) {
          reasons.push(cleanupError);
        }
        if (signal.aborted) {
          const unexpected = reasons.filter(
            (cause) => !isCancellationReason(lifetime.signal, cause),
          );
          if (unexpected.length === 1) throw unexpected[0];
          if (unexpected.length > 1)
            throw new AggregateError(unexpected, "Package realization retirement failed");
          return;
        }
        const failed: PackageRealizationFailure = {
          reason: reasons.map(failureMessage).join("; "),
          retry: released
            ? () => {
                if (settlement?.failure === failed && !lifetime.signal.aborted) realize();
              }
            : undefined,
        };
        publishSettlement({ failure: failed });
      }
    });
  };
  realize();
}
