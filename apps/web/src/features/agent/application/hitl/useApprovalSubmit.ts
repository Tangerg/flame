import { useCallback, useEffect, useState } from "react";
import type { ApprovalPreview } from "@flame/runtime-client/wire";
import type { ApprovalDecision, ApprovalRequest } from "@/features/agent/domain/hitl";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useAnswer } from "./useAnswer";
import type { ApprovalActions } from "./approvalActions";

export interface ApprovalSubmitOptions {
  editedArgs?: Record<string, unknown>;
  rememberId?: string;
}

type PreviewState =
  | { status: "pending"; controller: AbortController; source: "edit" | "rule" }
  | { status: "ready"; review: ApprovalPreview }
  | { status: "failed"; error: unknown };

export function useApprovalSubmit(request: ApprovalRequest) {
  const { runtime, approvalActions } = useAgentDependencies();
  const { state, available, submit } = useAnswer(request);
  const [preview, setPreview] = useState<PreviewState>();
  const review = preview?.status === "ready" ? preview.review : undefined;
  const pending = preview?.status === "pending" ? preview : undefined;
  const condition = request.answer.condition?.token;
  useEffect(() => () => pending?.controller.abort(), [pending]);
  const send = useCallback(
    (decision: ApprovalDecision, options?: ApprovalSubmitOptions) => {
      if (
        !available ||
        pending ||
        review ||
        !condition ||
        !request.options.allowed.includes(decision)
      )
        return;
      const requestId = request.id;
      const { editedArgs, rememberId } = options ?? {};
      if (editedArgs === undefined && rememberId === undefined) {
        setPreview(undefined);
        submit({ requestId, decision });
        return;
      }
      const controller = new AbortController();
      setPreview({ status: "pending", controller, source: rememberId ? "rule" : "edit" });
      void runtime
        .previewAnswer(
          {
            sessionId: request.sessionId,
            historyId: request.historyId,
            requestId,
            condition,
            decision,
            ...(editedArgs !== undefined ? { arguments: editedArgs } : {}),
            ...(rememberId ? { rememberId } : {}),
          },
          controller.signal,
        )
        .then(
          (value) => {
            if (!controller.signal.aborted) setPreview({ status: "ready", review: value });
          },
          (error: unknown) => {
            if (!controller.signal.aborted) setPreview({ status: "failed", error });
          },
        );
    },
    [available, pending, review, condition, request, submit, runtime],
  );
  const confirm = () => {
    if (
      !available ||
      !review ||
      review.conflicts.length ||
      !request.options.allowed.includes(review.decision)
    )
      return;
    submit({ decision: review.decision, requestId: request.id, preview: review.preview });
  };
  const registerActions = useCallback(
    (actions: ApprovalActions) => approvalActions.register(request.id, actions),
    [approvalActions, request.id],
  );
  return {
    send,
    available: available && !pending,
    responseStaged: state !== "unsubmitted",
    registerActions,
    pending: pending?.source,
    failure: preview?.status === "failed" ? preview : undefined,
    review,
    confirm,
    back: () => {
      pending?.controller.abort();
      setPreview(undefined);
    },
  };
}
