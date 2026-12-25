import { useNotifications } from "@/features/notifications/public/notifier";
import { useAgent } from "@/features/agent/public/agent";
import { useComposer } from "@/features/composer/public/composer";
import type { TextSelectionInvocation } from "@flame/component-sdk";
import { SelectionItems } from "@/features/composer/public/SelectionItems";
import { captureTextSelection } from "@/features/composer/public/textSelection";
import { useRuntime } from "@/features/connection/public/runtime";
import { type Message } from "@/features/agent/public/sessionView";
import { type ReactElement, type ReactNode, useRef, useState } from "react";
import { Icon } from "@/ui/index";
import { useCopy, ContextMenu, Separator, Label } from "@flame/ui";
import {
  editAndRerunMessage,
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
  useActiveConversationMessages,
  useHasPrecedingRootRun,
} from "@/features/agent/public/conversation";
interface Props {
  msg: Message;
  label: string;
  disabled: boolean;
  children: ReactNode;
}

type MenuModel = ReturnType<typeof messageContextMenuModel>;

function RestoreSubmenu({ msg, options }: { msg: Message; options: MenuModel["user"] }) {
  const t = useT();
  const { messages } = useNotifications();
  const agentAccess = useAgent();
  const composerAccess = useComposer();
  return (
    <ContextMenu.SubmenuTrigger>
      <ContextMenu.Item>
        <Icon name="history" />
        <Label>{t("msgActions.restore")}</Label>
        <ContextMenu.SubmenuIndicator />
      </ContextMenu.Item>
      <ContextMenu.Popover placement="right top">
        <ContextMenu.Menu>
          <ContextMenu.Item
            onClick={() => restoreCheckpoint(messages, agentAccess, composerAccess, msg, "history")}
          >
            <Icon name="message-clock" />
            <Label>{t("msgActions.restoreConversation")}</Label>
          </ContextMenu.Item>
          {options.restoreFiles && (
            <ContextMenu.Item
              onClick={() => restoreCheckpoint(messages, agentAccess, composerAccess, msg, "files")}
            >
              <Icon name="folder-clock" />
              <Label>{t("msgActions.restoreFiles")}</Label>
            </ContextMenu.Item>
          )}
          {options.restoreBoth && (
            <ContextMenu.Item
              onClick={() =>
                restoreCheckpoint(messages, agentAccess, composerAccess, msg, "historyAndFiles")
              }
            >
              <Icon name="history" />
              <Label>{t("msgActions.restoreBoth")}</Label>
            </ContextMenu.Item>
          )}
        </ContextMenu.Menu>
      </ContextMenu.Popover>
    </ContextMenu.SubmenuTrigger>
  );
}

function AssistantItems({ msg, options }: { msg: Message; options: MenuModel["assistant"] }) {
  const t = useT();
  const { messages } = useNotifications();
  const agentAccess = useAgent();
  const composerAccess = useComposer();
  return (
    <>
      {options.regenerate && (
        <ContextMenu.Item
          onClick={() => regenerateMessage(messages, agentAccess, composerAccess, msg)}
        >
          <Icon name="rerun" />
          <Label>{t("msgActions.regenerate")}</Label>
        </ContextMenu.Item>
      )}
      {options.regenerateRestore && (
        <ContextMenu.Item
          onClick={() =>
            regenerateMessage(messages, agentAccess, composerAccess, msg, { restoreFiles: true })
          }
        >
          <Icon name="folder-clock" />
          <Label>{t("msgActions.regenerateRestore")}</Label>
        </ContextMenu.Item>
      )}
    </>
  );
}

export function MessageContextMenu({ msg, label, disabled, children }: Props) {
  const { messages } = useNotifications();
  const agentAccess = useAgent();
  const composerAccess = useComposer();
  const runtimeAccess = useRuntime();
  const { editInComposer, confirmHistoryEdit } = useMessageContext();

  const t = useT();
  const [selection, setSelection] = useState<TextSelectionInvocation | null>(null);
  const copyText = disabled ? "" : messageCopyText(msg);
  const copy = useCopy(copyText, t("msgActions.copy"));
  const canRestoreFilesBeforeRun =
    useHasPrecedingRootRun(msg.runId) && runtimeCapability(runtimeAccess, "checkpoints");
  const conversation = useActiveConversationMessages();
  const menu = messageContextMenuModel({ msg, copyText, canRestoreFilesBeforeRun, conversation });

  return (
    <ContextMenu
      disabled={disabled}
      onOpenChange={(open, { event }) => {
        if (!open) return;
        const target = event.target;
        setSelection(
          target instanceof Node
            ? captureTextSelection(composerAccess.captureAddReference, target)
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
              <Separator />
            </>
          )}
          {menu.copy && (
            <ContextMenu.Item onClick={() => void copy()}>
              <Icon name="copy" />
              <Label>{t("msgActions.copy")}</Label>
            </ContextMenu.Item>
          )}
          {menu.user.visible && (
            <>
              {menu.user.editInComposer && (
                <ContextMenu.Item onAfterClose={editInComposer}>
                  <Icon name="edit" />
                  <Label>{t("msgActions.editInComposer")}</Label>
                </ContextMenu.Item>
              )}
              {menu.user.editRerun && (
                <ContextMenu.Item
                  onAfterClose={() =>
                    editAndRerunMessage(
                      messages,
                      agentAccess,
                      composerAccess,
                      msg,
                      "history",
                      confirmHistoryEdit,
                    )
                  }
                >
                  <Icon name="rerun" />
                  <Label>{t("msgActions.editRerun")}</Label>
                </ContextMenu.Item>
              )}
              {menu.user.editRerunRestore && (
                <ContextMenu.Item
                  onAfterClose={() =>
                    editAndRerunMessage(
                      messages,
                      agentAccess,
                      composerAccess,
                      msg,
                      "historyAndFiles",
                      confirmHistoryEdit,
                    )
                  }
                >
                  <Icon name="folder-clock" />
                  <Label>{t("msgActions.editRerunRestore")}</Label>
                </ContextMenu.Item>
              )}
              {menu.user.restore && <RestoreSubmenu msg={msg} options={menu.user} />}
              {menu.user.fork && (
                <ContextMenu.Item onClick={() => forkFromMessage(agentAccess, msg)}>
                  <Icon name="fork" />
                  <Label>{t("msgActions.fork")}</Label>
                </ContextMenu.Item>
              )}
            </>
          )}
          {menu.assistant.visible && <AssistantItems msg={msg} options={menu.assistant} />}
        </ContextMenu.Menu>
      </ContextMenu.Popover>
    </ContextMenu>
  );
}
