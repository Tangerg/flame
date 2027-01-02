import { FileText } from "@flame/icons/react";
import { useRef, useState } from "react";
import { AttachmentChip } from "../basic/attachment-chip";
import { DialogPresence } from "../dialog-presence";
import { TextEditorDialog } from "./text-editor-dialog";

const graphemes = new Intl.Segmenter();
const lineBreak = /\r\n|[\r\n\u2028\u2029]/u;

/** The first nonblank line, cut only between complete characters. */
export function firstLineLabel(text: string, limit: number) {
  const line = text.trimStart().split(lineBreak, 1)[0]?.trimEnd() ?? "";
  let length = 0;
  for (const { index } of graphemes.segment(line)) {
    if (length === limit) return line.slice(0, index).trimEnd() + "…";
    length++;
  }
  return line;
}

/** The actions and live size shown while editing a text attachment. */
export interface TextAttachmentLabels {
  title: string;
  hint: string;
  save: string;
  cancel: string;
  remove: string;
  move: string;
  lines(count: number): string;
  characters(count: number): string;
}

function textSize(text: string, labels: TextAttachmentLabels) {
  const lines = text.split(lineBreak).length;
  if (lines > 1) return labels.lines(lines);
  let count = 0;
  for (const _ of graphemes.segment(text)) {
    count++;
  }
  return labels.characters(count);
}

/** Use the same label for the tray announcement and for disambiguating equal names. */
export function textAttachmentLabel(
  text: string,
  labels: TextAttachmentLabels,
) {
  return {
    name: firstLineLabel(text, 64) || labels.title,
    size: textSize(text, labels),
  };
}

/** The containing editor owns saved changes, moves and removal. */
export interface TextAttachmentProps {
  text: string;
  labels: TextAttachmentLabels;
  label?: { name: string; size?: string };
  captureFocusReturn?(): (() => void) | null;
  onSave(text: string): void;
  onRemove(): void;
  /**
   * Runs once the dialog has left, for the editor to take the focus as well.
   */
  onMove(text: string): void;
}

/** Preview or edit an attachment without changing the containing draft until save or move. */
export function TextAttachment({
  text,
  labels,
  label,
  captureFocusReturn,
  onSave,
  onRemove,
  onMove,
}: TextAttachmentProps) {
  const { name, size } = label ?? textAttachmentLabel(text, labels);
  const [draft, setDraft] = useState<string | null>(null);
  const empty = !draft?.trim();
  const opener = useRef<HTMLElement>(null);
  const restore = useRef<(() => void) | null>(null);
  const moved = useRef<string | null>(null);
  return (
    <>
      <AttachmentChip
        icon={FileText}
        detail={size}
        hint={labels.hint}
        preview={{ text }}
        onOpen={(trigger) => {
          opener.current = trigger;
          moved.current = null;
          setDraft(text);
        }}
        onPointerDownCapture={() => {
          restore.current = captureFocusReturn?.() ?? null;
        }}
        onKeyDownCapture={() => {
          restore.current = null;
        }}
        remove={{ label: labels.remove, onClick: onRemove }}
      >
        {name}
      </AttachmentChip>
      <DialogPresence>
        {draft !== null && (
          <TextEditorDialog
            open
            title={labels.title}
            detail={textSize(draft, labels)}
            value={draft}
            onValueChange={setDraft}
            font="mono"
            disabled={empty}
            submitLabel={labels.save}
            cancelLabel={labels.cancel}
            secondaryAction={{
              label: labels.move,
              disabled: empty,
              onClick: () => {
                moved.current = draft;
                setDraft(null);
              },
            }}
            finalFocus={() => {
              const back = restore.current;
              restore.current = null;
              if (!back) return opener.current;
              back();
              return false;
            }}
            onSubmit={() => {
              setDraft(null);
              onSave(draft);
            }}
            onClose={() => setDraft(null)}
            onOpenChangeComplete={(open) => {
              if (!open && moved.current !== null) onMove(moved.current);
            }}
          />
        )}
      </DialogPresence>
    </>
  );
}
