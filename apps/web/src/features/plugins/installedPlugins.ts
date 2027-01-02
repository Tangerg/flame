import type { WorkspaceAccess } from "@/features/workspace/public/workspace";
import type { ThemeAccess } from "@/features/theme/public/theme";
import { observe } from "dougong";
import type { FlameClient } from "@flame/runtime-client";
import type { WorkbenchContext } from "@flame/component-sdk";
import type { PluginContext } from "@/extensions/definePlugin";
import { reportPluginError } from "@/extensions/errors";
import type { RuntimeStream } from "@/features/connection/public/services";
import { registerPackageContributions } from "./contributions";
import {
  ComponentModules,
  type OpenBrowserRealmClient,
} from "@/features/plugins/adapters/componentModules";
import { createPresentationPreferences } from "@/features/plugins/adapters/presentationPreferences";
import {
  createInstalledPackageState,
  INSTALLED_PLUGIN_LOADER,
} from "@/features/plugins/application/packages";
import type { ReactNode } from "react";

interface InstalledPluginConnection {
  client(): FlameClient;
  useStoreNamespace(): string | null;
  openBrowserRealmClient: OpenBrowserRealmClient;
}

export function createInstalledPlugins(
  connection: InstalledPluginConnection,
  workspace: WorkspaceAccess,
  themeAccess: ThemeAccess,
  saveFile: WorkbenchContext["saveFile"],
  wrap: (children: ReactNode) => ReactNode = (children) => children,
) {
  const modules = new ComponentModules(connection.openBrowserRealmClient, wrap);
  const access = createInstalledPackageState(
    createPresentationPreferences(connection.useStoreNamespace),
    modules,
  );
  let withdraw: (() => Promise<void>) | undefined;
  let disposal: Promise<void> | undefined;
  return {
    access,
    prepareWindowExit: () => modules.close(),
    leave: () => modules.leave(),
    reload: () => modules.reload(),
    orphaned: modules.orphaned,
    subscribeReloadRequired: modules.subscribeReloadRequired,
    report: modules.report,
    start(ctx: Pick<PluginContext<{}>, "contributions" | "lifetime">, runtime: RuntimeStream) {
      if (disposal) throw new Error("Installed plugins are disposed");
      if (withdraw) throw new Error("Installed plugins are already started");
      ctx.lifetime.defer(modules.follow(runtime));
      withdraw = observe(
        ctx.lifetime,
        { get: runtime.process, subscribe: runtime.subscribeConnection },
        (process, lifetime) => {
          if (!process) return;
          try {
            registerPackageContributions(access, ctx.contributions.within(lifetime), runtime, {
              client: connection.client(),
              modules,
              process,
              workspace,
              themeAccess,
              saveFile,
            });
          } catch (error) {
            // observe joins this same child exit before admitting the next process.
            void lifetime
              .dispose()
              .catch((cleanup) => reportPluginError(INSTALLED_PLUGIN_LOADER, "setup", cleanup));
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
      const releases = [() => modules.close(), () => withdraw?.(), () => access.clear()];
      void Promise.allSettled(releases.map(async (release) => release()))
        .then((retirements) => {
          const failures = retirements.flatMap((result) =>
            result.status === "rejected" ? [result.reason] : [],
          );
          if (failures.length) {
            throw new AggregateError(failures, "Installed plugin retirement failed");
          }
        })
        .then(completion.resolve, completion.reject);
      return disposal;
    },
  };
}
export type InstalledPluginsOwner = ReturnType<typeof createInstalledPlugins>;
