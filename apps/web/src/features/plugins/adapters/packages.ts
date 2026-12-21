import { WorkflowProviders } from "../application/workflowProviders";
import { type ProviderSelectionCommands } from "./providerSelectionCommands";
import { type PendingPluginCommands } from "./pendingPluginCommands";
import { createPresentationPreferences } from "./presentationPreferences";
import { create } from "zustand";
import { createRuntimeCatalogQuery } from "@/features/connection/public/catalogQuery";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { type FlameClient } from "@flame/runtime-client";
import {
  type PluginClientComponent,
  type Role,
  type Release,
  type PluginInstallation,
} from "@flame/runtime-client/wire";
import { type WorkspaceViewTitle } from "@/features/workspace/public/views";
// Package ids namespace an installation's contributions, themes and diagnostics
// so two packages cannot collide on one extension-point or selection id.
export const PACKAGE_ID_PREFIX = "package:";

export function packageId(installationId: string): string {
  return `${PACKAGE_ID_PREFIX}${installationId}`;
}

export function packageScopedId(installationId: string, localId: string): string {
  return `${packageId(installationId)}:${localId}`;
}

export interface InstalledPackage extends PluginInstallation {
  readonly release: Release;
}

export function releaseID(installation: PluginInstallation) {
  return { installationId: installation.id, release: installation.selected.digest };
}

export function installationTarget(installation: PluginInstallation) {
  return { ...releaseID(installation), version: installation.version };
}

export function operationBinding(installation: InstalledPackage, entry: PluginClientComponent) {
  if (!entry.contributionId) return;
  const declared = installation.release.contributions.find(
    (value) => value.id === entry.contributionId,
  );
  if (!declared) throw new Error("The component's declared contribution is unavailable.");
  return declared.source;
}

export function installedWorkspaceViewTitle(
  installation: PluginInstallation,
  entry: PluginClientComponent,
): WorkspaceViewTitle {
  return {
    title: { text: entry.title },
    localizedTitles: entry.localizedTitles,
    sourceTitle: installation.selected.name
      .replace(/[.-]+/g, " ")
      .replace(/\b[a-z]/g, (initial) => initial.toUpperCase()),
  };
}

export const INSTALLED_PLUGIN_LOADER = "flame.builtin.installed-plugin-loader";

export const PACKAGES_KEY = "runtime-packages";

export const usePackages = createRuntimeCatalogQuery<InstalledPackage[]>(PACKAGES_KEY);

export const PROVIDERS_KEY = "runtime-plugin-providers";

export const usePluginProviders = createRuntimeCatalogQuery<Role[]>(PROVIDERS_KEY);

export interface PackageOperations {
  plugins: Pick<
    FlameClient["plugins"],
    "install" | "stage" | "select" | "setEnabled" | "configure" | "track" | "uninstall" | "catalog"
  >;
  bindings: Pick<FlameClient["bindings"], "point" | "resolve">;
  content: Pick<FlameClient["content"], "stage">;
  signal: AbortSignal;
  pendingCommands: PendingPluginCommands;
  providerSelections: ProviderSelectionCommands;
  track<P extends Promise<unknown>>(operation: (signal: AbortSignal) => P): P;
}

export interface PackageRealizationFailure {
  readonly reason: string;
  readonly retry?: () => void;
}

export type PackageRealizationOutcome =
  | { readonly installations: readonly InstalledPackage[]; readonly failure: null }
  | { readonly installations?: undefined; readonly failure: PackageRealizationFailure };

export type PackageRealizationSettlement = PackageRealizationOutcome & {
  readonly generation: RuntimeConnectionGeneration;
};

export function createInstalledPackageState(useStoreNamespace: () => string | null) {
  const useState = create<{
    operations: PackageOperations | null;
    settlement: PackageRealizationSettlement | null;
  }>(() => ({ operations: null, settlement: null }));
  const workflows = new WorkflowProviders();
  return {
    workflows,
    presentationPreferences: createPresentationPreferences(useStoreNamespace),
    useOperations: () => useState((state) => state.operations),
    useFailure: () => useState((state) => state.settlement?.failure ?? null),
    useSettlement: () => useState((state) => state.settlement),
    captureOperations: () => useState.getState().operations,
    publishOperations(operations: PackageOperations) {
      useState.setState({ operations });
      return () => {
        if (useState.getState().operations === operations) useState.setState({ operations: null });
      };
    },
    publishSettlement(settlement: PackageRealizationSettlement) {
      useState.setState({ settlement });
    },
    withdrawSettlement(settlement: PackageRealizationSettlement) {
      if (useState.getState().settlement === settlement) useState.setState({ settlement: null });
    },
    clear() {
      workflows.publish([]);
      useState.setState({ operations: null, settlement: null });
    },
  };
}
export type InstalledPackageState = ReturnType<typeof createInstalledPackageState>;
