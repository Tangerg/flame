import type {
  ConfigurePluginRequest,
  PluginInstallation,
  Role,
  Source,
} from "@flame/runtime-client/wire";
import { replaceCachedRead } from "@/lib/queryClient";
import { type PackageChoice, preparePackageSource } from "./packageSource";
import {
  BACKENDS_KEY,
  installationTarget,
  PACKAGES_KEY,
  PROVIDERS_KEY,
  type PackageOperations,
} from "./packages";
import type { Send } from "./trackedCommands";

/** The catalog of the releases that come with Flame. */
export const DISTRIBUTION = "distribution";

/** The catalog a plugin takes its updates from. */
export const followedCatalog = ({ management, followCatalogId }: PluginInstallation) =>
  management === "distribution" ? DISTRIBUTION : (followCatalogId ?? null);

/** The subject of an installation's commands until the plugin has an ID. */
export const INSTALLING = "install";

export async function installPlugin(
  operations: PackageOperations,
  choice: PackageChoice,
  isolated: boolean,
): Promise<PluginInstallation | undefined> {
  let installed: PluginInstallation | undefined;
  await operations.commands.run(INSTALLING, async (send) => {
    const source = await preparePackageSource(operations, choice);
    installed = await send(() => operations.plugins.install({ source, isolated }));
    await replaceCachedRead({ queryKey: [PACKAGES_KEY] });
  });
  return installed;
}

const change = (
  { commands }: PackageOperations,
  { id }: PluginInstallation,
  task: (send: Send) => Promise<unknown>,
) =>
  commands.run(id, async (send) => {
    try {
      await task(send);
    } finally {
      // A step that was refused leaves the ones before it in place.
      await replaceCachedRead({ queryKey: [PACKAGES_KEY] });
    }
  });

export const setPluginEnabled = (
  operations: PackageOperations,
  installation: PluginInstallation,
  enabled: boolean,
) =>
  change(operations, installation, (send) =>
    send(() => operations.plugins.setEnabled({ ...installationTarget(installation), enabled })),
  );

export const configurePlugin = (
  operations: PackageOperations,
  installation: PluginInstallation,
  request: ConfigurePluginRequest,
  { enable }: { enable: boolean },
) =>
  change(operations, installation, async (send) => {
    const { plugins } = operations;
    const configured = await send(() => plugins.configure(request));
    if (enable) {
      await send(() => plugins.setEnabled({ ...installationTarget(configured), enabled: true }));
    }
  });

export const restartBackend = (
  { backends, commands }: PackageOperations,
  { id }: PluginInstallation,
) =>
  commands.run(id, async (send) => {
    try {
      await send(() => backends.restart({ installationId: id }));
    } finally {
      await replaceCachedRead({ queryKey: [BACKENDS_KEY] });
    }
  });

export const uninstallPlugin = (operations: PackageOperations, installation: PluginInstallation) =>
  change(operations, installation, async (send) => {
    const { plugins } = operations;
    const { id: installationId, version } = installation.enabled
      ? await send(() =>
          plugins.setEnabled({ ...installationTarget(installation), enabled: false }),
        )
      : installation;
    await send(() => plugins.uninstall({ installationId, version }));
  });

/** Puts a release beside the one in use, where the two can be compared. */
export const stageRelease = (
  operations: PackageOperations,
  installation: PluginInstallation,
  choice: PackageChoice,
) =>
  change(operations, installation, async (send) => {
    const source = await preparePackageSource(operations, choice);
    const { id: installationId, version } = installation;
    await send(() => operations.plugins.stage({ installationId, version, source }));
  });

export const acceptRelease = (
  operations: PackageOperations,
  installation: PluginInstallation,
  release: string,
  { pause }: { pause: boolean },
) =>
  change(operations, installation, async (send) => {
    const { plugins } = operations;
    const current = pause
      ? await send(() =>
          plugins.setEnabled({ ...installationTarget(installation), enabled: false }),
        )
      : installation;
    await send(() => plugins.select({ ...installationTarget(current), release }));
  });

/** The staged release goes when the one in use is selected again. */
export const discardRelease = (operations: PackageOperations, installation: PluginInstallation) =>
  change(operations, installation, (send) =>
    send(() => operations.plugins.select(installationTarget(installation))),
  );

export const followUpdates = (
  operations: PackageOperations,
  installation: PluginInstallation,
  catalogId: string | null,
) =>
  change(operations, installation, async (send) => {
    const { plugins } = operations;
    let current = installation;
    if (current.management === "distribution") {
      current = await send(() =>
        plugins.setManagement({ ...installationTarget(current), management: "manual" }),
      );
    }
    if (catalogId !== DISTRIBUTION) {
      if ((current.followCatalogId ?? null) !== catalogId) {
        await send(() => plugins.track({ ...installationTarget(current), catalogId }));
      }
      return;
    }
    // Flame's own releases follow neither a catalog nor a release that waits.
    if (current.followCatalogId) {
      current = await send(() =>
        plugins.track({ ...installationTarget(current), catalogId: null }),
      );
    }
    if (current.staged) current = await send(() => plugins.select(installationTarget(current)));
    await send(() =>
      plugins.setManagement({ ...installationTarget(current), management: "distribution" }),
    );
  });

export const roleSubject = (role: string) => `role:${role}`;

export const chooseProvider = (
  { bindings, commands }: PackageOperations,
  { role, version }: Role,
  selected: Source | null,
) =>
  commands.run(roleSubject(role), async (send) => {
    try {
      await send(() => bindings.choose({ role, version, selected }));
    } finally {
      await replaceCachedRead({ queryKey: [PROVIDERS_KEY] });
    }
  });
