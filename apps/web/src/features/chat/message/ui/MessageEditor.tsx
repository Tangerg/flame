import * as stylex from "@stylexjs/stylex";
import { useCallback, useId, useMemo, useRef, useState } from "react";
import { Button, Checkbox, isHanText, isImeKey, vocab } from "@flame/ui";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useAgent } from "@/features/agent/public/agent";
import {
  useActiveConversationMessages,
  useHasPrecedingRootRun,
} from "@/features/agent/public/conversation";
import { useResendAvailable } from "@/features/agent/public/input";
import { type Message } from "@/features/agent/public/sessionView";
import { resendEditedMessage } from "@/features/chat/message-actions/public/messageActions";
import { useComposer } from "@/features/composer/public/composer";
import {
  ComposerAttachments,
  draftAttachmentNames,
  DraftEditor,
  type DraftEditorHandle,
  type MessageDraft,
} from "@/features/composer/public/draftEditor";
import { useSelectedModelSelection } from "@/features/composer/public/selectedModel";
import { runtimeCapability } from "@/features/connection/public/capabilities";
import { useRuntime } from "@/features/connection/public/runtime";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useT } from "@/lib/i18n/index";
import { KEEPS_LINES } from "@/ui/atoms/use-step-resize";

const styles = stylex.create({
  form: {
    "--composer-editor-start": space.s4,
    "--composer-editor-end": space.s4,
    "--composer-editor-min-height": "1lh",
    "--composer-editor-max-height": "min(20lh, 50dvh)",
    "--draft-travel": "0px",
    display: "flex",
    flexDirection: "column",
    lineHeight: "var(--leading-prose)",
  },
  warning: { marginBlockStart: space.s2 },
  footer: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "flex-end",
    gap: space.s2,
    marginBlockStart: space.s2,
    // Its buttons sit as close to the corner as those of the Composer.
    marginBlockEnd: `calc(${space.s2} - ${space.s2_5})`,
    marginInlineEnd: `calc(${space.s2} - ${space.s4})`,
  },
  files: { marginInlineEnd: "auto" },
});

const newId = () => crypto.randomUUID();

/** Whether anything was done since a message that may have changed files. */
function useWorkSince({ id }: Message): boolean {
  const conversation = useActiveConversationMessages();
  return useMemo(() => {
    const since = conversation.slice(conversation.findIndex((message) => message.id === id) + 1);
    return since.some(({ blocks }) => blocks.some(({ kind }) => kind === "tool"));
  }, [conversation, id]);
}

/** A sent message opened for changes, in its own place. */
export function MessageEditor({
  message,
  edit: messageDraft,
  startsSelected,
  onCancel,
}: {
  message: Message;
  edit: MessageDraft;
  startsSelected: () => boolean;
  onCancel(): void;
}) {
  const t = useT();
  const agent = useAgent();
  const composer = useComposer();
  const { messageDrafts } = composer;
  const { messages } = useNotifications();
  const { id } = message;
  const { draft, restoresFiles } = messageDraft;
  const input = useRef<HTMLDivElement>(null);
  const editor = useRef<DraftEditorHandle>(null);
  const warningId = useId();
  const [han] = useState(() => isHanText(draft.value));
  const attachments = useMemo(() => [...draft.beforeEditor, ...draft.afterEditor], [draft]);
  const attachmentNames = useMemo(() => draftAttachmentNames(attachments, t), [attachments, t]);
  const checkpoints = runtimeCapability(useRuntime(), "checkpoints");
  const canRestoreFiles =
    useHasPrecedingRootRun(message.runId) && useWorkSince(message) && checkpoints;
  const model = useSelectedModelSelection()?.model;
  const acceptsImages = model?.acceptsInput("image") ?? false;
  const refusing = draft.hasImages && model?.rejectsInput("image") ? model : undefined;
  const available = useResendAvailable();
  const reachable = useRuntimeCommandsAvailable();
  const ready =
    available && reachable && draft.hasInput && draft.attachmentsReady && refusing === undefined;

  const send = () => {
    if (ready) void resendEditedMessage(messages, agent, composer, message, messageDraft);
  };
  const onAddImages = useCallback(
    (files: File[]) => messageDrafts.addImageFiles(id, files),
    [messageDrafts, id],
  );
  const onAddPaste = useCallback(
    (text: string) => void messageDrafts.change(id, (draft) => draft.appendText(text, newId())),
    [messageDrafts, id],
  );

  return (
    <form
      aria-label={t("msgActions.edit")}
      data-slot="message-form"
      data-han={han ? "" : undefined}
      onSubmit={(event) => {
        event.preventDefault();
        send();
      }}
      onKeyDown={(event) => {
        if (event.key !== "Escape" || event.defaultPrevented || isImeKey(event.nativeEvent)) return;
        event.preventDefault();
        event.stopPropagation();
        onCancel();
      }}
      {...stylex.props(styles.form)}
    >
      <div {...KEEPS_LINES}>
        <ComposerAttachments
          parts={attachments}
          attachmentNames={attachmentNames}
          composerInput={input}
          onRemove={(part) =>
            void messageDrafts.change(id, (draft) => draft.removeAttachment(part))
          }
          onEditText={(part, text) =>
            messageDrafts.change(id, (draft) => draft.editText(part, text, newId))?.attachment(part)
              ?.kind === "text"
          }
          onMoveTextToEditor={(part, text) => {
            const moved = messageDrafts.change(id, (draft) => draft.moveTextToEditor(part, text));
            if (moved) editor.current?.restore(moved.content);
          }}
        />
        <DraftEditor
          ref={editor}
          initialContent={() => draft.content}
          startsSelected={startsSelected}
          inputRef={input}
          label={t("msgActions.edit")}
          placeholder={t("composer.placeholder")}
          describedBy={refusing && warningId}
          onChange={(content) =>
            void messageDrafts.change(id, (draft) => draft.withContent(content))
          }
          onKey={(key, event) => {
            if (key !== "Enter" && key !== "Mod+Enter") return false;
            if (!event.repeat) send();
            return true;
          }}
          onAddImages={onAddImages}
          onAddPaste={onAddPaste}
          acceptsImages={acceptsImages}
        />
      </div>
      <div role="status" id={warningId}>
        {refusing && (
          <p {...stylex.props(styles.warning, typeStep.uiSm, vocab.muted)}>
            {t("composer.attachImage.compatibility", { model: refusing.label })}
          </p>
        )}
      </div>
      <div {...stylex.props(styles.footer)}>
        {canRestoreFiles && (
          <Checkbox
            checked={restoresFiles}
            onCheckedChange={(checked) => messageDrafts.setRestoresFiles(id, checked)}
            className={stylex.props(styles.files, typeStep.uiSm).className}
          >
            {t("msgActions.editRestoreFiles")}
          </Checkbox>
        )}
        <Button variant="ghost" size="sm" onClick={onCancel}>
          {t("common.cancel")}
        </Button>
        <Button type="submit" variant="primary" size="sm" disabled={!ready}>
          {t("composer.action.send")}
        </Button>
      </div>
    </form>
  );
}
