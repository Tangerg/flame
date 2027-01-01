import type {
  ConfigurePluginRequest,
  PluginInstallation,
  Release,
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
  type InstalledPackage,
  type PackageOperations,
} from "./packages";
import type { Send } from "./trackedCommands";

/** The catalog of the releases that come with Flame. */
export const DISTRIBUTION = "distribution";

/** The catalog a plugin takes its updates from. */
export const followedCatalog = ({ management, followCatalogId }: PluginInstallation) =>
  management === "distribution" ? DISTRIBUTION : (followCatalogId ?? null);

const isUnset = (installation: InstalledPackage, id: string) =>
  (installation.inputs[id]?.state ?? "unset") === "unset";

/** The settings without which the plugin cannot be enabled. */
export const missingSettings = (installation: InstalledPackage) =>
  installation.release.inputs.filter(({ id, required }) => required && isUnset(installation, id));

/**
 * What has to be entered once another release is in use. A value stays only with
 * a setting that both releases declare alike, and a secret not even then.
 */
export function settingsAfter(installation: InstalledPackage, next: Release) {
  const left = next.inputs.filter(({ id, key, secret }) => {
    const before = installation.release.inputs.find((input) => input.id === id);
    const isSame = before?.key === key && before.secret === secret;
    return !isSame || secret || isUnset(installation, id);
  });
  return {
    /** The plugin cannot be enabled without them. */
    needed: left.filter(({ required }) => required),
    /** They have a value now. */
    forgotten: left.filter(({ id }) => !isUnset(installation, id)),
  };
}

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

/** The Runtime replaces, configures and removes a plugin only while nobody uses it. */
const changeUnused = (
  operations: PackageOperations,
  installation: PluginInstallation,
  task: (send: Send) => Promise<unknown>,
) =>
  change(operations, installation, (send) =>
    operations.withdrawn(installation.id, () => task(send)),
  );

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
  changeUnused(operations, installation, async (send) => {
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
  changeUnused(operations, installation, async (send) => {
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
  changeUnused(operations, installation, async (send) => {
    const { plugins } = operations;
    const current = pause
      ? await send(() =>
          plugins.setEnabled({ ...installationTarget(installation), enabled: false }),
        )
      : installation;
    await send(() => plugins.select({ ...installationTarget(current), release }));
  });

/**
 * Puts a release that comes with Flame in use. One that asks for settings again waits
 * beside the release in use, where the two can be compared.
 */
export async function takeRelease(
  operations: PackageOperations,
  installation: InstalledPackage,
  choice: PackageChoice,
): Promise<"used" | "waits" | "refused"> {
  let outcome: "used" | "waits" = "used";
  const isDone = await change(operations, installation, async (send) => {
    const { plugins } = operations;
    const source = await preparePackageSource(operations, choice);
    const { id: installationId, version } = installation;
    const staged = await send(() => plugins.stage({ installationId, version, source }));
    const release = staged.staged!.digest;
    const next = await operations.track((signal) =>
      plugins.release({ installationId, release }, signal),
    );
    const { needed, forgotten } = settingsAfter(installation, next);
    if (needed.length + forgotten.length > 0) {
      outcome = "waits";
      return;
    }
    await operations.withdrawn(installationId, () =>
      send(() => plugins.select({ ...installationTarget(staged), release })),
    );
  });
  return isDone ? outcome : "refused";
}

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
