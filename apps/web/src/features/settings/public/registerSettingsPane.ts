import type { Contributor } from "@/extensions/definePlugin";
import { type SettingsPaneSpec, SETTINGS_PANE } from "./panes";
export function registerSettingsPane(ctx: Contributor, pane: SettingsPaneSpec) {
  return ctx.add(SETTINGS_PANE, pane);
}
