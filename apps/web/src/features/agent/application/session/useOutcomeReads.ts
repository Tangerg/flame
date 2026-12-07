import { useAgentDependencies } from "@/features/agent/application/agentContext";

export function useRunOutcomeReads() {
  return useAgentDependencies().state.useRunOutcomeReads();
}

export function useMarkRunOutcomeRead() {
  return useAgentDependencies().state.markRunOutcomeRead;
}

export function useChildFailureReads() {
  return useAgentDependencies().state.useChildFailureReads();
}

export function useMarkChildFailureRead() {
  return useAgentDependencies().state.markChildFailureRead;
}
