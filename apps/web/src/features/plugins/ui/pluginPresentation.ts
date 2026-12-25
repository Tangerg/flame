import type { PluginClientComponent, Release } from "@flame/runtime-client/wire";
import { type InstalledPackage, packageScopedId } from "@/features/plugins/adapters/packages";
import { DISTRIBUTION } from "@/features/plugins/adapters/pluginTasks";
import { presentationTitle } from "@/lib/i18n/presentationTitle";

export interface ListedPlugin {
  readonly installation: InstalledPackage;
  readonly name: string;
  /** Installed by the person, not with Flame. */
  readonly isOwn: boolean;
  readonly searchText: string;
  readonly viewId?: string;
  readonly settingsId?: string;
}

const only = (components: readonly PluginClientComponent[], placement: string) => {
  const placed = components.filter((component) => component.placement === placement);
  return placed.length === 1 ? placed[0] : undefined;
};

export function listedPlugin(installation: InstalledPackage, locale: string): ListedPlugin {
  const { id, release, selected, source } = installation;
  const { components, locales } = release;
  const settings = only(components, "settingsPane");
  const view = only(components, "workspaceView");
  const component = settings ?? view ?? (components.length === 1 ? components[0] : undefined);
  const language = locales.length === 1 ? locales[0] : undefined;
  const title = component?.title ?? language?.title ?? selected.name;
  const name = presentationTitle(title, component?.localizedTitles, locale);
  return {
    installation,
    name,
    isOwn: source.kind !== "catalog" || source.catalogId !== DISTRIBUTION,
    searchText: [name, title, selected.name, selected.description].join("\n").toLowerCase(),
    viewId: view && packageScopedId(id, view.id),
    settingsId: settings && packageScopedId(id, settings.id),
  };
}

const CONTENTS = {
  views: ({ components }, locale) =>
    components
      .filter(({ placement }) => placement !== "export")
      .map(({ title, localizedTitles }) => presentationTitle(title, localizedTitles, locale)),
  programs: ({ servers }) => servers.map(({ id }) => id),
  skills: ({ skills }) => skills.map(({ name }) => name),
  themes: ({ themes }) => themes.map(({ title }) => title),
  languages: ({ locales }) => locales.map(({ title }) => title),
  settings: ({ inputs }) => inputs.map(({ id }) => id),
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
  installation.release.inputs.filter(
    ({ id, required, serverId }) =>
      required && !installation.disabledServers.includes(serverId) && isUnset(installation, id),
  );

/**
 * What has to be entered once another release is in use. A value stays only with
 * a setting that both releases declare alike, and a secret not even then.
 */
export function settingsAfter(installation: InstalledPackage, next: Release) {
  const left = next.inputs.filter(({ id, key, serverId, secret }) => {
    const before = installation.release.inputs.find((input) => input.id === id);
    const isSame = before?.key === key && before.serverId === serverId && before.secret === secret;
    return !isSame || secret || isUnset(installation, id);
  });
  return {
    /** The plugin cannot be enabled without them. */
    needed: left.filter(
      ({ required, serverId }) => required && !installation.disabledServers.includes(serverId),
    ),
    /** They have a value now. */
    forgotten: left.filter(({ id }) => !isUnset(installation, id)),
  };
}
