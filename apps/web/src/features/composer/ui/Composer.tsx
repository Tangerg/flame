import { useComposer } from "@/features/composer/public/composer";
import { ComposerEditor } from "./ComposerEditor";
import { useNotifications } from "@/features/notifications/public/notifier";
import { AgentComposerFooter, AgentComposerSurface } from "@/ui/agent/index";
import { composerStyles } from "@/features/composer/ui/composerStyles";
import { useLocale, useT } from "@/lib/i18n/index";
import { isImageFile } from "@/features/composer/adapters/imageFiles";
import { type ComposerImageIntake } from "@/features/composer/application/state";
import { Slot } from "@/extensions/host/Slot";
import {
  ComposerAttachments,
  draftAttachmentNames,
} from "@/features/composer/ui/ComposerAttachments";
import { ComposerPersistenceNotice } from "@/features/composer/ui/ComposerPersistenceNotice";
import { ComposerFileDropCue, useComposerFileDrop } from "@/features/composer/ui/ComposerFileDrop";
import { useComposerDeliveryModel } from "@/features/composer/public/selectedModel";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { useAgentInputAvailability } from "@/features/agent/public/input";
import { HeldSend, useSendReadiness } from "@/features/composer/ui/sendReadiness";
import { describeFailureCode } from "@/lib/rpcErrors";
import { useId, useMemo, useRef, type Ref } from "react";
import * as stylex from "@stylexjs/stylex";
import { SkeletonText } from "@flame/ui";
export function Composer({
  initial,
  footerRef,
}: {
  initial: boolean;
  footerRef?: Ref<HTMLDivElement>;
}) {
  const t = useT();
  const locale = useLocale();
  const composer = useComposer();
  const draftKey = composer.useDraftKey();
  const draftLoading = composer.useDraftLoading();
  const model = useComposerDeliveryModel();
  const acceptsImages = model?.acceptsInput("image") ?? false;
  const rejectingModel = model?.rejectsInput("image") ? model : undefined;
  const hasImages = composer.useHasImages();
  const warningId = useId();
  const { reason } = useAgentInputAvailability();
  // The conversation or the tray already shows what these wait for.
  const explained = reason === "run_waiting" || reason === "effect_unresolved";
  const imageWarning =
    rejectingModel && hasImages
      ? t("composer.attachImage.compatibility", { model: rejectingModel.label })
      : undefined;
  const warning = imageWarning ?? describeFailureCode(reason) ?? reason;
  const readiness = useSendReadiness(Boolean(warning));
  const inputRef = useRef<HTMLDivElement>(null);
  const before = composer.useAttachments("beforeEditor");
  const after = composer.useAttachments("afterEditor");
  const attachments = useMemo(() => [...before, ...after], [before, after]);
  const attachmentNames = useMemo(() => draftAttachmentNames(attachments, t), [attachments, t]);
  const onAddImages = composer.useAddImageFiles();
  const onAddPaste = composer.useAddPaste();
  const onRemove = composer.useRemoveAttachment();
  const onEditText = composer.useEditTextAttachment();
  const onMoveTextToEditor = composer.useMoveTextToEditor();
  const { messages } = useNotifications();
  const handleDrop = (files: File[], intake: ComposerImageIntake) => {
    if (files.length === 0) {
      messages.notify("warn", t("composer.drop.unreadable"), { source: "composer" });
      return;
    }
    const images: File[] = [];
    const otherFiles: File[] = [];
    for (const file of files) {
      (isImageFile(file) ? images : otherFiles).push(file);
    }
    if (acceptsImages && images.length > 0) intake.addFiles(images);
    if (otherFiles.length === 0 && acceptsImages) return;

    const list = new Intl.ListFormat(locale);
    const names = (items: File[]) => list.format(items.map((file) => file.name));
    const details: string[] = [];
    if (otherFiles.length > 0)
      details.push(t("composer.drop.unsupportedType", { files: names(otherFiles) }));
    if (images.length > 0) {
      details.push(
        t(acceptsImages ? "composer.drop.reading" : "composer.drop.unsupportedModel", {
          files: names(images),
        }),
      );
    }
    messages.notify("warn", t("composer.drop.skipped"), {
      description: details.join("\n"),
      source: "composer",
    });
  };
  const { ref: bindDrop, dragging: dropping } = useComposerFileDrop(acceptsImages, handleDrop);
  return (
    <AgentComposerSurface
      ref={bindDrop}
      data-slot="composer-root"
      data-surface-pending={draftLoading ? "" : undefined}
      className={stylex.props(composerStyles.surface).className}
    >
      <ComposerCapabilities
        value={{
          input: inputRef,
          offerStarters: initial && !draftLoading,
          readiness,
          waiting: reason === "run_waiting",
          acceptsImages,
          rejectsImages: Boolean(rejectingModel),
          warningId: warning ? warningId : undefined,
        }}
      >
        <HeldSend />
        {dropping && <ComposerFileDropCue acceptsImages={acceptsImages} />}
        <div
          {...stylex.props(
            composerStyles.editorInset,
            attachments.length > 0 && composerStyles.editorBelowTray,
          )}
          onMouseDown={(event) => {
            if (event.target !== event.currentTarget || event.button !== 0 || draftLoading) return;
            event.preventDefault();
            composer.focus();
          }}
        >
          <ComposerPersistenceNotice />
          <ComposerAttachments
            parts={attachments}
            attachmentNames={attachmentNames}
            composerInput={inputRef}
            onRemove={onRemove}
            onEditText={onEditText}
            onMoveTextToEditor={onMoveTextToEditor}
          />
          {draftLoading ? (
            <SkeletonText label={t("common.loading")} />
          ) : (
            <ComposerEditor
              key={draftKey}
              draftKey={draftKey}
              inputRef={inputRef}
              onAddImages={onAddImages}
              onAddPaste={onAddPaste}
              acceptsImages={acceptsImages}
            />
          )}
        </div>
        <div
          id={warningId}
          role="status"
          className={
            explained && !imageWarning ? "sr-only" : stylex.props(composerStyles.warning).className
          }
        >
          {warning}
        </div>
        <AgentComposerFooter
          ref={footerRef}
          controls={<Slot name="composer.toolbar.start" />}
          actions={<Slot name="composer.toolbar.end" />}
        />
      </ComposerCapabilities>
    </AgentComposerSurface>
  );
}
