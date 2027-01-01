import type {
  ConfigurePluginRequest,
  PluginInstallation,
  Release,
  Role,
  Source,
} from "@flame/runtime-client/wire";
import { type PackageChoice, preparePackageSource } from "./packageSource";
import { installationTarget, type InstalledPackage, type PackageOperations } from "./packages";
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

export const installPlugin = (
  operations: PackageOperations,
  choice: PackageChoice,
  isolated: boolean,
) =>
  operations.commands.run(INSTALLING, async (send) => {
    const source = await preparePackageSource(operations, choice);
    return send(operations.plugins.install, { source, isolated });
  });

/** The Runtime replaces, configures and removes a plugin only while nobody uses it. */
const changeUnused = <T>(
  operations: PackageOperations,
  id: string,
  task: (send: Send) => Promise<T>,
) => operations.commands.run(id, (send) => operations.withdrawn(id, () => task(send)));

export const setPluginEnabled = (
  operations: PackageOperations,
  installation: PluginInstallation,
  enabled: boolean,
) =>
  operations.commands.run(installation.id, (send) =>
    send(operations.plugins.setEnabled, { ...installationTarget(installation), enabled }),
  );

export const configurePlugin = (
  operations: PackageOperations,
  request: ConfigurePluginRequest,
  { enable }: { enable: boolean },
) =>
  changeUnused(operations, request.installationId, async (send) => {
    const { plugins } = operations;
    const configured = await send(plugins.configure, request);
    return enable
      ? send(plugins.setEnabled, { ...installationTarget(configured), enabled: true })
      : configured;
  });

export const restartBackend = (
  { backends, commands }: PackageOperations,
  { id }: PluginInstallation,
) => commands.run(id, (send) => send(backends.restart, { installationId: id }));

export const uninstallPlugin = (operations: PackageOperations, installation: PluginInstallation) =>
  changeUnused(operations, installation.id, async (send) => {
    const { plugins } = operations;
    const { id: installationId, version } = installation.enabled
      ? await send(plugins.setEnabled, { ...installationTarget(installation), enabled: false })
      : installation;
    return send(plugins.uninstall, { installationId, version });
  });

async function stage(
  operations: PackageOperations,
  send: Send,
  installation: InstalledPackage,
  choice: PackageChoice,
): Promise<InstalledPackage> {
  const source = await preparePackageSource(operations, choice);
  const { id: installationId, version, release } = installation;
  const staged = await send(operations.plugins.stage, { installationId, version, source });
  return { ...staged, release };
}

/** Puts a release beside the one in use, where the two can be compared. */
export const stageRelease = (
  operations: PackageOperations,
  installation: InstalledPackage,
  choice: PackageChoice,
) =>
  operations.commands.run(installation.id, (send) => stage(operations, send, installation, choice));

export const acceptRelease = (
  operations: PackageOperations,
  installation: PluginInstallation,
  next: Release,
  { pause }: { pause: boolean },
) =>
  changeUnused(operations, installation.id, async (send) => {
    const { plugins } = operations;
    const current = pause
      ? await send(plugins.setEnabled, { ...installationTarget(installation), enabled: false })
      : installation;
    const selected = await send(plugins.select, {
      ...installationTarget(current),
      release: next.release,
    });
    return { ...selected, release: next };
  });

/**
 * Puts a release that comes with Flame in use. One that asks for settings again waits
 * beside the release in use, where the two can be compared.
 */
export const takeRelease = (
  operations: PackageOperations,
  installation: InstalledPackage,
  choice: PackageChoice,
) =>
  operations.commands.run(installation.id, async (send) => {
    const staged = await stage(operations, send, installation, choice);
    const release = staged.staged!.digest;
    const next = await operations.track((signal) =>
      operations.plugins.release({ installationId: staged.id, release }, signal),
    );
    const { needed, forgotten } = settingsAfter(staged, next);
    if (needed.length + forgotten.length > 0) return staged;
    const selected = await operations.withdrawn(staged.id, () =>
      send(operations.plugins.select, { ...installationTarget(staged), release }),
    );
    return { ...selected, release: next };
  });

/** The staged release goes when the one in use is selected again. */
export const discardRelease = (operations: PackageOperations, installation: PluginInstallation) =>
  operations.commands.run(installation.id, (send) =>
    send(operations.plugins.select, installationTarget(installation)),
  );

export const followUpdates = (
  operations: PackageOperations,
  installation: PluginInstallation,
  catalogId: string | null,
) =>
  operations.commands.run(installation.id, async (send) => {
    const { plugins } = operations;
    let current = installation;
    if (current.management === "distribution") {
      current = await send(plugins.setManagement, {
        ...installationTarget(current),
        management: "manual",
      });
    }
    if (catalogId !== DISTRIBUTION) {
      return (current.followCatalogId ?? null) === catalogId
        ? current
        : send(plugins.track, { ...installationTarget(current), catalogId });
    }
    // Flame's own releases follow neither a catalog nor a release that waits.
    if (current.followCatalogId) {
      current = await send(plugins.track, { ...installationTarget(current), catalogId: null });
    }
    if (current.staged) current = await send(plugins.select, installationTarget(current));
    return send(plugins.setManagement, {
      ...installationTarget(current),
      management: "distribution",
    });
  });

export const roleSubject = (role: string) => `role:${role}`;

export const chooseProvider = (
  { bindings, commands }: PackageOperations,
  { role, version }: Role,
  selected: Source | null,
) => commands.run(roleSubject(role), (send) => send(bindings.choose, { role, version, selected }));
