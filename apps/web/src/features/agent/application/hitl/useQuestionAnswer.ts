import type { Request } from "@flame/runtime-client/wire";
import {
  questionAnswer,
  type QuestionDraft,
} from "@/features/agent/presentation/questionPresentation";
import { useAnswer } from "./useAnswer";

export function useQuestionAnswer(request?: Request) {
  const { state, available, submit } = useAnswer(request);
  return {
    available,
    pending: state === "pending",
    canDecline: request?.kind === "question" && request.options.canDecline,
    decline: () =>
      request?.kind === "question" &&
      request.options.canDecline &&
      submit({ requestId: request.id, decision: "decline" }),
    submit: (draft: QuestionDraft) => {
      if (!request) return;
      const answer = questionAnswer(request, draft);
      if (answer) submit(answer);
    },
  };
}
