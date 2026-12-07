import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { type AgentSessionRootOutcome } from "./sessionQueries";

export type RunOutcomeRead = Pick<AgentSessionRootOutcome, "runId" | "finishedAt">;
export type RunOutcomeReads = Readonly<Record<string, RunOutcomeRead>> | null;

export function isRunOutcomeRead(
  read: RunOutcomeRead | undefined,
  outcome: RunOutcomeRead,
): boolean {
  return read !== undefined &&
    (read.runId === outcome.runId || Date.parse(read.finishedAt) > Date.parse(outcome.finishedAt));
}

export function useRunOutcomeReads(): RunOutcomeReads {
  return useAgentDependencies().state.useRunOutcomeReads();
}

export function useMarkRunOutcomeRead() {
  return useAgentDependencies().state.markRunOutcomeRead;
}
