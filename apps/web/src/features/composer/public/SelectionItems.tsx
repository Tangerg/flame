import type { TextSelectionInvocation } from "@flame/component-sdk";
import { Dropdown, Icon as GlyphIcon, Label, useCopy } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { useTextSelectionActions } from "./textSelection";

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
        <Dropdown.Item key={action.id} onAfterClose={() => action.run(selection)}>
          <GlyphIcon glyph={action.glyph} />
          <Label>{action.label}</Label>
        </Dropdown.Item>
      ))}
    </>
  );
}
