import type { SessionDefaults } from "@flame/runtime-client/wire";
import { type SessionStatus } from "@/foundation/protocolValues.generated";
import { createRuntimeCatalogQuery } from "@/features/connection/public/catalogQuery";
import { createParameterizedDataQuery, fetchParameterizedData } from "@/extensions/dataQuery";
import { useRuntimeCatalogGeneration } from "@/features/connection/public/runtime";
import { queryClient, replaceCachedRead } from "@/lib/queryClient";
import { type AgentRunOutcome } from "@/features/agent/public/sessionView";
interface AgentSessionWorkspace {
  id?: string;
  path: string;
  availability: "available" | "unavailable";
}

export interface AgentSessionRootOutcome {
  runId: string;
  type: AgentRunOutcome["type"];
  activityAt: string;
}

export interface AgentSessionChildFailure extends AgentSessionRootOutcome {
  rootRunId: string;
  taskLabel?: string;
}

export interface AgentSessionSummary {
  historyId: string;
  lastRootId?: string;
  id: string;
  version: string;
  title: string;
  status: SessionStatus;
  lastRootOutcome?: AgentSessionRootOutcome;
  childFailures?: AgentSessionChildFailure[];
  defaults?: SessionDefaults;
  workspace: AgentSessionWorkspace;
  projectId?: string;
  favorite: boolean;
  time: string;
}

export const AGENT_SESSIONS_KEY = "sessions";
export const AGENT_SESSION_SUMMARY_KEY = "agent.sessionSummary";

export const useAgentSessions =
  createRuntimeCatalogQuery<AgentSessionSummary[]>(AGENT_SESSIONS_KEY);
const useSessionSummary = createParameterizedDataQuery<string, AgentSessionSummary | null>(
  AGENT_SESSION_SUMMARY_KEY,
);

export function useAgentSessionSummary(sessionId: string | undefined) {
  const generation = useRuntimeCatalogGeneration();
  return useSessionSummary(generation ? sessionId : undefined);
}

export function fetchAgentSessionSummary(sessionId: string): Promise<AgentSessionSummary | null> {
  return fetchParameterizedData<string, AgentSessionSummary | null>(
    AGENT_SESSION_SUMMARY_KEY,
    sessionId,
  );
}

export function knownAgentSessions(): readonly AgentSessionSummary[] {
  return queryClient.getQueryData<AgentSessionSummary[]>([AGENT_SESSIONS_KEY]) ?? [];
}

export function knownAgentSession(sessionId: string): AgentSessionSummary | undefined {
  return (
    queryClient.getQueryData<AgentSessionSummary>([AGENT_SESSION_SUMMARY_KEY, sessionId]) ??
    knownAgentSessions().find(({ id }) => id === sessionId)
  );
}

/** A creation receipt already describes its Session, so the page need not read it again. */
export function rememberAgentSession(session: AgentSessionSummary): void {
  queryClient.setQueryData([AGENT_SESSION_SUMMARY_KEY, session.id], session);
}

export function invalidateAgentSessions(sessionIds?: readonly string[]): Promise<void> {
  const affected = sessionIds?.length ? new Set(sessionIds) : undefined;
  return replaceCachedRead({
    predicate: ({ queryKey: [key, sessionId] }) =>
      key === AGENT_SESSIONS_KEY ||
      (key === AGENT_SESSION_SUMMARY_KEY &&
        (!affected || (typeof sessionId === "string" && affected.has(sessionId)))),
  });
}
