import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { useEffect } from "react";
import { useAgentSessions } from "@/features/agent/application/session/sessionQueries";
import { type HiddenSessions } from "./sessionListVisibility";

export function useHiddenSessions(): HiddenSessions {
  return useAgentDependencies().state.useHiddenSessions();
}

export function useSetSessionHidden() {
  return useAgentDependencies().state.setSessionHidden;
}

export function useReconcilePersistedAgentSessions(): void {
  const agentAccess = useAgentDependencies();

  const { data, isSuccess } = useAgentSessions();
  useEffect(() => {
    const { state, runtime, commands } = agentAccess;
    if (!isSuccess || !data) return;
    state.reconcileSessionCatalog(data);
    const known = new Set(data.map(({ id }) => id));
    const { activeSessionId, openSessionIds } = state.getLifecycleSnapshot();
    const candidates = new Set([...openSessionIds, ...Object.keys(state.getHiddenSessions())]);
    if (activeSessionId) candidates.add(activeSessionId);
    const controller = new AbortController();
    const owner = commands.current();
    const isCurrent = () => !controller.signal.aborted && owner.isCurrent();
    // A catalog read can predate the receipt that opened the Session.
    for (const id of candidates) {
      if (known.has(id)) continue;
      void runtime.loadSessionSummary(id, controller.signal).then(
        (session) => {
          if (!session && isCurrent()) state.deleteSession(id);
        },
        (error: unknown) => {
          if (isCurrent()) console.warn("[agent] Could not verify Session:", id, error);
        },
      );
    }
    return () => controller.abort();
  }, [isSuccess, data, agentAccess]);
}
