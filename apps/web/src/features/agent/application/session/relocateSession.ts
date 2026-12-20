import type { SessionLocation } from "../runtimeGateway";

import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback } from "react";
import { editAgentSession } from "@/features/agent/application/session/editSession";
import { rpcErrorText } from "@/lib/rpcErrors";

import { reportSessionError } from "@/features/agent/application/session/reportSessionError";

export function useRelocateSession(): (
  id: string,
  version: string,
  location: SessionLocation,
  failureTarget?: "notification" | "caller",
) => Promise<boolean> {
  const agentAccess = useAgentDependencies();

  return useCallback(
    async (id, version, location, failureTarget = "notification") => {
      const owner = agentAccess.commands.current();
      const runtime = agentAccess.runtime;
      try {
        await editAgentSession(owner, id, () =>
          runtime.updateSession({ sessionId: id, version, location }),
        );
        owner.assertCurrent();
        return true;
      } catch (err) {
        if (!owner.isCurrent()) return false;
        if (failureTarget === "caller") throw err;
        reportSessionError(
          agentAccess.notifications,
          "relocate",
          err,
          rpcErrorText(err) ?? String(err),
        );
        return false;
      }
    },
    [agentAccess],
  );
}
