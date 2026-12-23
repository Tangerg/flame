import { useEffect } from "react";
import { type FlameClient } from "@flame/runtime-client";
import { useRuntimeCatalogGeneration } from "@/features/connection/public/runtime";
import type { RuntimeStream } from "@/features/connection/public/services";
import { type Navigator } from "@/lib/navigation";
import {
  bindAgentSession,
  type AgentSessionDependencies,
} from "@/features/agent/adapters/agentSessionBinding";

export function createActiveSessionObservation(
  navigation: Navigator,
  dependencies: () => AgentSessionDependencies,
  runtimeClient: () => FlameClient,
  onConnectionLost: RuntimeStream["reportConnectionLoss"],
) {
  return function useObserveActiveSession(): void {
    const generation = useRuntimeCatalogGeneration();
    const sessionId = navigation.use((location) => location.session);
    const { agentAccess, projection, runOpenings } = dependencies();
    useEffect(() => {
      if (!generation || !sessionId) return;
      return bindAgentSession(
        { agentAccess, projection, runOpenings },
        runtimeClient,
        sessionId,
        () => onConnectionLost(generation),
      );
    }, [generation, runtimeClient, sessionId, agentAccess, projection, runOpenings]);
  };
}
