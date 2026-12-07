import { useCommandMenuStore } from "@/features/command/menu/application/commandMenuState";

export const COMMAND_MENU_COMMAND = "command.menu";
export const WORKBENCH_SEARCH_COMMAND = "command.searchWorkbench";

export function openWorkbenchSearch(): void {
  useCommandMenuStore.getState().setOpen(true, "workbench");
}
