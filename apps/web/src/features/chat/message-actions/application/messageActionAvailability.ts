import type { MessageHistory } from "@/features/agent/public/conversation";
import { selectOpeningUserMessage, type Message } from "@/features/agent/public/sessionView";
import { messageHasDraftContent } from "@/features/chat/message-actions/application/messageActionContent";
export function canRollbackMessage(
  message: Message,
  history: MessageHistory,
): message is Message & { runId: string } {
  return (
    !history.awaitingEffectCheck &&
    message.role === "user" &&
    message.runId !== null &&
    selectOpeningUserMessage(history.messages, message.runId)?.id === message.id
  );
}

/** Where a Run began, its message can be changed and sent again. */
export function canEditMessage(
  message: Message,
  history: MessageHistory,
): message is Message & { runId: string } {
  return canRollbackMessage(message, history) && messageHasDraftContent(message);
}

// A subagent works in a conversation of its own, which cannot be taken up from here.
function belongsTo(
  conversation: MessageHistory,
  message: Message,
): message is Message & { runId: string } {
  return (
    Boolean(message.runId) &&
    conversation.messages.some(({ id, runId }) => id === message.id && runId === message.runId)
  );
}

export function canForkMessage(
  message: Message,
  conversation: MessageHistory,
): message is Message & { runId: string } {
  return message.role === "user" && belongsTo(conversation, message);
}

export function canRegenerateMessage(
  message: Message,
  conversation: MessageHistory,
): message is Message & { runId: string } {
  return (
    !conversation.awaitingEffectCheck &&
    message.role === "assistant" &&
    belongsTo(conversation, message)
  );
}
