import { useAgentDependencies } from "@/features/agent/application/agentContext";
import {
  type AgentSessionChildFailure,
  type AgentSessionRootOutcome,
  type AgentSessionSummary,
} from "./sessionQueries";

export type RunOutcomeRead = Pick<AgentSessionRootOutcome, "runId" | "finishedAt">;
export type RunOutcomeReads = Readonly<Record<string, RunOutcomeRead>> | null;
export type ChildFailureRead = { rootRunId: string; runIds: readonly string[] };
export type ChildFailureReads = Readonly<Record<string, ChildFailureRead>> | null;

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

export function unreadChildFailures(
  session: AgentSessionSummary,
  reads: ChildFailureReads,
): AgentSessionChildFailure[] {
  if (!reads || !session.childFailures) return [];
  const read = reads[session.id];
  return session.childFailures.filter(({ rootRunId, runId }) =>
    read?.rootRunId !== rootRunId || !read.runIds.includes(runId),
  );
}

export function useChildFailureReads(): ChildFailureReads {
  return useAgentDependencies().state.useChildFailureReads();
}

export function useMarkChildFailureRead() {
  return useAgentDependencies().state.markChildFailureRead;
}
