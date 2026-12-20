import { useCallback, useEffect } from "react";
import { useApprovalSubmit, type ApprovalRequest } from "@/features/agent/public/hitl";

export function useApprovalCardActions(
  request: ApprovalRequest,
  runtimeAvailable: boolean,
  argsEditor?: { commit: () => Record<string, unknown> | undefined | null },
) {
  const { send, available, responseStaged, registerActions, pending, review, back, confirm } =
    useApprovalSubmit(request);
  const approve = useCallback(
    (rememberId?: string) => {
      const editedArgs = argsEditor?.commit();
      if (editedArgs !== null) send("allow", { editedArgs, rememberId });
    },
    [argsEditor, send],
  );
  const decline = useCallback(() => send("deny"), [send]);
  useEffect(() => {
    if (!runtimeAvailable) return;
    return registerActions({ approve: () => approve(), decline });
  }, [approve, decline, runtimeAvailable, registerActions]);
  return {
    disabled: !runtimeAvailable || !available,
    argsReadOnly: responseStaged || pending || !!review,
    approve,
    decline,
    pending,
    review,
    back,
    confirm,
  };
}
