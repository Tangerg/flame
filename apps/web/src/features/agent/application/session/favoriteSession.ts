import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useCallback } from "react";

import type { AgentSessionSummary } from "./sessionQueries";
import { reportSessionError } from "@/features/agent/application/session/reportSessionError";

export function useToggleFavorite() {
  const agentAccess = useAgentDependencies();

  return useCallback(
    async ({ id, preferences }: Pick<AgentSessionSummary, "id" | "preferences">) => {
      const owner = agentAccess.commands.current();
      const runtime = agentAccess.runtime;
      try {
        await owner.serializeSessionEdit(id, () =>
          runtime.setFavorite({
            sessionId: id,
            version: preferences.version,
            favorite: !preferences.favorite,
          }),
        );
      } catch (err) {
        if (!owner.isCurrent()) return;
        reportSessionError(agentAccess.notifications, "favorite", err);
      }
    },
    [agentAccess],
  );
}
