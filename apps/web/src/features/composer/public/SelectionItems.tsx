import type { TextSelectionInvocation } from "@flame/component-sdk";
import { MenuActions, shortcutLabel, useCopy } from "@flame/ui";
import { useEffectiveCommands } from "@/features/command/public/shortcutOverrides";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { useTextSelectionActions } from "./textSelection";

export function SelectionItems({ selection }: { selection: TextSelectionInvocation }) {
  const t = useT();
  const actions = useTextSelectionActions();
  const commands = useEffectiveCommands();
  const copy = useCopy(selection.text, t("common.copy"), undefined, "inline");
  return (
    <MenuActions
      items={[
        {
          id: "copy",
          icon: iconGlyph("copy"),
          label: t("common.copy"),
          onClick: () => void copy(),
        },
        ...actions.map((action) => {
          const combo = commands.find((command) => command.id === action.id)?.combo;
          return {
            id: action.id,
            icon: action.glyph,
            label: action.label,
            shortcut: combo && shortcutLabel(combo),
            onAfterClose: () => action.run(selection),
          };
        }),
      ]}
    />
  );
}
