import { useState } from "react";
import {
  installedWorkspaceViewTitle,
  installationTarget,
  PACKAGE_ID_PREFIX,
  packageId,
  packageScopedId,
  type PackageRealizationFailure,
} from "@/features/plugins/adapters/packages";
import { useInstalledPlugins } from "@/features/plugins/context";
import type { WorkspaceViewTitle } from "@/features/workspace/public/views";
import { useAsyncFeedback } from "@/lib/useAsyncFeedback";
import { useT } from "@/lib/i18n/index";

export type InstalledViewIssue = { title?: WorkspaceViewTitle; settingsTarget?: string } & (
  | { kind: "checking" | "uninstalled" | "removed" | "unverified" }
  | { kind: "disabled"; installationId: string }
  | { kind: "failed"; failure?: PackageRealizationFailure }
);

/** False until this window has heard for the first time which views are installed. */
export function useInstalledViewsKnown(): boolean {
  const settled = useInstalledPlugins().useSettlement() !== null;
  const [known, setKnown] = useState(settled);
  if (settled && !known) setKnown(true);
  return known;
}

export function useInstalledViewIssues(): (id: string) => InstalledViewIssue | undefined {
  const settlement = useInstalledPlugins().useSettlement();
  return (id) => {
    if (!id.startsWith(PACKAGE_ID_PREFIX)) return undefined;
    if (!settlement) return { kind: "checking" };
    if (settlement.failure) return { kind: "failed", failure: settlement.failure };
    for (const [installationId, failure] of settlement.failures) {
      if (id.startsWith(packageScopedId(installationId, ""))) {
        return { kind: "failed", failure, settingsTarget: packageId(installationId) };
      }
    }
    const installation = settlement.installations.find((item) =>
      id.startsWith(packageScopedId(item.id, "")),
    );
    if (!installation) return { kind: "uninstalled" };
    const entry = installation.release.components.find(
      (entry) =>
        (entry.placement === "workspaceView" || entry.placement === "projectView") &&
        packageScopedId(installation.id, entry.id) === id,
    );
    const source = {
      title: entry && installedWorkspaceViewTitle(installation, entry),
      settingsTarget: packageId(installation.id),
    };
    if (installation.realization === "unavailable") return { kind: "unverified", ...source };
    if (!entry) return { kind: "removed", ...source };
    if (!installation.enabled) {
      return { kind: "disabled", ...source, installationId: installation.id };
    }
    return { kind: "failed", ...source };
  };
}

export function useEnableViewPlugin(installationId: string | undefined) {
  const packages = useInstalledPlugins();
  const operations = packages.useOperations();
  const installation = packages
    .useSettlement()
    ?.installations?.find((item) => item.id === installationId);
  const t = useT();
  const { feedback, run } = useAsyncFeedback(operations?.signal);
  const pending = feedback.state === "busy" || feedback.state === "ok";
  const error = feedback.state === "error" ? feedback.reason : undefined;
  const enable =
    installation && operations && !operations.signal.aborted
      ? () => {
          if (pending || operations.signal.aborted) return;
          void run(async () => {
            await operations.track(() =>
              operations.plugins.setEnabled({ ...installationTarget(installation), enabled: true }),
            );
            return { ok: true };
          }, t("workspace.view.enableFailed"));
        }
      : undefined;
  return { enable, pending, error };
}
