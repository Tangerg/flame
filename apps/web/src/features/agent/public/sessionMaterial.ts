import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { type AgentProjectionMaterial } from "@/features/agent/application/session/sessionAccess";

export function useAgentSessionSharedMaterial<T>(path: string): AgentProjectionMaterial<T> {
  return useAgentDependencies().view.useSharedMaterial<T>(path);
}

export function useActiveHistoryId() {
  return useAgentDependencies().view.useHistoryId();
}

export function useActiveSessionPlan() {
  return useAgentDependencies().view.usePlan();
}

export function useSessionContent(sessionId: string) {
  return useAgentDependencies().view.useSessionContent(sessionId);
}

export function useSessionAnnotationCount(sessionId: string, historyId?: string) {
  return useAgentDependencies().view.useAnnotationCount(sessionId, historyId);
}
export type { AgentProjectionMaterial } from "@/features/agent/application/session/sessionAccess";
