import type { TextSelectionAction, TextSelectionInvocation } from "@flame/component-sdk";
import { Dropdown, Icon as GlyphIcon, Label, useCopy } from "@flame/ui";
import { useCommandShortcutLabel } from "@/features/command/public/shortcutOverrides";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { useTextSelectionActions } from "./textSelection";

function SelectionItem({
  action,
  selection,
}: {
  action: TextSelectionAction;
  selection: TextSelectionInvocation;
}) {
  const shortcut = useCommandShortcutLabel(action.id);
  return (
    <Dropdown.Item shortcut={shortcut} onAfterClose={() => action.run(selection)}>
      <GlyphIcon glyph={action.glyph} />
      <Label>{action.label}</Label>
    </Dropdown.Item>
  );
}

/** What a menu offers for the text it was opened on. */
export function SelectionItems({ selection }: { selection: TextSelectionInvocation }) {
  const t = useT();
  const actions = useTextSelectionActions();
  const copy = useCopy(selection.text, t("common.copy"), undefined, "inline");
  return (
    <>
      <Dropdown.Item onClick={() => void copy()}>
        <Icon name="copy" />
        <Label>{t("common.copy")}</Label>
      </Dropdown.Item>
      {actions.map((action) => (
        <SelectionItem key={action.id} action={action} selection={selection} />
      ))}
    </>
  );
}
