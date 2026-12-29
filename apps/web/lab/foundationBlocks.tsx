import {
  BlockEditor,
  Button,
  Toolbar,
  type BlockSelection,
  type EditorBlock,
  type EditorParagraph,
} from "@flame/ui";
import { useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function BlockEditorExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const changes = variant === views.states.id;
  const readOnly = variant === views.readOnly.id;
  const [selection, select] = useState<BlockSelection>();
  const [edits, setEdits] = useState<Record<string, string>>(
    changes ? { hours: copy.revisedSentence } : {},
  );
  const [deleted, setDeleted] = useState<string[]>(changes ? ["place"] : []);
  const paragraphs: { key: string; paragraph: EditorParagraph; added?: boolean }[] = [
    { key: "title", paragraph: { text: copy.editNotice, heading: "title", align: "center" } },
    { key: "time", paragraph: { text: copy.editHours, heading: 2 } },
    { key: "hours", paragraph: { text: copy.originalSentence } },
    { key: "place", paragraph: { text: copy.editOldRoom } },
    { key: "entry", paragraph: { text: changes ? copy.editNewRoom : "" }, added: changes },
  ];
  const blocks = paragraphs
    .filter(({ key, added }) => !added || !deleted.includes(key))
    .map(({ key, paragraph, added }): EditorBlock => {
      const removed = deleted.includes(key);
      const changed = key in edits && edits[key] !== paragraph.text;
      return {
        key,
        change: removed
          ? { kind: "deleted", label: copy.fileDeleted }
          : added
            ? { kind: "new", label: copy.blockNew }
            : changed
              ? { kind: "changed", label: copy.blockChanged }
              : undefined,
        paragraph: {
          ...paragraph,
          text: edits[key] ?? paragraph.text,
          onCommit: (text) => {
            setEdits({ ...edits, [key]: text });
            observe("commit", text);
          },
        },
        actions: !readOnly && (
          <Toolbar label={copy.actions}>
            <Button
              variant="ghost"
              onClick={() => {
                setDeleted(removed ? deleted.filter((item) => item !== key) : [...deleted, key]);
                observe(removed ? "restore" : "delete", key);
              }}
            >
              {removed ? copy.restoreName : copy.blockDelete}
            </Button>
          </Toolbar>
        ),
      };
    });
  return (
    <BlockEditor
      label={copy.editNotice}
      description={copy.blockMove}
      emptyLabel={copy.blockEmpty}
      editLabel={copy.blockText}
      editDescription={copy.blockEdit}
      blocks={blocks}
      readOnly={readOnly}
      selection={selection}
      onSelectionChange={(next) => {
        select(next);
        observe("select", next.key);
      }}
    />
  );
}
