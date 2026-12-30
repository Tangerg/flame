import { useCallback, useEffect, useState } from "react";
import type { ApprovalPreview, RememberChoice } from "@flame/runtime-client/wire";
import type { ApprovalDecision, ApprovalRequest } from "@/features/agent/domain/hitl";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useAnswer } from "./useAnswer";
import type { ApprovalKeyActions } from "./approvalKeys";

export interface ApprovalSubmitOptions {
  editedArgs?: Record<string, unknown>;
  remember?: RememberChoice;
}

type Check =
  | { status: "pending"; controller: AbortController }
  | { status: "ready"; review: ApprovalPreview }
  | { status: "failed"; error: unknown };

/** An answer that reaches further than what the reader has seen is shown to them first. */
function reachesFurther(
  { conflicts, proposal: { risk } }: ApprovalPreview,
  { options }: ApprovalRequest,
  remember: RememberChoice | undefined,
): boolean {
  const known = options.proposal.risk.reasons;
  return (
    conflicts.length > 0 ||
    !!remember?.requiresExplicitConsent ||
    risk.level === "critical" ||
    risk.reasons.some((reason) => !known.includes(reason))
  );
}

export function useApprovalSubmit(request: ApprovalRequest) {
  const { runtime, approvalKeys } = useAgentDependencies();
  const { state, available, submit } = useAnswer(request);
  const [check, setCheck] = useState<Check>();
  const review = check?.status === "ready" ? check.review : undefined;
  const pending = check?.status === "pending" ? check.controller : undefined;
  const { condition } = request.answer;
  useEffect(() => () => pending?.abort(), [pending]);
  const send = useCallback(
    (decision: ApprovalDecision, { editedArgs, remember }: ApprovalSubmitOptions = {}) => {
      if (!available || pending || review || !condition) return;
      if (editedArgs === undefined && remember === undefined) {
        setCheck(undefined);
        submit({ decision });
        return;
      }
      const controller = new AbortController();
      setCheck({ status: "pending", controller });
      void runtime
        .previewAnswer(
          {
            sessionId: request.sessionId,
            historyId: request.historyId,
            requestId: request.id,
            condition,
            decision,
            ...(editedArgs !== undefined ? { arguments: editedArgs } : {}),
            ...(remember ? { rememberId: remember.id } : {}),
          },
          controller.signal,
        )
        .then(
          (checked) => {
            if (controller.signal.aborted) return;
            if (reachesFurther(checked, request, remember)) {
              setCheck({ status: "ready", review: checked });
            } else {
              setCheck(undefined);
              submit({ decision: checked.decision, preview: checked.preview });
            }
          },
          (error: unknown) => {
            if (!controller.signal.aborted) setCheck({ status: "failed", error });
          },
        );
    },
    [available, pending, review, condition, request, submit, runtime],
  );
  const confirm = () => {
    if (!available || !review || review.conflicts.length) return;
    submit({ decision: review.decision, preview: review.preview });
  };
  const registerKeys = useCallback(
    (actions: ApprovalKeyActions) => approvalKeys.register(request.id, actions),
    [approvalKeys, request.id],
  );
  return {
    send,
    available,
    isAnswered: state !== "unsubmitted",
    isChecking: !!pending,
    failure: check?.status === "failed" ? check : undefined,
    review,
    confirm,
    /** Leaves the review, or an answer that is still being checked. */
    back: () => {
      pending?.abort();
      setCheck(undefined);
    },
    registerKeys,
    pressKey: useCallback(
      (key: keyof ApprovalKeyActions) => approvalKeys.press(key),
      [approvalKeys],
    ),
  };
}
