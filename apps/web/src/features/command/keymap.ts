import { useMemo } from "react";
import { SHORTCUT, type CommandSpec, type ShortcutSpec } from "@/features/command/public/commands";
import { useEffectiveCommands } from "@/features/command/public/shortcutOverrides";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
function commandShortcuts(commands: readonly CommandSpec[]): ShortcutSpec[] {
  return commands.flatMap((command) =>
    command.combo === undefined
      ? []
      : [
          {
            key: command.combo,
            description: command.label,
            allowInInputs: true,
            handler: (event: KeyboardEvent) => {
              event.preventDefault();
              void command.run();
            },
          },
        ],
  );
}

export function useKeymap(): ShortcutSpec[] {
  const commands = useEffectiveCommands();
  const shortcuts = useExtensionPoint(SHORTCUT);
  return useMemo(() => [...commandShortcuts(commands), ...shortcuts], [commands, shortcuts]);
}
