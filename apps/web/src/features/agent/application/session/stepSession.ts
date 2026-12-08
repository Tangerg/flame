import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { type AgentSessionSummary } from "@/features/agent/application/session/sessionQueries";
import { AGENT_SESSIONS_KEY } from "@/features/agent/application/session/sessionQueries";
import { isSessionHidden } from "./sessionListVisibility";
import { queryClient } from "@/lib/queryClient";
type SessionStep = 1 | -1;

function stepAgentSession(
  sessions: readonly AgentSessionSummary[],
  activeId: string,
  step: SessionStep,
): string | undefined {
  if (sessions.length === 0) return undefined;
  const at = sessions.findIndex((session) => session.id === activeId);
  if (at < 0) return (step === 1 ? sessions[0] : sessions[sessions.length - 1])?.id;
  const next = (at + step + sessions.length) % sessions.length;
  return sessions[next]?.id;
}

export function stepActiveAgentSession(agentAccess: AgentDependencies, step: SessionStep): void {
  const hidden = agentAccess.state.getHiddenSessions();
  const catalog = queryClient.getQueryData<AgentSessionSummary[]>([AGENT_SESSIONS_KEY]) ?? [];
  const sessions = catalog.filter((session) => !isSessionHidden(session, hidden));
  const active = agentAccess.state.getActiveSessionId();
  const next = stepAgentSession(sessions, active, step);
  if (next !== undefined && next !== active) agentAccess.state.selectSession(next);
}
