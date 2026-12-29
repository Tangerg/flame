import {
  BlockEditor,
  Button,
  EditBar,
  EditorSurface,
  FormField,
  Select,
  TextArea,
  Toolbar,
  type BlockSelection,
  type EditorBlock,
  type EditorParagraph,
} from "@flame/ui";
import { useRef, useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function EditBarExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const editor = useRef<HTMLDivElement>(null);
  const saving = variant === views.pending.id;
  const [history, setHistory] = useState([
    copy.originalSentence,
    variant === views.invalid.id ? "" : copy.revisedSentence,
  ]);
  const note = history.at(-1)!;
  const original = history[0]!;
  const undo =
    !saving && history.length > 1
      ? () => {
          setHistory(history.slice(0, -1));
          observe("undo");
        }
      : undefined;
  return (
    <EditorSurface ref={editor} label={copy.editNote} onUndo={undo}>
      <FormField label={copy.readerTitle} error={!note.trim() && copy.noteRequired}>
        <TextArea
          rows={3}
          value={note}
          readOnly={saving}
          onChange={(event) => setHistory([...history, event.currentTarget.value])}
        />
      </FormField>
      <EditBar
        label={copy.noteDraft}
        editor={editor}
        target={history.length > 1 ? history : undefined}
        status={saving ? copy.savingNote : note === original ? copy.noChanges : copy.unsavedEdits}
        isPending={saving}
        undo={{ label: copy.undoEdit, onClick: undo }}
        discard={{
          label: copy.discard,
          title: copy.confirmTitle,
          description: copy.discardNote,
          cancelLabel: copy.cancel,
          invalidated: copy.discardChanged,
          onConfirm() {
            setHistory([original]);
            observe("discard");
          },
        }}
        action={{
          label: copy.saveText,
          disabled: note === original,
          validate: true,
          onClick() {
            setHistory([note]);
            observe("save");
          },
        }}
      />
    </EditorSurface>
  );
}

export function EditorSurfaceExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const surface = useRef<HTMLDivElement>(null);
  const [selection, select] = useState<BlockSelection | undefined>({ key: 0 });
  const [history, setHistory] = useState<EditorParagraph[][]>([
    [{ text: copy.editNotice, heading: "title" }, { text: copy.originalSentence }],
  ]);
  const paragraphs = history.at(-1)!;
  const active = selection && paragraphs[Number(selection.key)];
  function change(index: number, update: Partial<EditorParagraph>) {
    const next = paragraphs.map((paragraph, i) =>
      i === index ? { ...paragraph, ...update } : paragraph,
    );
    setHistory([...history, next]);
    observe("edits", history.length);
  }
  const undo =
    history.length > 1
      ? () => {
          setHistory(history.slice(0, -1));
          observe("edits", history.length - 2);
        }
      : undefined;
  return (
    <EditorSurface
      ref={surface}
      label={copy.editorTitle}
      onUndo={undo}
      onClearSelection={
        active
          ? () => {
              select(undefined);
              surface.current?.focus();
            }
          : undefined
      }
      inspector={
        variant === views.inspector.id && (
          <FormField label={copy.paragraphAlignment}>
            <Select<"start" | "center" | "end">
              disabled={!active}
              value={active?.align === "center" || active?.align === "end" ? active.align : "start"}
              onValueChange={(align) => {
                if (selection) {
                  change(Number(selection.key), { align: align === "start" ? undefined : align });
                }
              }}
              options={[
                { value: "start", label: copy.alignStart },
                { value: "center", label: copy.alignCenter },
                { value: "end", label: copy.alignEnd },
              ]}
            />
          </FormField>
        )
      }
    >
      <BlockEditor
        label={copy.editNotice}
        description={copy.blockMove}
        emptyLabel={copy.blockEmpty}
        editLabel={copy.blockText}
        editDescription={copy.blockEdit}
        blocks={paragraphs.map((paragraph, key) => ({
          key,
          paragraph: { ...paragraph, onCommit: (text: string) => change(key, { text }) },
        }))}
        selection={selection}
        onSelectionChange={select}
      />
      <Toolbar label={copy.actions}>
        <Button variant="ghost" disabled={!undo} onClick={undo}>
          {copy.undoEdit}
        </Button>
      </Toolbar>
    </EditorSurface>
  );
}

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
