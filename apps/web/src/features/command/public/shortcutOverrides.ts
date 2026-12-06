import { useMemo } from "react";
import { z } from "zod";
import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { normalizeHotkey, validateHotkey } from "@tanstack/hotkeys";
import { rehydrateOrDefault } from "@/lib/persistedStore";
import { type Paired } from "@/lib/persistedStore";
import { COMMAND, type CommandSpec } from "@/features/command/public/commands";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
const STORAGE_KEY = "flame.hotkey-overrides";

interface ShortcutOverridesState {
  overrides: Readonly<Record<string, string | null>>;
  rebind: (commandId: string, combo: string | null, replacedCommandId?: string) => void;
  reset: (commandId: string) => void;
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

export const useShortcutOverrides = create<ShortcutOverridesState>()(
  persist(
    (set) => ({
      overrides: {},
      rebind: (commandId, combo, replacedCommandId) =>
        set((state) => ({
          overrides: {
            ...state.overrides,
            ...(replacedCommandId && { [replacedCommandId]: null }),
            [commandId]: combo === null ? null : normalizeHotkey(combo),
          },
        })),
      reset: (commandId) =>
        set((state) => {
          const overrides = { ...state.overrides };
          delete overrides[commandId];
          return { overrides };
        }),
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

function effectiveCombo(
  command: Pick<CommandSpec, "id" | "combo">,
  overrides: Readonly<Record<string, string | null>>,
): string | undefined {
  if (Object.hasOwn(overrides, command.id)) return overrides[command.id] ?? undefined;
  return command.combo;
}

export function useEffectiveCommands(): CommandSpec[] {
  const commands = useExtensionPoint(COMMAND);
  const overrides = useShortcutOverrides((state) => state.overrides);
  return useMemo(
    () =>
      commands.map((command) => {
        const combo = effectiveCombo(command, overrides);
        const { combo: _declared, ...rest } = command;
        void _declared;
        return combo === undefined ? rest : { ...rest, combo };
      }),
    [commands, overrides],
  );
}

export function useCommandCombo(commandId: string): string | undefined {
  return useEffectiveCommands().find((command) => command.id === commandId)?.combo;
}
