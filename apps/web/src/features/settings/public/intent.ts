import type { ComponentType } from "react";
import { lookupExtensionPoint } from "@/extensions/selectors/extensions";
import { PLUGINS_PANE } from "./paneIDs";
import { SETTINGS_PANE, useSettingsPanes, type SettingsPaneSpec } from "./panes";

/** The one page for this intent, or the plugins while none or several offer it. */
function paneWith(intent: string, panes: readonly SettingsPaneSpec[]): string {
  const offered = panes.filter((pane) => pane.intent === intent);
  return offered.length === 1 ? offered[0]!.id : PLUGINS_PANE;
}

export const settingsPaneForIntent = (intent: string) =>
  paneWith(intent, lookupExtensionPoint(SETTINGS_PANE));

export const useSettingsPaneForIntent = (intent: string) => paneWith(intent, useSettingsPanes());

type SettingsPlace = Pick<SettingsPaneSpec, "group" | "icon" | "order">;

const PLACES: Readonly<Record<string, SettingsPlace>> = {
  notifications: { group: "general", icon: "bell", order: 2 },
  "model-providers": { group: "agent", icon: "cpu", order: 0 },
  chatgpt: { group: "agent", icon: "user", order: 1 },
  tools: { group: "agent", icon: "tool", order: 3 },
  "mcp-servers": { group: "agent", icon: "server", order: 4 },
  hooks: { group: "agent", icon: "webhook", order: 5 },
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
