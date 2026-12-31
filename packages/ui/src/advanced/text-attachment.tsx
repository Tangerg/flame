import { FileText } from "@flame/icons/react";
import { useEffect, useRef, useState } from "react";
import { AttachmentChip } from "../basic/attachment-chip";
import { DialogPresence } from "../dialog-presence";
import { availableFocusTarget } from "../focus";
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
  onMove(text: string): void;
  focusAfterMove(): void;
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
  focusAfterMove,
}: TextAttachmentProps) {
  const { name, size } = label ?? textAttachmentLabel(text, labels);
  const [draft, setDraft] = useState<string | null>(null);
  const editing = draft !== null;
  const empty = !draft?.trim();
  const exit = useRef<(() => void) | null>(null);
  const restore = useRef<(() => void) | null>(null);
  function close(returnFocus: (() => void) | null) {
    if (exit.current) return;
    const origin = document.activeElement;
    exit.current = () => {
      const active = document.activeElement;
      if (active === origin || active === document.body) returnFocus?.();
    };
    restore.current = null;
    setDraft(null);
  }
  // A move can unmount the attachment. Wait for the modal to release its scope, not its animation.
  useEffect(() => {
    if (!editing) return;
    return () => {
      if (exit.current) queueMicrotask(exit.current);
      exit.current = null;
    };
  }, [editing]);
  return (
    <>
      <AttachmentChip
        icon={FileText}
        detail={size}
        hint={labels.hint}
        preview={{ text }}
        onOpen={(trigger) => {
          exit.current = null;
          if (!restore.current) {
            restore.current = () => {
              if (availableFocusTarget(trigger)) {
                trigger.focus({ preventScroll: true });
              }
            };
          }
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
        {editing && (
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
                close(focusAfterMove);
                onMove(draft);
              },
            }}
            finalFocus={false}
            onSubmit={() => {
              close(restore.current);
              onSave(draft);
            }}
            onClose={() => close(restore.current)}
          />
        )}
      </DialogPresence>
    </>
  );
}
