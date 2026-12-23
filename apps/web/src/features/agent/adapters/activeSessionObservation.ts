import { useEffect } from "react";
import { type FlameClient } from "@flame/runtime-client";
import { useRuntimeCatalogGeneration } from "@/features/connection/public/runtime";
import type { RuntimeStream } from "@/features/connection/public/services";
import {
  bindAgentSession,
  type AgentSessionDependencies,
} from "@/features/agent/adapters/agentSessionBinding";

export function createActiveSessionObservation(
  dependencies: () => AgentSessionDependencies,
  runtimeClient: () => FlameClient,
  onConnectionLost: RuntimeStream["reportConnectionLoss"],
) {
  return function useObserveActiveSession(): void {
    const generation = useRuntimeCatalogGeneration();
    const { agentAccess, projection, runOpenings } = dependencies();
    const sessionId = agentAccess.state.useObservedSessionId();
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
