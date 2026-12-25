import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type AgentSessionView, type Message } from "@/features/agent/public/sessionView";
import {
  OPTIMISTIC_USER_MESSAGE_PREFIX,
  openingMessageId,
} from "@/features/agent/application/view/optimisticMessageIdentity";
import { sentBlocks } from "@/features/agent/application/view/sentBlocks";
import { type AgentOpeningCommand } from "@/features/agent/application/runtimeGateway";
import { ExactSequence } from "@/foundation/exactSequence";
const optimisticMessageIds = new ExactSequence();

/** A message sent again takes the row it had. */
export function createOptimisticUserMessage(input: DraftPart[], rowKey?: string): Message {
  const id = `${OPTIMISTIC_USER_MESSAGE_PREFIX}${optimisticMessageIds.issue()}`;
  const message = localUserMessage(id, input);
  return rowKey ? { ...message, localId: rowKey } : message;
}

export function localUserMessage(messageId: string, input: DraftPart[]): Message {
  return {
    id: messageId,
    localId: messageId,
    role: "user",
    runId: null,
    createdAt: new Date().toISOString(),
    blocks: sentBlocks(input),
  };
}

/** A message no one has answered for belongs to the conversation, whichever window it left. */
export function withUnansweredMessages(
  view: AgentSessionView,
  commands: readonly AgentOpeningCommand[],
): AgentSessionView {
  const missing = commands.flatMap((command) => {
    const id = openingMessageId(command.idempotencyKey);
    return command.operation !== "start" || view.messages.some((message) => message.id === id)
      ? []
      : [{ ...localUserMessage(id, command.input), createdAt: undefined }];
  });
  return missing.length ? { ...view, messages: [...view.messages, ...missing] } : view;
}
