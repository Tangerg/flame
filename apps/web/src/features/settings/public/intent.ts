import type { ComponentType } from "react";
import { PLUGINS_PANE } from "./paneIDs";
import { useSettingsPanes, type SettingsPaneSpec } from "./panes";

export function useSettingsPaneForIntent(intent: string): string {
  const panes = useSettingsPanes().filter((pane) => pane.intent === intent);
  return panes.length === 1 ? panes[0]!.id : PLUGINS_PANE;
}

type SettingsPlace = Pick<SettingsPaneSpec, "group" | "icon" | "order">;

const PLACES: Readonly<Record<string, SettingsPlace>> = {
  notifications: { group: "general", icon: "bell", order: 2 },
  "model-providers": { group: "agent", icon: "cpu", order: 0 },
  tools: { group: "agent", icon: "tool", order: 2 },
  "mcp-servers": { group: "agent", icon: "server", order: 3 },
  hooks: { group: "agent", icon: "webhook", order: 4 },
};

const EXTENSION: SettingsPlace = { group: "extensions", icon: "blocks" };

interface InstalledPage {
  id: string;
  title: string;
  localizedTitles?: Readonly<Record<string, string>>;
  settingsIntent?: string;
}

/** A plugin's page stands with the settings its intent names, or with the extensions. */
export function installedSettingsPane(
  id: string,
  { id: entryId, title, localizedTitles, settingsIntent: intent }: InstalledPage,
  component: ComponentType,
): SettingsPaneSpec {
  return {
    id,
    label: { text: title },
    localizedTitles,
    keywords: [{ text: title }, { text: entryId }],
    intent,
    ...((intent !== undefined && PLACES[intent]) || EXTENSION),
    component,
  };
}
