import {
  type SessionStatus,
  type WorkspaceAvailability,
} from "@/foundation/protocolValues.generated";
import {
  createDataQuery,
  createParameterizedDataQuery,
  fetchParameterizedData,
} from "@/extensions/dataQuery";
import { queryClient, replaceCachedRead } from "@/lib/queryClient";
import { type AgentRunOutcome } from "@/features/agent/public/sessionView";
interface AgentSessionWorkspace {
  path: string;
  availability: WorkspaceAvailability;
}

export interface AgentSessionRootOutcome {
  runId: string;
  type: AgentRunOutcome["type"];
  finishedAt: string;
}

export interface AgentSessionChildFailure extends AgentSessionRootOutcome {
  rootRunId: string;
  taskLabel?: string;
}

export interface AgentSessionSummary {
  id: string;
  revision: number;
  title: string;
  status: SessionStatus;
  lastRootOutcome?: AgentSessionRootOutcome;
  childFailures?: AgentSessionChildFailure[];
  provider: string;
  model: string;
  reasoningEffort?: string;
  workspace: AgentSessionWorkspace;
  projectId?: string;
  favorite?: boolean;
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

export function invalidateAgentSessions(sessionIds?: readonly string[]): void {
  const affected = sessionIds?.length ? new Set(sessionIds) : undefined;
  void replaceCachedRead({
    predicate: ({ queryKey: [key, sessionId] }) =>
      key === AGENT_SESSIONS_KEY ||
      (key === AGENT_SESSION_SUMMARY_KEY &&
        (!affected || (typeof sessionId === "string" && affected.has(sessionId)))),
  });
}

export function publishAgentSessionSummary(summary: AgentSessionSummary): void {
  queryClient.setQueryData<AgentSessionSummary | null>(
    [AGENT_SESSION_SUMMARY_KEY, summary.id],
    (current) => {
      if (current === null || (current && current.revision > summary.revision)) return current;
      return summary;
    },
  );
}

export function subscribeAgentSessionProjection<T>(
  project: (sessions: readonly AgentSessionSummary[] | undefined) => T,
  onChange: (projection: T) => void,
  equal: (left: T, right: T) => boolean = Object.is,
): () => void {
  let current = project(queryClient.getQueryData<AgentSessionSummary[]>([AGENT_SESSIONS_KEY]));
  return queryClient.getQueryCache().subscribe((event) => {
    if (event.query.queryKey.length !== 1 || event.query.queryKey[0] !== AGENT_SESSIONS_KEY) {
      return;
    }
    const next = project(event.query.state.data as AgentSessionSummary[] | undefined);
    if (equal(current, next)) return;
    current = next;
    onChange(next);
  });
}
