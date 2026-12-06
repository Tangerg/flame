import { useComposer } from "@/features/composer/public/composer";
import { ComposerEditor } from "./ComposerEditor";
import { useNotifications } from "@/features/notifications/public/notifier";
import { AgentComposerFooter, AgentComposerSurface } from "@/ui/agent/index";
import { SkeletonText } from "@/ui/index";
import { composerStyles } from "@/features/composer/ui/composerStyles";
import { useT } from "@/lib/i18n/index";
import { Slot } from "@/extensions/host/Slot";
import { ComposerAttachments, draftAttachmentNames } from "@/features/composer/ui/ComposerAttachments";
import { ComposerPersistenceNotice } from "@/features/composer/ui/ComposerPersistenceNotice";
import { ComposerFileDropCue, useComposerFileDrop } from "@/features/composer/ui/ComposerFileDrop";
import { useCallback, useMemo, useRef, type ReactNode, type Ref } from "react";
import * as stylex from "@stylexjs/stylex";
export function Composer({
  acceptsImages,
  contextControl,
  footerRef,
}: {
  acceptsImages: boolean;
  contextControl?: ReactNode;
  footerRef?: Ref<HTMLDivElement>;
}) {
  const t = useT();
  const surfaceRef = useRef<HTMLDivElement>(null);
  const composer = useComposer();
  const draftKey = composer.useDraftKey();
  const draftLoading = composer.useDraftLoading();
  const inputRef = useRef<HTMLDivElement>(null);
  const before = composer.useAttachments("beforeEditor");
  const after = composer.useAttachments("afterEditor");
  const attachmentNames = useMemo(
    () => draftAttachmentNames([...before, ...after], t),
    [before, after, t],
  );
  const onAddImages = composer.useAddImageFiles();
  const onAddPaste = composer.useAddPaste();
  const attachmentActions = {
    attachmentNames,
    composerInput: inputRef,
    onRemove: composer.useRemoveAttachment(),
    onEditText: composer.useEditTextAttachment(),
    onMoveTextToEditor: composer.useMoveTextToEditor(),
  };
  const { messages } = useNotifications();
  const handleDrop = (
    files: File[],
    intake: import("@/features/composer/application/state").ComposerImageIntake,
  ) => {
    if (!acceptsImages) {
      messages.notify("error", t("composer.attachImage.unsupported"));
      return;
    }
    intake.addFiles(files);
  };
  const { ref: bindDrop, dragging: dropping } = useComposerFileDrop(acceptsImages, handleDrop);
  const bindSurface = useCallback(
    (node: HTMLDivElement | null) => {
      surfaceRef.current = node;
      bindDrop(node);
    },
    [bindDrop],
  );
  return (
    <AgentComposerSurface
      ref={bindSurface}
      data-slot="composer-root"
      data-dropping={dropping ? "" : undefined}
      className={stylex.props(composerStyles.surface).className}
    >
      {dropping && <ComposerFileDropCue acceptsImages={acceptsImages} />}
      <div {...stylex.props(composerStyles.editorInset)}>
        <ComposerPersistenceNotice />
        {contextControl}
        <ComposerAttachments parts={before} {...attachmentActions} />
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
        <ComposerAttachments parts={after} {...attachmentActions} />
      </div>
      <AgentComposerFooter
        ref={footerRef}
        controls={<Slot name="composer.toolbar.start" />}
        actions={<Slot name="composer.toolbar.end" />}
      />
    </AgentComposerSurface>
  );
}
