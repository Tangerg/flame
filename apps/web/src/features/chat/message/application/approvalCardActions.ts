import { useCallback, useEffect } from "react";
import { useApprovalSubmit, type ApprovalSubmitOptions } from "@/features/agent/public/hitl";
import { type RememberScope } from "@/features/agent/public/hitl";
interface ApprovalArgsCommitter {
  commit: () => Record<string, unknown> | undefined | null;
}

interface ApprovalCardActionState {
  disabled: boolean;
  argsReadOnly: boolean;
  approve: (rememberScope?: RememberScope) => void;
  decline: () => void;
}

function approvalSubmitOptions({
  editedArgs,
  rememberScope,
}: {
  editedArgs?: Record<string, unknown>;
  rememberScope?: RememberScope;
}): ApprovalSubmitOptions | undefined {
  if (editedArgs === undefined && rememberScope === undefined) return undefined;
  return {
    ...(editedArgs !== undefined ? { editedArgs } : {}),
    ...(rememberScope !== undefined ? { rememberScope } : {}),
  };
}

export function useApprovalCardActions({
  sessionId,
  resumeRunId,
  itemId,
  argsEditor,
  runtimeAvailable,
}: {
  sessionId: string;
  resumeRunId: string;
  itemId: string;
  argsEditor?: ApprovalArgsCommitter;
  runtimeAvailable: boolean;
}): ApprovalCardActionState {
  const { submit, available, responseStaged, registerActions } = useApprovalSubmit(
    sessionId,
    resumeRunId,
    itemId,
  );

  const approve = useCallback(
    (rememberScope?: RememberScope) => {
      const editedArgs = argsEditor?.commit();
      if (editedArgs === null) return;
      submit("approve", approvalSubmitOptions({ editedArgs, rememberScope }));
    },
    [argsEditor, submit],
  );

  const decline = useCallback(() => {
    submit("deny");
  }, [submit]);

  useEffect(() => {
    if (!runtimeAvailable) return;
    return registerActions({
      approve: () => approve(),
      decline,
    });
  }, [approve, decline, runtimeAvailable, registerActions]);

  return {
    disabled: !runtimeAvailable || !available,
    argsReadOnly: responseStaged,
    approve,
    decline,
  };
}
