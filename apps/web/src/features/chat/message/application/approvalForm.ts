import { useEffect } from "react";
import type { RememberChoice } from "@flame/runtime-client/wire";
import { useApprovalSubmit, type ApprovalRequest } from "@/features/agent/public/hitl";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useApprovalArgsEditor } from "./approvalArgsEditor";

export function useApprovalForm(request: ApprovalRequest) {
  const isReachable = useRuntimeCommandsAvailable();
  const answer = useApprovalSubmit(request);
  const { send, available, isAnswered, isChecking, review, back, failure } = answer;
  const { registerKeys, pressKey } = answer;
  const editor = useApprovalArgsEditor(request.options, failure && back);
  const step = review ? "review" : editor.draft ? "edit" : "read";
  const isHeld = !isReachable || !available || isChecking;
  const isCritical = (review?.proposal ?? request.options.proposal).risk.level === "critical";

  function allow(remember?: RememberChoice) {
    if (isHeld || editor.invalid) return;
    const editedArgs = editor.commit();
    if (editedArgs !== null) send("allow", { editedArgs, remember });
  }
  function deny() {
    if (!isHeld) send("deny");
  }
  const canLeave = !isAnswered && (step !== "read" || isChecking || !isHeld);
  /** Goes one step back, and denies when there is none. */
  function leave() {
    if (!canLeave) return;
    if (review || isChecking) {
      back();
    } else if (editor.draft) {
      editor.cancel();
    } else {
      send("deny");
    }
  }
  // What may do serious damage is only allowed with a deliberate click.
  const allowsByKey = step === "read" && !isCritical;
  useEffect(() =>
    registerKeys({
      allow: () => {
        if (allowsByKey) allow();
      },
      deny,
      escape: leave,
    }),
  );
  return {
    step,
    review,
    failure,
    editor,
    isHeld,
    isCritical,
    isPending: isAnswered || isChecking,
    allowsByKey,
    allow,
    canLeave,
    leave,
    confirm: answer.confirm,
    pressKey,
  } as const;
}
