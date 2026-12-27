import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { type ReactElement, type RefObject, useEffect, useMemo, useRef, useState } from "react";
import {
  type ComposerAttachment,
  type ComposerImageAttachment,
  type DraftTextAttachment,
} from "@/features/composer/public/attachments";
import { countLines } from "@/features/composer/domain/largePaste";
import { clsx } from "clsx";
import { AnimatePresence, motion } from "motion/react";
import { chipPresence } from "@/lib/motion";
import { Chip, reveal } from "@/ui/index";
import {
  ButtonPrimitive,
  DialogPresence,
  Icon,
  ImagePreview,
  isConcealed,
  Spinner,
  TextEditorDialog,
  Tooltip,
} from "@flame/ui";

import { useT, type Translate } from "@/lib/i18n/index";
import { composerStyles } from "@/features/composer/ui/composerStyles";
import type { DraftEditorHandle } from "@/features/composer/ui/DraftEditor";
import { AttachedText } from "@/features/composer/public/AttachedText";
import { ReferenceChip } from "@/features/composer/public/ReferenceChip";

const textPreviewSegmenter = new Intl.Segmenter();
const TEXT_PREVIEW_GRAPHEMES = 64;

function textSize(text: string, t: Translate): string {
  const lines = countLines(text);
  if (lines > 1) return t("composer.textAttachment.lines", { count: lines });
  let count = 0;
  for (const _ of textPreviewSegmenter.segment(text)) count++;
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

type DraftImage = Extract<ComposerAttachment, { kind: "image" }>;

const isPicture = (part: ComposerAttachment): part is DraftImage =>
  part.kind === "image" && part.status !== "failed";

export function ComposerAttachments({ parts, onRemove, editor, composerInput }: Props) {
  const t = useT();
  const labels = useMemo(() => draftAttachmentLabels(parts, t), [parts, t]);
  const labelOf = (part: ComposerImageAttachment | DraftTextAttachment) => labels.get(part.id)!;
  const imageStatus = (image: ComposerImageAttachment) =>
    t(
      image.status === "pending"
        ? "composer.image.reading"
        : image.status === "failed"
          ? "composer.image.failed"
          : "composer.image.ready",
      { name: labelOf(image).name },
    );
  const announcement = (part: ComposerAttachment) => {
    if (part.kind === "image") return imageStatus(part);
    const { name, size } = part.kind === "text" ? labelOf(part) : { name: part.label };
    return t("composer.reference.added", { name: size ? `${name} · ${size}` : name });
  };
  const remove = (part: ComposerAttachment) => () => {
    if (part.kind === "text") editor.current?.removeText(part.id);
    else onRemove(part.id);
    composerInput.current?.focus({ preventScroll: true });
  };
  const renderChip = (part: ComposerAttachment) => {
    switch (part.kind) {
      case "attachment":
        return (
          <Chip icon="file-text" onRemove={remove(part)}>
            {part.label}
          </Chip>
        );
      case "reference":
        return <ReferenceChip label={part.label} text={part.text} onRemove={remove(part)} />;
      case "text":
        return (
          <TextAttachmentChip
            attachment={part}
            label={labelOf(part)}
            editor={editor}
            onRemove={remove(part)}
          />
        );
      case "image":
        return (
          <Chip
            icon="alert"
            failed
            onRemove={remove(part)}
            removeLabel={t("composer.removeImage", { name: labelOf(part).name })}
          >
            {imageStatus(part)}
          </Chip>
        );
    }
  };
  return (
    <>
      <span role="status" aria-atomic="false" className="sr-only">
        {parts.map((part) => (
          <span key={part.id}>{announcement(part)}</span>
        ))}
      </span>
      <div
        data-slot="composer-attachments"
        {...stylex.props(composerStyles.tray, parts.length > 0 && composerStyles.trayOpen)}
      >
        <div {...stylex.props(composerStyles.trayClip)}>
          <div {...stylex.props(composerStyles.trayBody)}>
            <AttachmentRow
              parts={parts.filter(isPicture)}
              render={(image) => (
                <PictureTile image={image} name={labelOf(image).name} onRemove={remove(image)} />
              )}
            />
            <AttachmentRow parts={parts.filter((part) => !isPicture(part))} render={renderChip} />
          </div>
        </div>
      </div>
    </>
  );
}

function AttachmentRow<Part extends ComposerAttachment>({
  parts,
  render,
}: {
  parts: readonly Part[];
  render: (part: Part) => ReactElement;
}) {
  return (
    <div {...stylex.props(composerStyles.attachmentRow)}>
      <AnimatePresence initial={false}>
        {parts.map((part) => (
          <motion.div key={part.id} {...chipPresence} {...stylex.props(composerStyles.attachment)}>
            {render(part)}
          </motion.div>
        ))}
      </AnimatePresence>
    </div>
  );
}

function PictureTile({
  image,
  name,
  onRemove,
}: {
  image: DraftImage;
  name: string;
  onRemove: () => void;
}) {
  const t = useT();
  const src = image.status === "ready" ? `data:${image.mime};base64,${image.data}` : undefined;
  const removeLabel = t("composer.removeImage", { name });
  return (
    <div {...stylex.props(composerStyles.tile, reveal.host)}>
      {src ? (
        <ImagePreview
          src={src}
          alt={name}
          label={name}
          labels={{
            close: t("message.image.close"),
            description: t("message.image.description"),
            fit: t("message.image.fit"),
            actualSize: t("message.media.centerActualSize"),
            zoomIn: t("message.image.zoomIn"),
            zoomOut: t("message.image.zoomOut"),
          }}
          trigger={
            <ButtonPrimitive
              aria-label={t("message.image.view", { name })}
              data-focus-inset=""
              {...stylex.props(composerStyles.tileOpen)}
            >
              <img
                src={src}
                alt=""
                className={clsx("media-edge", stylex.props(composerStyles.tileImage).className)}
              />
            </ButtonPrimitive>
          }
        />
      ) : (
        <Spinner size="sm" />
      )}
      <Tooltip>
        <ButtonPrimitive
          aria-label={removeLabel}
          onClick={onRemove}
          {...stylex.props(composerStyles.tileRemove, reveal.shown)}
        >
          <Icon glyph={iconGlyph("x")} size="xs" />
        </ButtonPrimitive>
        <Tooltip.Content>{removeLabel}</Tooltip.Content>
      </Tooltip>
    </div>
  );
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
      <AttachedText
        label={label.name}
        text={attachment.text}
        onPress={(trigger) => {
          exit.current = null;
          restore.current ??= () => {
            if (!isConcealed(trigger)) trigger.focus({ preventScroll: true });
          };
          setDraft(attachment.text);
        }}
      >
        <Chip
          icon="file-text"
          hint={false}
          detail={label.size}
          onPointerDownCapture={() => {
            restore.current = editor.current?.captureFocusReturn() ?? null;
          }}
          onKeyDownCapture={() => {
            restore.current = null;
          }}
          onRemove={onRemove}
          removeLabel={t("composer.textAttachment.remove")}
        >
          {label.name}
        </Chip>
      </AttachedText>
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
