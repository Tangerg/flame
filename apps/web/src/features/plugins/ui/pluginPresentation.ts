import type {
  BackendState,
  PluginClientComponent,
  PluginLabel,
  Release,
} from "@flame/runtime-client/wire";
import { type InstalledPackage, packageScopedId } from "@/features/plugins/adapters/packages";
import { DISTRIBUTION } from "@/features/plugins/adapters/pluginTasks";
import { localizedText } from "@flame/component-sdk";

export interface ListedPlugin {
  readonly installation: InstalledPackage;
  readonly name: string;
  readonly description: string;
  /** Installed by the person, not with Flame. */
  readonly isOwn: boolean;
  /** All it does is translate Flame. */
  readonly isLanguage: boolean;
  /** There is something to set in it, or there are skills to choose from. */
  readonly isConfigurable: boolean;
  readonly searchText: string;
  readonly viewId?: string;
  readonly settingsId?: string;
}

const only = (components: readonly PluginClientComponent[], placement: string) => {
  const placed = components.filter((component) => component.placement === placement);
  return placed.length === 1 ? placed[0] : undefined;
};

/** What a plugin or a setting is called, and what it is for. */
export const labelIn = (locale: string, label: PluginLabel) => ({
  name: localizedText(label.title, label.localizedTitles, locale),
  description: localizedText(label.description, label.localizedDescriptions, locale),
});

export function listedPlugin(installation: InstalledPackage, locale: string): ListedPlugin {
  const { id, release, selected, source } = installation;
  const settings = only(release.components, "settingsPane");
  const view = only(release.components, "workspaceView");
  const { name, description } = labelIn(locale, selected);
  const contents = releaseContents(release, locale);
  return {
    installation,
    name,
    description,
    isOwn: source.kind !== "catalog" || source.catalogId !== DISTRIBUTION,
    isLanguage: contents.length === 1 && contents[0]!.kind === "languages",
    isConfigurable: release.inputs.length + release.skills.length > 0,
    searchText: [name, description, selected.title, selected.name, selected.description]
      .join("\n")
      .toLowerCase(),
    viewId: view && packageScopedId(id, view.id),
    settingsId: settings && packageScopedId(id, settings.id),
  };
}

/** The release that waits to be accepted. One of Flame's own is still to be fetched. */
export function waitingUpdate({ installation }: ListedPlugin) {
  const { distributionDigest, management, selected, source, staged } = installation;
  if (staged) return { version: staged.packageVersion };
  if (
    management !== "distribution" ||
    source.kind !== "catalog" ||
    !distributionDigest ||
    distributionDigest === selected.digest
  ) {
    return undefined;
  }
  const { entryId } = source;
  return { choice: { catalogId: DISTRIBUTION, entryId, sha256: distributionDigest } };
}

/** It is in use, but not as it should be until the person does something. */
export const needsAttention = (plugin: ListedPlugin, backend: BackendState | undefined) =>
  plugin.installation.enabled &&
  (plugin.installation.realization !== "available" ||
    backend === "failed" ||
    waitingUpdate(plugin) !== undefined);

const CONTENTS = {
  views: ({ components }, locale) =>
    components
      .filter(({ placement }) => placement !== "export")
      .map(({ title, localizedTitles }) => localizedText(title, localizedTitles, locale)),
  program: ({ backend }) => (backend ? [backend.entry.split("/").at(-1)!] : []),
  skills: ({ skills }) => skills.map(({ name }) => name),
  themes: ({ themes }) => themes.map(({ title }) => title),
  languages: ({ locales }) => locales.map(({ title }) => title),
  settings: ({ inputs }, locale) => inputs.map((input) => labelIn(locale, input).name),
} as const satisfies Record<string, (release: Release, locale: string) => string[]>;

export type ContentKind = keyof typeof CONTENTS;

const KINDS = Object.keys(CONTENTS) as ContentKind[];

/** What a release brings along, by kind. */
export const releaseContents = (release: Release, locale: string) =>
  KINDS.flatMap((kind) => {
    const names = [...new Set(CONTENTS[kind](release, locale))];
    return names.length ? [{ kind, names }] : [];
  });

/** What comes and goes with the next release, by kind. */
export const releaseChanges = (current: Release, next: Release, locale: string) =>
  KINDS.flatMap((kind) => {
    const before = new Set(CONTENTS[kind](current, locale));
    const after = new Set(CONTENTS[kind](next, locale));
    const added = [...after.difference(before)];
    const removed = [...before.difference(after)];
    return added.length || removed.length ? [{ kind, added, removed }] : [];
  });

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
