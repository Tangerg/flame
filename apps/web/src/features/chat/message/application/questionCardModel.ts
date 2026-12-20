import type { Request } from "@flame/runtime-client/wire";
import { useMemo } from "react";
import {
  type BlockStatus,
  type ContentBlock,
  type QuestionItem,
} from "@/features/agent/public/contentBlock";
import { type TranscriptRow } from "@/features/agent/public/conversation";
import { useQuestionAnswer } from "@/features/agent/public/hitl";
import {
  questionDraftComplete,
  questionSettled,
  type QuestionAnswers,
  type QuestionDraft,
} from "@/features/agent/public/messagePresentation";
interface QuestionCardSettledView {
  settled: boolean;
  answers?: QuestionAnswers;
}

type QuestionBlock = Extract<ContentBlock, { kind: "question" }>;

export interface PendingQuestionRequest {
  block: QuestionBlock;
  request: Request;
  itemId: string;
}

export function pendingQuestionRequest(
  rows: readonly TranscriptRow[],
): PendingQuestionRequest | null {
  for (let rowIndex = rows.length - 1; rowIndex >= 0; rowIndex -= 1) {
    const { message, facts } = rows[rowIndex]!;
    for (let blockIndex = message.blocks.length - 1; blockIndex >= 0; blockIndex -= 1) {
      const block = message.blocks[blockIndex]!;
      if (block.kind !== "question" || block.answered || block.questions.length === 0) continue;
      const { itemId } = block;
      if (itemId === undefined) continue;
      const request = facts.awaiting.get(itemId);
      if (request?.kind === "question" || request?.kind === "planReview")
        return { block, request, itemId };
    }
  }
  return null;
}

export function questionCardSettledView({
  status,
  resumeRunId,
  answered,
  pending,
  answers,
}: {
  status: BlockStatus;
  resumeRunId?: string;
  answered?: boolean;
  pending: boolean;
  answers?: QuestionAnswers;
}): QuestionCardSettledView {
  if (pending) return { settled: false };
  if (!questionSettled({ status, resumeRunId, answered })) return { settled: false };
  return { settled: true, answers };
}

export function useQuestionCardActions({
  request,
  questions,
  draft,
}: {
  request?: Request;
  questions: readonly QuestionItem[];
  draft: QuestionDraft;
}) {
  const { submit, available, pending, canDecline, decline } = useQuestionAnswer(request);
  const complete = useMemo(() => questionDraftComplete(questions, draft), [questions, draft]);
  return { pending, complete, disabled: !available, submit, canDecline, decline };
}
