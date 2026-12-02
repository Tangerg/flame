import type { WorkspaceAccess } from "@/features/workspace/public/workspace";
import { type ThemeAccess } from "@/features/theme/public/theme";
import { asyncDisposeSymbol, disposeSymbol } from "dougong";
import { observe, type AsyncDisposable } from "@dougongjs/reactive";
import { type FlameClient } from "@flame/runtime-client";
import { type ComponentContext } from "@flame/component-sdk";
import { type PluginContext } from "@/extensions/definePlugin";
import { reportPluginError } from "@/extensions/errors";
import { type RuntimeStream, followRuntimeGeneration } from "@/features/connection/public/services";
import { registerPackageContributions } from "@/features/plugins/contributions";
import {
  ComponentModules,
  type OpenBrowserRealmClient,
} from "@/features/plugins/adapters/componentModules";
import {
  createInstalledPackageState,
  INSTALLED_PLUGIN_LOADER,
} from "@/features/plugins/adapters/packages";
import { type ReactNode } from "react";

interface InstalledPluginConnection {
  client(): FlameClient;
  useStoreNamespace(): string | null;
  openBrowserRealmClient: OpenBrowserRealmClient;
}

export function createInstalledPlugins(
  connection: InstalledPluginConnection,
  workspace: WorkspaceAccess,
  themeAccess: ThemeAccess,
  saveFile: ComponentContext["saveFile"],
  wrap: (children: ReactNode) => ReactNode = (children) => children,
) {
  const access = createInstalledPackageState(connection.useStoreNamespace);
  const modules = new ComponentModules(connection.openBrowserRealmClient, wrap);
  let generations: AsyncDisposable | undefined;
  let disposal: Promise<void> | undefined;
  return {
    access,
    reload: () => modules.reload(),
    reloadRequired: modules.reloadRequired,
    subscribeReloadRequired: modules.subscribeReloadRequired,
    report: modules.report,
    start(ctx: Pick<PluginContext<{}>, "contributions" | "lifetime">, runtime: RuntimeStream) {
      if (disposal) throw new Error("Installed plugins are disposed");
      if (generations) throw new Error("Installed plugins are already started");
      modules.observeHost(runtime.connectionGeneration());
      generations = observe(
        {
          child: (label) => ctx.contributions.child(label),
          defer: ctx.lifetime.defer,
          spawn: ctx.lifetime.spawn,
        },
        {
          get: runtime.connectionGeneration,
          subscribe(notify) {
            // A Frame exit proof can arrive while Dougong is still retiring the old contributions.
            const stop = followRuntimeGeneration(runtime, (generation) => {
              modules.observeHost(generation);
              notify();
            });
            return { [disposeSymbol]: stop };
          },
        },
        (generation, scope) => {
          if (!generation) return;
          try {
            registerPackageContributions(
              access,
              scope,
              connection.client(),
              modules,
              generation,
              workspace,
              themeAccess,
              saveFile,
            );
          } catch (error) {
            // observe joins this same child exit before admitting the next generation.
            void scope[asyncDisposeSymbol]().catch((cleanup) =>
              reportPluginError(INSTALLED_PLUGIN_LOADER, "setup", cleanup),
            );
            reportPluginError(INSTALLED_PLUGIN_LOADER, "setup", error);
          }
        },
      );
    },
    dispose() {
      if (disposal) return disposal;
      // Withdrawn observers can synchronously reenter and must join this same exit.
      const completion = Promise.withResolvers<void>();
      disposal = completion.promise;
      const releases = [() => generations?.[asyncDisposeSymbol](), () => access.clear()];
      void Promise.allSettled(releases.map(async (release) => release()))
        .then(async (retirements) => {
          const failures = retirements.flatMap((result) =>
            result.status === "rejected" ? [result.reason] : [],
          );
          try {
            await modules.close();
          } catch (error) {
            failures.push(error);
          }
          if (failures.length)
            throw new AggregateError(failures, "Installed plugin retirement failed");
        })
        .then(completion.resolve, completion.reject);
      return disposal;
    },
  };
}
export type InstalledPluginsOwner = ReturnType<typeof createInstalledPlugins>;
