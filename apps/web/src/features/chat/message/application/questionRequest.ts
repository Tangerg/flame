import type { Request } from "@flame/runtime-client/wire";
import type { ContentBlock } from "@/features/agent/public/contentBlock";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import { useAnswer } from "@/features/agent/public/hitl";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";

export interface PendingQuestionRequest {
  block: Extract<ContentBlock, { kind: "question" }>;
  request: Request;
}

/** The latest question or plan of a conversation that waits for its answer. */
export function pendingQuestionRequest(
  rows: readonly TranscriptRow[],
): PendingQuestionRequest | null {
  for (const { message, facts } of rows.toReversed()) {
    for (const block of message.blocks.toReversed()) {
      if (block.kind !== "question") continue;
      const request = facts.awaiting.get(block.itemId);
      if (request?.kind === "question" || request?.kind === "planReview") return { block, request };
    }
  }
  return null;
}

/** Its controls keep the focus while an answer is on its way, and lose it without a Runtime. */
export function useRequestAnswer(request: Request | undefined) {
  const { state, available, submit } = useAnswer(request);
  const disabled = !useRuntimeCommandsAvailable();
  return { pending: state === "pending", disabled, readOnly: !available, submit };
}
