import { type ContentBlock } from "@flame/runtime-client";
import { type Message } from "@/features/agent/public/sessionView";
import { OPTIMISTIC_USER_MESSAGE_PREFIX } from "@/features/agent/application/view/optimisticMessageIdentity";
import { messageContentBlocks } from "@/features/agent/application/fold/projections";
import { ExactSequence } from "@/foundation/exactSequence";
const optimisticMessageIds = new ExactSequence();

interface OptimisticUserMessage {
  localId: string;
  message: Message;
}

export function createOptimisticUserMessage(content: ContentBlock[]): OptimisticUserMessage {
  const localId = `${OPTIMISTIC_USER_MESSAGE_PREFIX}${optimisticMessageIds.issue()}`;
  return {
    localId,
    message: {
      id: localId,
      role: "user",
      runId: null,
      createdAt: new Date().toISOString(),
      blocks: messageContentBlocks(content),
    },
  };
}

export function localUserMessage(messageId: string, content: ContentBlock[]): Message {
  return {
    id: messageId,
    role: "user",
    runId: null,
    createdAt: new Date().toISOString(),
    blocks: messageContentBlocks(content),
  };
}
