import type { Preferences, SessionDefaults, Workspace } from "@flame/runtime-client/wire";
import { type SessionStatus } from "@/foundation/protocolValues.generated";
import {
  createDataQuery,
  createParameterizedDataQuery,
  fetchParameterizedData,
} from "@/extensions/dataQuery";
import { queryClient, replaceCachedRead } from "@/lib/queryClient";
import { type AgentRunOutcome } from "@/features/agent/public/sessionView";
interface AgentSessionWorkspace {
  id?: string;
  kind?: Workspace["kind"];
  repositoryId?: string;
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
  isolated: boolean;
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
  preferences: Preferences;
  time: string;
}

export const AGENT_SESSIONS_KEY = "sessions";
export const AGENT_SESSION_SUMMARY_KEY = "agent.sessionSummary";

export const useAgentSessions = createDataQuery<AgentSessionSummary[]>(AGENT_SESSIONS_KEY);
export const useAgentSessionSummary = createParameterizedDataQuery<
  string,
  AgentSessionSummary | null
>(AGENT_SESSION_SUMMARY_KEY);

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
