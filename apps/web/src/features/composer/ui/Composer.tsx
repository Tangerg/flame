import { useComposer } from "@/features/composer/public/composer";
import { ComposerEditor } from "./ComposerEditor";
import type { DraftEditorHandle } from "./DraftEditor";
import { useNotifications } from "@/features/notifications/public/notifier";
import { iconGlyph } from "@/ui/icons/index";
import { useLocale, useT } from "@/lib/i18n/index";
import { useStartupHold } from "@/lib/startup";
import { isImageFile } from "@/features/composer/adapters/imageFiles";
import { Slot } from "@/extensions/host/Slot";
import { ComposerAttachments } from "./ComposerAttachments";
import { ComposerPersistenceNotice } from "./ComposerPersistenceNotice";
import { useComposerDeliveryModel } from "@/features/composer/public/selectedModel";
import { ComposerCapabilities } from "./composerCapabilities";
import { useWordsUse } from "@/features/agent/public/hitl";
import { useAgentInputAvailability } from "@/features/agent/public/input";
import { HeldSend, useSendReadiness } from "./sendReadiness";
import { describeFailureCode } from "@/lib/rpcErrors";
import { useId, useMemo, useRef, type Ref } from "react";
import { DraftBox, useFileDrop } from "@flame/ui";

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
  useStartupHold(draftLoading);
  const model = useComposerDeliveryModel();
  const acceptsImages = model?.acceptsInput("image") ?? false;
  const rejectingModel = model?.rejectsInput("image") ? model : undefined;
  const hasImages = composer.useHasImages();
  const warningId = useId();
  const { reason } = useAgentInputAvailability();
  const waiting = reason === "run_waiting";
  const wordsUse = useWordsUse();
  // The tray already shows what this waits for.
  const explained = reason === "effect_unresolved";
  const imageWarning =
    rejectingModel && hasImages
      ? t("composer.attachImage.compatibility", { model: rejectingModel.label })
      : undefined;
  const warning =
    imageWarning ?? (waiting ? undefined : (describeFailureCode(t, reason) ?? reason));
  const readiness = useSendReadiness(Boolean(warning));
  const inputRef = useRef<HTMLDivElement>(null);
  const editor = useRef<DraftEditorHandle>(null);
  const before = composer.useAttachments("beforeEditor");
  const after = composer.useAttachments("afterEditor");
  const attachments = useMemo(() => [...before, ...after], [before, after]);
  const onAddImages = composer.useAddImageFiles();
  const onRemove = composer.useRemoveAttachment();
  const { messages } = useNotifications();
  const intake = composer.useImageIntake();
  const handleDrop = (files: File[]) => {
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
    if (otherFiles.length > 0) {
      details.push(t("composer.drop.unsupportedType", { files: names(otherFiles) }));
    }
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
  const fileDrop = useFileDrop({
    owner: intake,
    onFiles: handleDrop,
    label: t(acceptsImages ? "composer.drop.files" : "composer.attachImage.unsupported"),
    icon: iconGlyph(acceptsImages ? "image" : "alert"),
    refused: !acceptsImages,
  });
  return (
    <ComposerCapabilities
      value={{
        input: inputRef,
        offerStarters: initial && !draftLoading,
        readiness,
        waiting,
        wordsUse,
        acceptsImages,
        rejectsImages: Boolean(rejectingModel),
        warningId: warning ? warningId : undefined,
      }}
    >
      <HeldSend />
      <DraftBox
        {...fileDrop}
        footerRef={footerRef}
        onFocusEditor={() => composer.focus()}
        loadingLabel={draftLoading ? t("common.loading") : undefined}
        before={
          <>
            <ComposerPersistenceNotice />
            <ComposerAttachments
              parts={attachments}
              composerInput={inputRef}
              onRemove={onRemove}
              editor={editor}
            />
          </>
        }
        status={{ id: warningId, message: warning, visuallyHidden: explained && !imageWarning }}
        controls={<Slot name="composer.toolbar.start" />}
        actions={<Slot name="composer.toolbar.end" />}
      >
        <ComposerEditor
          key={draftKey}
          ref={editor}
          draftKey={draftKey}
          inputRef={inputRef}
          onAddImages={onAddImages}
          acceptsImages={acceptsImages}
        />
      </DraftBox>
    </ComposerCapabilities>
  );
}
