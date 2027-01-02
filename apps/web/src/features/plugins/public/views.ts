import { useState, useSyncExternalStore } from "react";
import {
  installedWorkspaceViewTitle,
  installationOf,
  packageId,
  packageScopedId,
  type PackageRealizationFailure,
} from "@/features/plugins/application/packages";
import { useInstalledPlugins } from "@/features/plugins/application/installedPluginsContext";
import type { WorkspaceViewTitle } from "@/features/workspace/public/views";
import { setPluginEnabled } from "@/features/plugins/application/pluginTasks";
import { failureText } from "@/lib/rpcErrors";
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
    const installationId = installationOf(id);
    if (!installationId) return undefined;
    if (!settlement) return { kind: "checking" };
    if (settlement.failure) return { kind: "failed", failure: settlement.failure };
    const failure = settlement.failures.get(installationId);
    if (failure) return { kind: "failed", failure, settingsTarget: packageId(installationId) };
    const installation = settlement.installations.find((item) => item.id === installationId);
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

const inactive = () => () => {};

export function useEnableViewPlugin(installationId: string | undefined) {
  const packages = useInstalledPlugins();
  const operations = packages.useOperations();
  const installation = packages
    .useSettlement()
    ?.installations?.find((item) => item.id === installationId);
  const t = useT();
  const commands = operations?.commands;
  const state = useSyncExternalStore(
    commands?.subscribe ?? inactive,
    () => installation && commands?.snapshot().get(installation.id),
  );
  if (!installation || !operations) return;
  if (state?.phase === "unanswered") {
    return {
      label: t("common.checkResult"),
      run: state.check,
      pending: state.isChecking,
      error: t("common.commandUnknown"),
    };
  }
  return {
    label: t("workspace.view.enablePlugin"),
    run: () => void setPluginEnabled(operations, installation, true),
    pending: state?.phase === "running",
    error:
      state?.phase === "refused"
        ? failureText(t, state.error, t("workspace.view.enableFailed"))
        : undefined,
  };
}
