import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { type ReactElement, type RefObject, useRef, useState } from "react";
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
  Spinner,
  TextEditorDialog,
  Tooltip,
} from "@flame/ui";

import { useT, type Translate } from "@/lib/i18n/index";
import { composerStyles } from "@/features/composer/ui/composerStyles";
import { AttachedText } from "@/features/composer/public/AttachedText";
import { ReferenceChip } from "@/features/composer/public/ReferenceChip";

const textPreviewSegmenter = new Intl.Segmenter();
const TEXT_PREVIEW_GRAPHEMES = 64;

function textAttachmentName(text: string, t: Translate): string {
  const [line = ""] = text.trimStart().split(/[\r\n\u2028\u2029]/, 1);
  const firstLine = line.trimEnd();
  if (!firstLine) {
    const lines = countLines(text);
    return lines > 1
      ? t("composer.textAttachment.lines", { count: lines })
      : t("composer.textAttachment.chars", { count: text.length });
  }
  let graphemes = 0;
  for (const { index } of textPreviewSegmenter.segment(firstLine)) {
    if (graphemes === TEXT_PREVIEW_GRAPHEMES) return `${firstLine.slice(0, index).trimEnd()}…`;
    graphemes++;
  }
  return firstLine;
}

export function draftAttachmentNames(
  parts: readonly ComposerAttachment[],
  t: Translate,
): ReadonlyMap<string, string> {
  const names = new Map<string, string>();
  const namedParts: { id: string; kind: "image" | "text"; name: string }[] = [];
  let imagePosition = 0;
  for (const part of parts) {
    if (part.kind === "reference" || part.kind === "attachment") continue;
    let name: string;
    if (part.kind === "image") {
      imagePosition++;
      if (!part.name) {
        names.set(part.id, t("message.image.numbered", { index: imagePosition }));
        continue;
      }
      name = part.name;
    } else {
      name = textAttachmentName(part.text, t);
    }
    namedParts.push({ id: part.id, kind: part.kind, name });
  }
  const groups = Map.groupBy(namedParts, ({ kind, name }) => `${kind}:${name}`);
  for (const siblings of groups.values()) {
    for (const [index, { id, kind, name }] of siblings.entries()) {
      let label = name;
      if (siblings.length > 1) {
        const occurrence = `(${index + 1})`;
        label = kind === "image" ? `${name} ${occurrence}` : `${occurrence} ${name}`;
      }
      names.set(id, label);
    }
  }
  return names;
}

interface Props {
  parts: readonly ComposerAttachment[];
  attachmentNames: ReadonlyMap<string, string>;
  onRemove: (id: string) => void;
  onEditText: (id: string, text: string) => boolean;
  onMoveTextToEditor: (id: string, text: string) => void;
  composerInput: RefObject<HTMLElement | null>;
}

type DraftImage = Extract<ComposerAttachment, { kind: "image" }>;

const isPicture = (part: ComposerAttachment): part is DraftImage =>
  part.kind === "image" && part.status !== "failed";

export function ComposerAttachments({
  parts,
  attachmentNames,
  onRemove,
  onEditText,
  onMoveTextToEditor,
  composerInput,
}: Props) {
  const t = useT();
  const nameOf = (image: ComposerImageAttachment) => attachmentNames.get(image.id) ?? "";
  const imageStatus = (image: ComposerImageAttachment) =>
    t(
      image.status === "pending"
        ? "composer.image.reading"
        : image.status === "failed"
          ? "composer.image.failed"
          : "composer.image.ready",
      { name: nameOf(image) },
    );
  const remove = (part: ComposerAttachment) => () => {
    onRemove(part.id);
    composerInput.current?.focus();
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
            name={attachmentNames.get(part.id) ?? t("composer.textAttachment.title")}
            composerInput={composerInput}
            onRemove={remove(part)}
            onEdit={(text) => onEditText(part.id, text)}
            onRestore={(text) => onMoveTextToEditor(part.id, text)}
          />
        );
      case "image":
        return (
          <Chip
            icon="alert"
            failed
            onRemove={remove(part)}
            removeLabel={t("composer.removeImage", { name: nameOf(part) })}
          >
            {imageStatus(part)}
          </Chip>
        );
    }
  };
  return (
    <>
      <span role="status" aria-atomic="false" className="sr-only">
        {parts.map((part) =>
          part.kind === "text" ? null : (
            <span key={part.id}>
              {part.kind === "image"
                ? imageStatus(part)
                : t("composer.reference.added", { name: part.label })}
            </span>
          ),
        )}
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
                <PictureTile image={image} name={nameOf(image)} onRemove={remove(image)} />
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

interface ReviewExit {
  origin: Element | null;
  returnTo: "chip" | HTMLElement | null;
}

function TextAttachmentChip({
  attachment,
  name,
  composerInput,
  onRemove,
  onEdit,
  onRestore,
}: {
  attachment: DraftTextAttachment;
  name: string;
  composerInput: RefObject<HTMLElement | null>;
  onRemove: () => void;
  onEdit: (text: string) => boolean;
  onRestore: (text: string) => void;
}) {
  const t = useT();
  const [draft, setDraft] = useState<string | null>(null);
  const exit = useRef<ReviewExit | null>(null);
  const finalFocus = () => {
    if (!exit.current?.origin) return false;
    const { origin, returnTo } = exit.current;
    const active = origin.ownerDocument.activeElement;
    if (active !== origin && active !== origin.ownerDocument.body) return false;
    if (returnTo === "chip") return true;
    if (!returnTo?.isConnected) return false;
    return returnTo;
  };
  return (
    <>
      <AttachedText
        label={name}
        text={attachment.text}
        onPress={() => {
          exit.current = null;
          setDraft(attachment.text);
        }}
      >
        <Chip
          icon="file-text"
          hint={false}
          onRemove={onRemove}
          removeLabel={t("composer.textAttachment.remove")}
        >
          {name}
        </Chip>
      </AttachedText>
      <DialogPresence>
        {draft !== null && (
          <TextEditorDialog
            open
            title={name}
            value={draft}
            onValueChange={setDraft}
            font="mono"
            submitLabel={t("composer.textAttachment.save")}
            cancelLabel={t("common.cancel")}
            secondaryAction={{
              label: t("composer.textAttachment.restore"),
              onClick: () => {
                exit.current = { origin: document.activeElement, returnTo: composerInput.current };
                onRestore(draft);
                setDraft(null);
              },
            }}
            finalFocus={finalFocus}
            onSubmit={() => {
              const closing: ReviewExit = {
                origin: document.activeElement,
                returnTo: composerInput.current,
              };
              exit.current = closing;
              if (onEdit(draft)) closing.returnTo = "chip";
              setDraft(null);
            }}
            onClose={() => {
              exit.current = { origin: document.activeElement, returnTo: "chip" };
              setDraft(null);
            }}
          />
        )}
      </DialogPresence>
    </>
  );
}
