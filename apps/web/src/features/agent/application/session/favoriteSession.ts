import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback } from "react";
import { editAgentSession } from "@/features/agent/application/session/editSession";

import { reportSessionError } from "@/features/agent/application/session/reportSessionError";

export function useToggleFavorite(): (id: string, favorite: boolean) => Promise<void> {
  const agentAccess = useAgentDependencies();

  return useCallback(
    async (id, favorite) => {
      const owner = agentAccess.commands.current();
      const runtime = agentAccess.runtime;
      try {
        await editAgentSession(owner, id, () => runtime.setFavorite({ sessionId: id, favorite }));
      } catch (err) {
        if (!owner.isCurrent()) return;
        reportSessionError(agentAccess.notifications, "favorite", err);
      }
    },
    [agentAccess],
  );
}
