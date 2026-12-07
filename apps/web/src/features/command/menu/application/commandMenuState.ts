import { create } from "zustand";
import { lookupExtensionPoint } from "@/extensions/selectors/extensions";
import {
  COMMAND,
  type CommandMenuAction,
  type CommandSpec,
} from "@/features/command/public/commands";

type SearchScope = "workbench" | "commands";

interface CommandMenuState {
  opening: {
    scope: SearchScope;
    preparedActions: ReadonlyMap<CommandSpec, CommandMenuAction>;
  } | null;
  query: string;
  setQuery: (query: string) => void;
  setOpen: (open: boolean, scope?: SearchScope) => void;
  toggle: (scope: SearchScope) => void;
}

export const useCommandMenuStore = create<CommandMenuState>((set, get) => ({
  opening: null,
  query: "",
  setQuery: (query) => set({ query }),
  setOpen(open, scope = "commands") {
    if (!open) {
      set({ opening: null, query: "" });
      return;
    }
    if (get().opening?.scope === scope) return;
    const preparedActions = new Map<CommandSpec, CommandMenuAction>();
    for (const command of lookupExtensionPoint(COMMAND)) {
      const action = command.prepareForMenu?.();
      if (action) preparedActions.set(command, action);
    }
    set({ opening: { scope, preparedActions }, query: "" });
  },
  toggle: (scope) => get().setOpen(!get().opening, scope),
}));
