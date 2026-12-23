import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import {
  knownAgentSessions,
  type AgentSessionSummary,
} from "@/features/agent/application/session/sessionQueries";
import { isBlankSession, isSessionHidden } from "./sessionListVisibility";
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
  const sessions = knownAgentSessions().filter(
    (session) => !isBlankSession(session) && !isSessionHidden(session, hidden),
  );
  const active = agentAccess.state.getActiveSessionId();
  const next = stepAgentSession(sessions, active, step);
  if (next !== undefined && next !== active) agentAccess.state.selectSession(next);
}
