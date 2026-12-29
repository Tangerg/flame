import { iconGlyph } from "@/ui/icons/index";
import { type RefObject, useEffect, useMemo, useRef, useState } from "react";
import type {
  ComposerAttachment,
  DraftTextAttachment,
} from "@/features/composer/public/attachments";
import { countLines } from "@/features/composer/domain/largePaste";
import {
  AttachmentChip,
  AttachmentTray,
  type AttachmentEntry,
  DialogPresence,
  isConcealed,
  TextEditorDialog,
} from "@flame/ui";
import { imageGalleryLabels } from "@/ui/imageLabels";

import { useT, type Translate } from "@/lib/i18n/index";
import type { DraftEditorHandle } from "./DraftEditor";
import { ReferenceChip } from "@/features/composer/public/ReferenceChip";

const textPreviewSegmenter = new Intl.Segmenter();
const TEXT_PREVIEW_GRAPHEMES = 64;

function textSize(text: string, t: Translate): string {
  const lines = countLines(text);
  if (lines > 1) return t("composer.textAttachment.lines", { count: lines });
  let count = 0;
  for (const _ of textPreviewSegmenter.segment(text)) {
    count++;
  }
  return t("composer.textAttachment.chars", { count });
}

function textAttachmentName(text: string, t: Translate): string {
  const [line = ""] = text.trimStart().split(/[\r\n\u2028\u2029]/, 1);
  const firstLine = line.trimEnd();
  if (!firstLine) return t("composer.textAttachment.title");
  let graphemes = 0;
  for (const { index } of textPreviewSegmenter.segment(firstLine)) {
    if (graphemes === TEXT_PREVIEW_GRAPHEMES) return `${firstLine.slice(0, index).trimEnd()}…`;
    graphemes++;
  }
  return firstLine;
}

interface AttachmentLabel {
  name: string;
  size?: string;
}

function draftAttachmentLabels(
  parts: readonly ComposerAttachment[],
  t: Translate,
): ReadonlyMap<string, AttachmentLabel> {
  const names = new Map<string, AttachmentLabel>();
  const namedParts: (AttachmentLabel & { id: string; kind: "image" | "text" })[] = [];
  let imagePosition = 0;
  for (const part of parts) {
    if (part.kind === "reference" || part.kind === "attachment") continue;
    if (part.kind === "image") {
      imagePosition++;
      if (!part.name) {
        names.set(part.id, { name: t("message.image.numbered", { index: imagePosition }) });
        continue;
      }
      namedParts.push({ id: part.id, kind: part.kind, name: part.name });
    } else {
      namedParts.push({
        id: part.id,
        kind: part.kind,
        name: textAttachmentName(part.text, t),
        size: textSize(part.text, t),
      });
    }
  }
  const groups = Map.groupBy(namedParts, ({ kind, name, size }) => `${kind}:${size ?? ""}:${name}`);
  for (const siblings of groups.values()) {
    for (const [index, { id, kind, name, size }] of siblings.entries()) {
      let label = name;
      if (siblings.length > 1) {
        const occurrence = `(${index + 1})`;
        label = kind === "image" ? `${name} ${occurrence}` : `${occurrence} ${name}`;
      }
      names.set(id, { name: label, size });
    }
  }
  return names;
}

interface Props {
  parts: readonly ComposerAttachment[];
  onRemove: (id: string) => void;
  editor: RefObject<DraftEditorHandle | null>;
  composerInput: RefObject<HTMLElement | null>;
}

export function ComposerAttachments({ parts, onRemove, editor, composerInput }: Props) {
  const t = useT();
  const labels = useMemo(() => draftAttachmentLabels(parts, t), [parts, t]);
  const items = parts.map((part): AttachmentEntry => {
    const { id } = part;
    const remove = () => {
      if (part.kind === "text") {
        editor.current?.removeText(id);
      } else {
        onRemove(id);
      }
      composerInput.current?.focus({ preventScroll: true });
    };
    const action = { label: t("common.remove"), onClick: remove };
    if (part.kind === "image") {
      const { name } = labels.get(id)!;
      const announcement = t(
        part.status === "pending"
          ? "composer.image.reading"
          : part.status === "failed"
            ? "composer.image.failed"
            : "composer.image.ready",
        { name },
      );
      if (part.status === "failed") {
        return {
          id,
          announcement,
          content: (
            <AttachmentChip icon={iconGlyph("alert")} failed remove={action}>
              {announcement}
            </AttachmentChip>
          ),
        };
      }
      return {
        id,
        announcement,
        image:
          part.status === "ready"
            ? { src: `data:${part.mime};base64,${part.data}`, alt: name }
            : undefined,
        label: part.status === "pending" ? announcement : t("message.image.view", { name }),
        remove: { label: t("composer.removeImage", { name }), onClick: remove },
      };
    }
    if (part.kind === "text") {
      const label = labels.get(id)!;
      const { name, size } = label;
      return {
        id,
        announcement: t("composer.reference.added", { name: size ? `${name} · ${size}` : name }),
        content: (
          <TextAttachmentChip attachment={part} label={label} editor={editor} onRemove={remove} />
        ),
      };
    }
    return {
      id,
      announcement: t("composer.reference.added", { name: part.label }),
      content:
        part.kind === "reference" ? (
          <ReferenceChip label={part.label} text={part.text} onRemove={remove} />
        ) : (
          <AttachmentChip icon={iconGlyph("file-text")} remove={action}>
            {part.label}
          </AttachmentChip>
        ),
    };
  });
  return <AttachmentTray items={items} draft labels={imageGalleryLabels(t)} />;
}

function TextAttachmentChip({
  attachment,
  label,
  editor,
  onRemove,
}: {
  attachment: DraftTextAttachment;
  label: AttachmentLabel;
  editor: RefObject<DraftEditorHandle | null>;
  onRemove: () => void;
}) {
  const t = useT();
  const [draft, setDraft] = useState<string | null>(null);
  const empty = !draft?.trim();
  const exit = useRef<(() => void) | null>(null);
  const restore = useRef<(() => void) | null>(null);
  const close = (returnFocus = restore.current) => {
    const origin = document.activeElement;
    exit.current = () => {
      const active = document.activeElement;
      if (active === origin || active === document.body) returnFocus?.();
    };
    restore.current = null;
    setDraft(null);
  };
  // Return once the modal has released its aria-hidden scope. Waiting for
  // the exit animation loses keystrokes typed just after Save or Escape.
  useEffect(() => {
    if (draft !== null || !exit.current) return;
    queueMicrotask(exit.current);
    exit.current = null;
  }, [draft]);
  return (
    <>
      <AttachmentChip
        icon={iconGlyph("file-text")}
        detail={label.size}
        hint={t("composer.textAttachment.keys")}
        preview={{ text: attachment.text }}
        onOpen={(trigger) => {
          exit.current = null;
          restore.current ??= () => {
            if (!isConcealed(trigger)) trigger.focus({ preventScroll: true });
          };
          setDraft(attachment.text);
        }}
        onPointerDownCapture={() => {
          restore.current = editor.current?.captureFocusReturn() ?? null;
        }}
        onKeyDownCapture={() => {
          restore.current = null;
        }}
        remove={{ label: t("composer.textAttachment.remove"), onClick: onRemove }}
      >
        {label.name}
      </AttachmentChip>
      <DialogPresence>
        {draft !== null && (
          <TextEditorDialog
            open
            title={t("composer.textAttachment.title")}
            detail={textSize(draft, t)}
            value={draft}
            onValueChange={setDraft}
            font="mono"
            disabled={empty}
            submitLabel={t("composer.textAttachment.save")}
            cancelLabel={t("common.cancel")}
            secondaryAction={{
              label: t("composer.textAttachment.restore"),
              disabled: empty,
              onClick: () => {
                close(editor.current?.focusEnd);
                editor.current?.moveTextToEditor(attachment.id, draft);
              },
            }}
            finalFocus={false}
            onSubmit={() => {
              close();
              editor.current?.editText(attachment.id, draft);
            }}
            onClose={() => close()}
          />
        )}
      </DialogPresence>
    </>
  );
}
