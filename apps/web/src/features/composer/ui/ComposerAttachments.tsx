import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { type RefObject, useRef, useState } from "react";
import {
  type ComposerDraftReference,
  type ComposerImage,
  type ComposerImageAttachment,
  type ComposerAttachment,
  type DraftTextAttachment,
} from "@/features/composer/public/attachments";
import { countLines } from "@/features/composer/domain/largePaste";
import { AnimatePresence, motion } from "motion/react";
import { chipPresence } from "@/lib/motion";
import { Chip } from "@/ui/index";
import {
  Chip as UIChip,
  DialogPresence,
  ImagePreview,
  ButtonPrimitive,
  TextEditorDialog,
  Modal,
  Button,
  Tooltip,
  Icon,
} from "@flame/ui";

import { useT, type Translate } from "@/lib/i18n/index";
import { composerStyles } from "@/features/composer/ui/composerStyles";
import { face, type as typeStep } from "@flame/ui/tokens.stylex";
import { ReferenceBody, useReferencePresentation } from "@/features/composer/public/ReferenceBody";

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
        names.set(part.id, t("composer.image.numbered", { index: imagePosition }));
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
  const renderAttachment = (part: ComposerAttachment) => {
    const remove = () => {
      onRemove(part.id);
      composerInput.current?.focus();
    };
    switch (part.kind) {
      case "attachment":
        return (
          <Chip
            icon="file-text"
            kind="attached"
            title={part.content.mediaType}
            onClose={remove}
            closeLabel={t("common.remove")}
          >
            {part.label}
          </Chip>
        );
      case "reference":
        return <ReferenceChip reference={part} onRemove={remove} />;
      case "text":
        return (
          <TextAttachmentChip
            attachment={part}
            name={attachmentNames.get(part.id) ?? t("composer.textAttachment.title")}
            composerInput={composerInput}
            onRemove={remove}
            onEdit={(text) => onEditText(part.id, text)}
            onRestore={(text) => onMoveTextToEditor(part.id, text)}
          />
        );
      case "image": {
        if (part.status === "ready")
          return <ImageThumb image={part} name={nameOf(part)} onRemove={remove} />;
        const status = imageStatus(part);
        const removeLabel = t("composer.removeImage", { name: nameOf(part) });
        if (part.status === "failed") {
          return (
            <>
              <span {...stylex.props(composerStyles.attachmentFailureText)}>{status}</span>
              <Button
                variant="ghost"
                size="sm"
                className={stylex.props(composerStyles.attachmentFailureAction).className}
                aria-label={removeLabel}
                onClick={remove}
              >
                {t("common.remove")}
              </Button>
            </>
          );
        }
        return (
          <Chip
            icon="file-image"
            kind="attached"
            title={status}
            onClose={remove}
            closeLabel={removeLabel}
          >
            {status}
          </Chip>
        );
      }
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
      {parts.length > 0 && (
        <div data-slot="composer-attachments" {...stylex.props(composerStyles.tray)}>
          <AnimatePresence initial={false}>
            {parts.map((part) => (
              <motion.div
                key={part.id}
                {...chipPresence}
                {...stylex.props(
                  composerStyles.attachment,
                  part.kind === "image" &&
                    part.status === "failed" &&
                    composerStyles.attachmentFailure,
                )}
              >
                {renderAttachment(part)}
              </motion.div>
            ))}
          </AnimatePresence>
        </div>
      )}
    </>
  );
}

function ImageThumb({
  image,
  name,
  onRemove,
}: {
  image: ComposerImage;
  name: string;
  onRemove: () => void;
}) {
  const t = useT();
  const src = `data:${image.mime};base64,${image.data}`;
  return (
    <UIChip variant="secondary" color="default" {...stylex.props(composerStyles.thumb)}>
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
            aria-label={t("composer.image.preview", { name })}
            data-focus-inset=""
            title={image.name}
            {...stylex.props(composerStyles.thumbOpen)}
          >
            <img src={src} alt={image.name ?? ""} {...stylex.props(composerStyles.thumbImage)} />
          </ButtonPrimitive>
        }
      />
      <Tooltip>
        <Button
          aria-label={t("composer.removeImage", { name })}
          onClick={onRemove}
          variant="tertiary"
          isIconOnly
          size="sm"
        >
          <Icon glyph={iconGlyph("x")} size="sm" />
        </Button>
        <Tooltip.Content>{t("composer.removeImage", { name })}</Tooltip.Content>
      </Tooltip>
    </UIChip>
  );
}

// The producer owns the captured reference. Only removing it edits the draft.
function ReferenceChip({
  reference,
  onRemove,
}: {
  reference: ComposerDraftReference;
  onRemove: () => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const openSource = useRef<(() => void) | null>(null);
  const presentation = useReferencePresentation(reference.text);
  return (
    <>
      <Chip
        icon={presentation.icon}
        kind="attached"
        title={t("composer.reference.review")}
        onOpen={() => setOpen(true)}
        onClose={onRemove}
        closeLabel={t("composer.reference.remove")}
      >
        {reference.label}
      </Chip>
      <Modal
        open={open}
        onOpenChange={setOpen}
        onOpenChangeComplete={(opened) => {
          if (opened) return;
          const navigate = openSource.current;
          openSource.current = null;
          navigate?.();
        }}
      >
        <Modal.Backdrop>
          <Modal.Container>
            <Modal.Dialog>
              <Modal.CloseTrigger aria-label={t("common.close")} />
              <Modal.Header>
                <Modal.Heading>{reference.label}</Modal.Heading>
              </Modal.Header>
              <Modal.Body
                {...stylex.props([composerStyles.referenceText, face.mono, typeStep.code])}
              >
                <ReferenceBody
                  reference={presentation}
                  onNavigate={(navigate) => {
                    openSource.current = navigate;
                    setOpen(false);
                  }}
                />
              </Modal.Body>
            </Modal.Dialog>
          </Modal.Container>
        </Modal.Backdrop>
      </Modal>
    </>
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
      <Chip
        icon="file-text"
        kind="attached"
        title={t("composer.textAttachment.review")}
        onOpen={() => {
          exit.current = null;
          setDraft(attachment.text);
        }}
        onClose={onRemove}
        closeLabel={t("composer.textAttachment.remove")}
      >
        {name}
      </Chip>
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
