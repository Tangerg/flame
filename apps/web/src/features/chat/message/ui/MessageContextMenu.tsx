import { useNotifications } from "@/features/notifications/public/notifier";
import { useAgent } from "@/features/agent/public/agent";
import { useComposer } from "@/features/composer/public/composer";
import type { TextSelectionInvocation } from "@flame/component-sdk";
import { SelectionItems } from "@/features/composer/public/SelectionItems";
import { captureTextSelection } from "@/features/composer/public/textSelection";
import { useRuntime } from "@/features/connection/public/runtime";
import type { Message } from "@/features/agent/public/sessionView";
import { type ReactElement, type ReactNode, useState } from "react";
import { iconGlyph } from "@/ui/icons/index";
import { useCopy, ContextMenu, MenuActions } from "@flame/ui";
import {
  forkFromMessage,
  regenerateMessage,
  restoreCheckpoint,
} from "@/features/chat/message-actions/public/messageActions";
import { useMessageContext } from "@/features/chat/public/messageContext";
import { messageCopyText } from "@/features/chat/message-actions/public/copyPayloads";
import { messageContextMenuModel } from "@/features/chat/message-actions/public/contextMenu";
import { useT } from "@/lib/i18n/index";
import { runtimeCapability } from "@/features/connection/public/capabilities";
import {
  useActiveMessageHistory,
  useHasPrecedingRootRun,
} from "@/features/agent/public/conversation";
interface Props {
  msg: Message;
  label: string;
  disabled: boolean;
  children: ReactNode;
}

export function MessageContextMenu({ msg, label, disabled, children }: Props) {
  const composerAccess = useComposer();
  const runtimeAccess = useRuntime();

  const [selection, setSelection] = useState<TextSelectionInvocation | null>(null);
  const copyText = disabled ? "" : messageCopyText(msg);
  const canRestoreFilesBeforeRun =
    useHasPrecedingRootRun(msg.runId) && runtimeCapability(runtimeAccess, "checkpoints");
  const conversation = useActiveMessageHistory();
  const menu = messageContextMenuModel({ msg, copyText, canRestoreFilesBeforeRun, conversation });

  return (
    <ContextMenu
      disabled={disabled || !(menu.copy || menu.user.visible || menu.assistant.visible)}
      onOpenChange={(open, { event }) => {
        if (!open) return;
        const target = event.target;
        setSelection(
          target instanceof Node
            ? (captureTextSelection(composerAccess.captureAddReference, target)?.invocation ?? null)
            : null,
        );
      }}
      onOpenChangeComplete={(open) => {
        if (!open) setSelection(null);
      }}
    >
      <ContextMenu.Trigger render={children as ReactElement} />
      <ContextMenu.Popover aria-label={label}>
        <ContextMenu.Menu>
          {selection && (
            <>
              <SelectionItems selection={selection} />
              <ContextMenu.Separator />
            </>
          )}
          <MessageMenuActions msg={msg} menu={menu} copyText={copyText} />
        </ContextMenu.Menu>
      </ContextMenu.Popover>
    </ContextMenu>
  );
}

function MessageMenuActions({
  msg,
  menu: { copy: canCopy, user, assistant },
  copyText,
}: {
  msg: Message;
  menu: ReturnType<typeof messageContextMenuModel>;
  copyText: string;
}) {
  const t = useT();
  const { edit } = useMessageContext();
  const { messages } = useNotifications();
  const agentAccess = useAgent();
  const composerAccess = useComposer();
  const copy = useCopy(copyText, t("msgActions.copy"));
  return (
    <MenuActions
      items={[
        canCopy && {
          id: "copy",
          icon: iconGlyph("copy"),
          label: t("msgActions.copy"),
          onClick: () => void copy(),
        },
        user.visible &&
          user.edit && {
            id: "edit",
            icon: iconGlyph("edit"),
            label: t("msgActions.edit"),
            onAfterClose: edit,
          },
        user.restore && {
          id: "restore",
          icon: iconGlyph("history"),
          label: t("msgActions.restore"),
          items: [
            {
              id: "history",
              icon: iconGlyph("message-clock"),
              label: t("msgActions.restoreConversation"),
              onClick: () =>
                restoreCheckpoint(messages, agentAccess, composerAccess, msg, "history"),
            },
            user.restoreFiles && {
              id: "files",
              icon: iconGlyph("folder-clock"),
              label: t("msgActions.restoreFiles"),
              onClick: () => restoreCheckpoint(messages, agentAccess, composerAccess, msg, "files"),
            },
            user.restoreBoth && {
              id: "both",
              icon: iconGlyph("history"),
              label: t("msgActions.restoreBoth"),
              onClick: () =>
                restoreCheckpoint(messages, agentAccess, composerAccess, msg, "historyAndFiles"),
            },
          ],
        },
        user.fork && {
          id: "fork",
          icon: iconGlyph("fork"),
          label: t("msgActions.fork"),
          onClick: () => forkFromMessage(agentAccess, msg),
        },
        assistant.regenerate && {
          id: "regenerate",
          icon: iconGlyph("rerun"),
          label: t("msgActions.regenerate"),
          onClick: () => regenerateMessage(messages, agentAccess, composerAccess, msg),
        },
        assistant.regenerateRestore && {
          id: "regenerateRestore",
          icon: iconGlyph("folder-clock"),
          label: t("msgActions.regenerateRestore"),
          onClick: () =>
            regenerateMessage(messages, agentAccess, composerAccess, msg, {
              restoreFiles: true,
            }),
        },
      ]}
    />
  );
}
