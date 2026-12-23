import { useCallback, useEffect } from "react";
import { useApprovalSubmit, type ApprovalRequest } from "@/features/agent/public/hitl";
import { useApprovalArgsEditor } from "./approvalArgsEditor";

export function useApprovalCardActions(request: ApprovalRequest, runtimeAvailable: boolean) {
  const {
    send,
    available,
    responseStaged,
    registerActions,
    pending,
    review,
    back,
    confirm,
    failure,
  } = useApprovalSubmit(request);
  const editor = useApprovalArgsEditor(request.options, failure && back);
  const allowDisabled =
    !runtimeAvailable || !available || editor.invalid || (!!editor.draft && !editor.changed);
  const approve = useCallback(
    (rememberId?: string) => {
      if (allowDisabled) return;
      const editedArgs = editor.commit();
      if (editedArgs !== null) send("allow", { editedArgs, rememberId });
    },
    [allowDisabled, editor, send],
  );
  const decline = useCallback(() => send("deny"), [send]);
  useEffect(() => {
    if (!runtimeAvailable) return;
    return registerActions({ approve: () => approve(), decline });
  }, [approve, decline, runtimeAvailable, registerActions]);
  return {
    disabled: !runtimeAvailable || !available,
    allowDisabled,
    editor,
    failure,
    argsReadOnly: responseStaged || !!pending || !!review,
    staged: responseStaged,
    approve,
    decline,
    pending,
    review,
    back,
    confirm,
  };
}
