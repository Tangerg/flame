import { iconGlyph } from "@/ui/icons/index";
import { type RefObject, useMemo } from "react";
import type { ComposerAttachment } from "@/features/composer/public/attachments";
import {
  AttachmentChip,
  AttachmentTray,
  type AttachmentEntry,
  TextAttachment,
  textAttachmentLabel,
  type TextAttachmentLabels,
} from "@flame/ui";
import { imageGalleryLabels } from "@/ui/imageLabels";

import { useT, type Translate } from "@/lib/i18n/index";
import type { DraftEditorHandle } from "./DraftEditor";
import { ReferenceChip } from "@/features/composer/public/ReferenceChip";

function textLabels(t: Translate): TextAttachmentLabels {
  return {
    title: t("composer.textAttachment.title"),
    hint: t("composer.textAttachment.keys"),
    remove: t("composer.textAttachment.remove"),
    move: t("composer.textAttachment.restore"),
    save: t("composer.textAttachment.save"),
    cancel: t("common.cancel"),
    lines: (count) => t("composer.textAttachment.lines", { count }),
    characters: (count) => t("composer.textAttachment.chars", { count }),
  };
}

interface AttachmentLabel {
  name: string;
  size?: string;
}

function draftAttachmentLabels(
  parts: readonly ComposerAttachment[],
  t: Translate,
  text: TextAttachmentLabels,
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
        ...textAttachmentLabel(part.text, text),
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
  const text = useMemo(() => textLabels(t), [t]);
  const labels = useMemo(() => draftAttachmentLabels(parts, t, text), [parts, t, text]);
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
          <TextAttachment
            text={part.text}
            labels={text}
            label={label}
            captureFocusReturn={() => editor.current?.captureFocusReturn() ?? null}
            onRemove={remove}
            onSave={(value) => editor.current?.editText(id, value)}
            onMove={(value) => editor.current?.moveTextToEditor(id, value)}
            focusAfterMove={() => editor.current?.focusEnd()}
          />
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
