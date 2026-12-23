import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type Message } from "@/features/agent/public/sessionView";
import { OPTIMISTIC_USER_MESSAGE_PREFIX } from "@/features/agent/application/view/optimisticMessageIdentity";
import { ExactSequence } from "@/foundation/exactSequence";
const optimisticMessageIds = new ExactSequence();

interface OptimisticUserMessage {
  localId: string;
  message: Message;
}

export function createOptimisticUserMessage(input: DraftPart[]): OptimisticUserMessage {
  const localId = `${OPTIMISTIC_USER_MESSAGE_PREFIX}${optimisticMessageIds.issue()}`;
  return { localId, message: localUserMessage(localId, input) };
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
