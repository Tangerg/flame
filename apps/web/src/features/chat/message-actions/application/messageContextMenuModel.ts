import type { MessageHistory } from "@/features/agent/public/conversation";
import { type Message } from "@/features/agent/public/sessionView";
import {
  canEditMessage,
  canForkMessage,
  canRegenerateMessage,
  canRollbackMessage,
} from "@/features/chat/message-actions/application/messageActionAvailability";
interface MessageContextMenuModel {
  copy: boolean;
  user: {
    visible: boolean;
    edit: boolean;
    restore: boolean;
    restoreFiles: boolean;
    restoreBoth: boolean;
    fork: boolean;
  };
  assistant: {
    visible: boolean;
    regenerate: boolean;
    regenerateRestore: boolean;
  };
}

export function messageContextMenuModel({
  msg,
  copyText,
  canRestoreFilesBeforeRun,
  conversation,
}: {
  msg: Message;
  copyText: string;
  canRestoreFilesBeforeRun: boolean;
  conversation: MessageHistory;
}): MessageContextMenuModel {
  const canEdit = canEditMessage(msg, conversation);
  const canRollback = canRollbackMessage(msg, conversation);
  const canFork = canForkMessage(msg, conversation);
  const canRegenerate = canRegenerateMessage(msg, conversation);

  return {
    copy: copyText.length > 0,
    user: {
      visible: canRollback || canFork,
      edit: canEdit,
      restore: canRollback,
      restoreFiles: canRollback && canRestoreFilesBeforeRun,
      restoreBoth: canRollback && canRestoreFilesBeforeRun,
      fork: canFork,
    },
    assistant: {
      visible: canRegenerate,
      regenerate: canRegenerate,
      regenerateRestore: canRegenerate && canRestoreFilesBeforeRun,
    },
  };
}
