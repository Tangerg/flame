import { compareRuntimeInstants } from "@flame/runtime-client";
import type { Preferences, SessionDefaults, Workspace } from "@flame/runtime-client/wire";
import { CancelledError } from "@tanstack/react-query";
import type { SessionStatus } from "@/foundation/protocolValues.generated";
import {
  createDataQuery,
  createParameterizedDataQuery,
  parameterizedQuery,
} from "@/extensions/dataQuery";
import { queryClient, replaceCachedRead } from "@/lib/queryClient";
import type { AgentRunOutcome } from "@/features/agent/public/sessionView";
interface AgentSessionWorkspace {
  id?: string;
  kind?: Workspace["kind"];
  repositoryId?: string;
  path: string;
  availability: "available" | "unavailable";
}

export interface AgentSessionRootOutcome {
  runId: string;
  ordinal: string;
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
  defaults: SessionDefaults;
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

export function knownAgentSessions(): readonly AgentSessionSummary[] {
  return queryClient.getQueryData<AgentSessionSummary[]>([AGENT_SESSIONS_KEY]) ?? [];
}

/** A creation receipt already describes its Session, so the page need not read it again. */
export function rememberAgentSession(session: AgentSessionSummary): void {
  queryClient.setQueryData([AGENT_SESSION_SUMMARY_KEY, session.id], session);
}

/** Reads the named Sessions again, or the whole catalog where nothing tells which have changed. */
export async function invalidateAgentSessions(sessionIds?: readonly string[]): Promise<void> {
  const catalog = queryClient.getQueryState([AGENT_SESSIONS_KEY]);
  const isCurrent =
    catalog?.status === "success" && catalog.fetchStatus === "idle" && !catalog.isInvalidated;
  const changed = sessionIds?.length ? new Set(sessionIds) : undefined;
  await Promise.all([
    replaceCachedRead({
      predicate: ({ queryKey: [key, sessionId] }) =>
        key === AGENT_SESSION_SUMMARY_KEY &&
        (!changed || (typeof sessionId === "string" && changed.has(sessionId))),
    }),
    ...(changed && isCurrent ? Array.from(changed, refreshInCatalog) : [readCatalogAgain()]),
  ]);
}

function readCatalogAgain(): Promise<void> {
  return replaceCachedRead({ queryKey: [AGENT_SESSIONS_KEY] });
}

async function refreshInCatalog(id: string): Promise<void> {
  // Reading the whole catalog again also stops these reads, whose keys begin with its own.
  const queryKey = [AGENT_SESSIONS_KEY, id];
  void queryClient.cancelQueries({ queryKey });
  try {
    const session = await queryClient.fetchQuery({
      ...parameterizedQuery<string, AgentSessionSummary | null>(AGENT_SESSION_SUMMARY_KEY, id),
      queryKey,
      staleTime: 0,
      gcTime: 0,
    });
    queryClient.setQueryData<AgentSessionSummary[]>([AGENT_SESSIONS_KEY], (sessions) => {
      const others = sessions?.filter((other) => other.id !== id);
      return session ? others?.concat(session).sort(inCatalogOrder) : others;
    });
  } catch (error) {
    // What stopped this read brings a later one.
    if (!(error instanceof CancelledError)) await readCatalogAgain();
  }
}

function inCatalogOrder(a: AgentSessionSummary, b: AgentSessionSummary): number {
  return (
    Number(b.preferences.favorite) - Number(a.preferences.favorite) ||
    compareRuntimeInstants(b.time, a.time)
  );
}
