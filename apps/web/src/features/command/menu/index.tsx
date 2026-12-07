import { contributeLayout } from "@/extensions/contributeHelpers";
import { definePlugin } from "@/extensions/definePlugin";
import { COMMAND } from "@/features/command/public/commands";
import { useCommandMenuStore } from "@/features/command/menu/application/commandMenuState";
import {
  COMMAND_MENU_COMMAND,
  WORKBENCH_SEARCH_COMMAND,
  WORKBENCH_SEARCH_COMBO,
} from "@/features/command/menu/public/commandMenu";
import { CommandMenu } from "@/features/command/menu/ui/CommandMenu";
export default definePlugin({
  name: "flame.builtin.command-menu",
  setup(ctx) {
    contributeLayout(ctx.contributions, "app.overlay", {
      id: "command-menu",
      order: 20,
      component: CommandMenu,
    });
    ctx.contributions.add(COMMAND, {
      id: COMMAND_MENU_COMMAND,
      label: "command.openCommandMenu",
      combo: "Mod+Shift+P",
      run: () => useCommandMenuStore.getState().toggle("commands"),
    });
    ctx.contributions.add(COMMAND, {
      id: WORKBENCH_SEARCH_COMMAND,
      label: "workbenchSearch.title",
      combo: WORKBENCH_SEARCH_COMBO,
      run: () => useCommandMenuStore.getState().toggle("workbench"),
    });
  },
});
