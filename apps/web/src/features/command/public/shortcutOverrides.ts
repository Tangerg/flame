import { useMemo } from "react";
import { z } from "zod";
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import {
  detectPlatform,
  formatForDisplay,
  normalizeHotkey,
  validateHotkey,
} from "@tanstack/hotkeys";
import { rehydrateOrDefault } from "@/lib/persistedStore";
import { type Paired } from "@/lib/persistedStore";
import { type Label } from "@/lib/i18n/index";
import {
  COMMAND,
  SHORTCUT,
  type CommandSpec,
  type ShortcutSpec,
} from "@/features/command/public/commands";
import { lookupExtensionPoint, useExtensionPoint } from "@/extensions/selectors/extensions";
const STORAGE_KEY = "flame.hotkey-overrides";

type Overrides = Readonly<Record<string, string | null>>;

export type ShortcutEdit = { kind: "assign"; combo: string | null } | { kind: "restore" };

type ShortcutOwner =
  | { kind: "command"; commandId: string; label: Label }
  | { kind: "fixed"; label?: Label };

export type ShortcutConflict = { combo: string; owner: ShortcutOwner };

export interface ShortcutReplacement {
  commandId: string;
  combo: string;
}

interface ShortcutOverridesState {
  overrides: Overrides;
  editShortcut: (
    commandId: string,
    edit: ShortcutEdit,
    replacement?: ShortcutReplacement,
  ) => ShortcutConflict | undefined;
  resetAll: () => void;
}

const persistSchema = z.object({
  overrides: z.record(
    z.string(),
    z
      .string()
      .refine((value) => validateHotkey(value).valid && normalizeHotkey(value) === value)
      .nullable(),
  ),
});

const _paired: Paired<
  Pick<ShortcutOverridesState, "overrides">,
  z.infer<typeof persistSchema>
> = true;

void _paired;

function requestedCombo(command: CommandSpec, overrides: Overrides): string | undefined {
  const combo = Object.hasOwn(overrides, command.id) ? overrides[command.id] : command.combo;
  return combo == null ? undefined : normalizeHotkey(combo);
}

function shortcutOwners(
  commands: readonly CommandSpec[],
  fixed: readonly ShortcutSpec[],
  overrides: Overrides,
): Map<string, ShortcutOwner> {
  // Preserve dispatch order where contributed defaults overlap.
  const owners = new Map<string, ShortcutOwner>();
  for (const command of commands) {
    const combo = requestedCombo(command, overrides);
    if (combo !== undefined) {
      owners.set(combo, { kind: "command", commandId: command.id, label: command.label });
    }
  }
  for (const shortcut of fixed) {
    owners.set(normalizeHotkey(shortcut.key), { kind: "fixed", label: shortcut.description });
  }
  return owners;
}

export const useShortcutOverrides = create<ShortcutOverridesState>()(
  persist(
    (set, get) => ({
      overrides: {},
      editShortcut: (commandId, edit, replacement) => {
        const commands = lookupExtensionPoint(COMMAND);
        const command = commands.find((entry) => entry.id === commandId);
        if (!command) return;
        const requested = edit.kind === "restore" ? command.combo : edit.combo;
        const combo = requested == null ? undefined : normalizeHotkey(requested);
        const { overrides } = get();
        const next = { ...overrides };
        if (combo !== undefined) {
          const owner = shortcutOwners(
            commands,
            lookupExtensionPoint(SHORTCUT),
            overrides,
          ).get(combo);
          if (
            owner &&
            (owner.kind === "fixed" ||
              (owner.commandId !== commandId &&
                (owner.commandId !== replacement?.commandId || combo !== replacement.combo)))
          ) {
            return { combo, owner };
          }
          for (const other of commands) {
            if (other.id !== commandId && requestedCombo(other, overrides) === combo) {
              next[other.id] = null;
            }
          }
        }
        if (edit.kind === "restore") delete next[commandId];
        else next[commandId] = combo ?? null;
        set({ overrides: next });
      },
      resetAll: () => set({ overrides: {} }),
    }),
    {
      name: STORAGE_KEY,
      storage: createJSONStorage(() => localStorage),
      partialize: (state) => ({ overrides: state.overrides }),
      merge: rehydrateOrDefault(STORAGE_KEY, persistSchema),
    },
  ),
);

export function useEffectiveCommands(): CommandSpec[] {
  const commands = useExtensionPoint(COMMAND);
  const fixed = useExtensionPoint(SHORTCUT);
  const overrides = useShortcutOverrides((state) => state.overrides);
  return useMemo(() => {
    const owners = shortcutOwners(commands, fixed, overrides);
    return commands.map((command) => {
      const combo = requestedCombo(command, overrides);
      const owner = combo === undefined ? undefined : owners.get(combo);
      if (owner?.kind === "command" && owner.commandId === command.id) {
        return { ...command, combo };
      }
      const { combo: _declared, ...rest } = command;
      void _declared;
      return rest;
    });
  }, [commands, fixed, overrides]);
}

export function useCommandCombo(commandId: string): string | undefined {
  return useEffectiveCommands().find((command) => command.id === commandId)?.combo;
}

// macOS writes a shortcut as one run of symbols; the library separates them with spaces.
export function shortcutLabel(combo: string): string {
  return formatForDisplay(normalizeHotkey(combo), {
    separatorToken: detectPlatform() === "mac" ? "" : undefined,
  });
}

export function useCommandShortcutLabel(commandId: string): string | undefined {
  const combo = useCommandCombo(commandId);
  return combo && shortcutLabel(combo);
}
