import { type WorkspaceAccess } from "@/features/workspace/public/workspace";
import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { COMMAND } from "@/features/command/public/commands";
import { SETTINGS_PANE } from "@/features/settings/public/panes";
import { ShortcutsProvider } from "@/features/command/ShortcutsProvider";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { ShortcutsPane } from "@/features/command/shortcuts/ShortcutsPane";
const SHORTCUTS_PANE = "shortcuts";

export default function createShortcutsPlugin(workspaceAccess: WorkspaceAccess) {
  return definePlugin({
    name: "flame.builtin.shortcuts",
    setup(ctx) {
      contributeLayout(ctx.contributions, "app.overlay", {
        id: "shortcuts-provider",
        order: 50,
        component: ShortcutsProvider,
      });

      ctx.contributions.add(SETTINGS_PANE, {
        id: SHORTCUTS_PANE,
        label: "settings.pane.shortcuts",
        keywords: ["composer.key.sendDesc", "composer.key.newlineDesc"],
        group: "general",
        order: 10,
        component: ShortcutsPane,
      });

      ctx.contributions.add(COMMAND, {
        id: "shortcuts.show",
        label: "command.showShortcuts",
        combo: "Mod+/",
        run: () => openWorkspaceSettingsPane(workspaceAccess, SHORTCUTS_PANE),
      });
    },
  });
}
