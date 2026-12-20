import { useCallback, useEffect, useState } from "react";
import type { ApprovalPreview } from "@flame/runtime-client/wire";
import type { ApprovalDecision, ApprovalRequest } from "@/features/agent/domain/hitl";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useAnswer } from "./useAnswer";
import type { ApprovalActions } from "./approvalActions";
import { describeRpcError } from "@/lib/rpcErrors";
import { useT } from "@/lib/i18n/index";

export interface ApprovalSubmitOptions {
  editedArgs?: Record<string, unknown>;
  rememberId?: string;
}

export function useApprovalSubmit(request: ApprovalRequest) {
  const { runtime, approvalActions, notifications } = useAgentDependencies();
  const t = useT();
  const { state, available, submit } = useAnswer(request);
  const [review, setReview] = useState<ApprovalPreview>();
  const [pending, setPending] = useState<AbortController>();
  const condition = request.answer.condition?.token;
  useEffect(() => () => pending?.abort(), [pending]);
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
        submit({ requestId, decision });
        return;
      }
      const controller = new AbortController();
      setPending(controller);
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
            if (!controller.signal.aborted) setReview(value);
          },
          (error: unknown) => {
            if (!controller.signal.aborted)
              notifications.notify(
                "error",
                describeRpcError(error) ?? t("agent.synchronizationIncomplete"),
                { source: "session" },
              );
          },
        )
        .finally(() => {
          if (!controller.signal.aborted) setPending(undefined);
        });
    },
    [available, pending, review, condition, request, submit, runtime, notifications, t],
  );
  const confirm = () => {
    if (
      !available ||
      !review ||
      review.conflicts.length ||
      !request.options.allowed.includes(review.decision)
    )
      return;
    if (submit({ decision: review.decision, requestId: request.id, preview: review.preview }))
      setReview(undefined);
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
    pending: !!pending,
    review,
    confirm,
    back: () => setReview(undefined),
  };
}
