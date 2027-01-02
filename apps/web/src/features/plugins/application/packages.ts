import { useSyncExternalStore } from "react";
import type { PendingPluginCommands } from "./pendingPluginCommands";
import type { TrackedCommands } from "./trackedCommands";
import { create } from "zustand";
import { createDataQuery, createParameterizedDataQuery } from "@/extensions/dataQuery";
import type { FlameClient } from "@flame/runtime-client";
import type {
  BackendStatus,
  CatalogEntry,
  Dependency,
  PluginClientComponent,
  PluginInstallation,
  PluginLabel,
  Release,
  ReleaseID,
  Role,
  Source,
} from "@flame/runtime-client/wire";
import type { WorkspaceViewTitle } from "@/features/workspace/public/views";
import { PACKAGE_ID_PREFIX } from "@flame/component-sdk/view-reference";

export function packageId(installationId: string): string {
  return `${PACKAGE_ID_PREFIX}${installationId}`;
}

export function packageScopedId(installationId: string, localId: string): string {
  return `${packageId(installationId)}:${localId}`;
}

/** A package in the list of plugins with its settings opened. */
export const configurationId = (installationId: string) =>
  packageScopedId(installationId, "configuration");

/** The installation that a package's ID, or a name within the package, belongs to. */
export function installationOf(id: string): string | undefined {
  if (!id.startsWith(PACKAGE_ID_PREFIX)) return undefined;
  return id.slice(PACKAGE_ID_PREFIX.length).split(":", 1)[0];
}

export interface InstalledPackage extends PluginInstallation {
  readonly release: Release;
  /** Out of this window while another release or other settings take effect. */
  readonly isWithdrawn?: boolean;
}

/** Whether this window shows what the plugin brings along. */
export const isPresented = ({ isWithdrawn, presentation }: InstalledPackage) =>
  presentation === "admitted" && !isWithdrawn;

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
    sourceTitle: installation.selected.title,
    localizedSourceTitles: installation.selected.localizedTitles,
  };
}

export const INSTALLED_PLUGIN_LOADER = "flame.builtin.installed-plugin-loader";

export const PACKAGES_KEY = "runtime-packages";

export const usePackages = createDataQuery<InstalledPackage[]>(PACKAGES_KEY);

export const BACKENDS_KEY = "runtime-plugin-backends";

/** How the programs of the enabled plugins are doing. */
export const useBackends = createDataQuery<BackendStatus[]>(BACKENDS_KEY);

export const PROVIDERS_KEY = "runtime-plugin-providers";

export const usePluginProviders = createDataQuery<Role[]>(PROVIDERS_KEY);

export const CATALOG_KEY = "runtime-plugin-catalog";

/** What the trusted catalogs offer. */
export const usePluginCatalog = createDataQuery<CatalogEntry[]>(CATALOG_KEY);

export const RELEASE_KEY = "runtime-plugin-release";

/** One release, which never changes. */
export const usePluginRelease = createParameterizedDataQuery<ReleaseID, Release>(RELEASE_KEY, {
  staleTime: Infinity,
});

export const REQUIREMENTS_KEY = "runtime-plugin-requirements";

/** Who provides what a contribution needs from other plugins. */
export const useRequirements = createParameterizedDataQuery<Source, Dependency[]>(REQUIREMENTS_KEY);

export interface PackageOperations {
  plugins: Pick<
    FlameClient["plugins"],
    | "install"
    | "release"
    | "stage"
    | "select"
    | "setManagement"
    | "setEnabled"
    | "configure"
    | "track"
    | "uninstall"
  >;
  backends: Pick<FlameClient["backends"], "restart">;
  bindings: Pick<FlameClient["bindings"], "choose" | "point">;
  content: Pick<FlameClient["content"], "stage">;
  signal: AbortSignal;
  pendingCommands: PendingPluginCommands;
  commands: TrackedCommands;
  track<P extends Promise<unknown>>(operation: (signal: AbortSignal) => P): P;
  /** Whether one of the plugin's panels is open in this window. */
  holdsPanel(installationId: string): boolean;
  /** Takes the plugin out of this window for a change that the Runtime refuses while it is used. */
  withdrawn<T>(installationId: string, change: () => Promise<T>): Promise<T>;
}

export interface PackageRealizationFailure {
  /** The one package that failed, or none when all of them did. */
  readonly label?: PluginLabel;
  readonly reason: string;
  readonly retry?: () => void;
}

export type PackageRealizationSettlement =
  | {
      readonly installations: readonly InstalledPackage[];
      readonly failures: ReadonlyMap<string, PackageRealizationFailure>;
      readonly failure: null;
    }
  | { readonly installations?: undefined; readonly failure: PackageRealizationFailure };

export type PresentationKind = "file" | "tool" | "assistantBlock" | "effect";

/** What the person chose where several plugins offer to show the same. */
interface PresentationPreferences {
  useChoices(kind: PresentationKind): {
    read(target: string): string | null;
    choose(target: string, id: string | null): void;
  };
}

/** The panels of this window, which go on only after a reload once they lost their Runtime. */
interface WindowPanels {
  readonly reload: () => Promise<void>;
  readonly reloadRequired: () => boolean;
  readonly subscribeReloadRequired: (listener: () => void) => () => void;
  readonly report: (error: unknown) => void;
}

export function createInstalledPackageState(
  presentationPreferences: PresentationPreferences,
  panels: WindowPanels,
) {
  const reload = () => void panels.reload().catch(panels.report);
  const useState = create<{
    operations: PackageOperations | null;
    settlement: PackageRealizationSettlement | null;
  }>(() => ({ operations: null, settlement: null }));
  return {
    presentationPreferences,
    useOperations: () => useState((state) => state.operations),
    useSettlement: () => useState((state) => state.settlement),
    /** Reloads the window, once its panels cannot go on without that. */
    useReload: () =>
      useSyncExternalStore(panels.subscribeReloadRequired, panels.reloadRequired)
        ? reload
        : undefined,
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
      useState.setState({ operations: null, settlement: null });
    },
  };
}
export type InstalledPackageState = ReturnType<typeof createInstalledPackageState>;
