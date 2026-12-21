import { useEffect, useEffectEvent } from "react";
import { type FlameClient } from "@flame/runtime-client";
import { useRuntimeCatalogGeneration } from "@/features/connection/public/runtime";
import { type Navigator } from "@/lib/navigation";
import {
  bindAgentSession,
  type AgentSessionDependencies,
} from "@/features/agent/adapters/agentSessionBinding";

export function createActiveSessionObservation(
  navigation: Navigator,
  dependencies: () => AgentSessionDependencies,
  runtimeClient: () => FlameClient,
  onConnectionLost: () => void,
) {
  return function useObserveActiveSession(): void {
    const generation = useRuntimeCatalogGeneration();
    const sessionId = navigation.use((location) => location.session);
    const { agentAccess, projection, runOpenings } = dependencies();
    const reportConnectionLoss = useEffectEvent(onConnectionLost);
    useEffect(() => {
      if (!generation || !sessionId) return;
      return bindAgentSession(
        { agentAccess, projection, runOpenings },
        runtimeClient,
        sessionId,
        reportConnectionLoss,
      );
    }, [generation, runtimeClient, sessionId, agentAccess, projection, runOpenings]);
  };
}
