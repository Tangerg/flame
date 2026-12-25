import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type Message } from "@/features/agent/public/sessionView";
import { OPTIMISTIC_USER_MESSAGE_PREFIX } from "@/features/agent/application/view/optimisticMessageIdentity";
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
    blocks: input.map((part) => (part.kind === "text" ? { ...part, status: "complete" } : part)),
  };
}
