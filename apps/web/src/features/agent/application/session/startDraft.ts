import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { knownAgentSessions } from "@/features/agent/application/session/sessionQueries";
import { latestSessionPlace, sessionPlace, type SessionPlace } from "./sessionPlace";

/** Where the current conversation works, or a project's latest one, or simply the latest. */
function suggestedPlace({ state }: AgentDependencies, projectId?: string): SessionPlace {
  const sessions = knownAgentSessions();
  const active = state.getActiveSessionId();
  const session = sessions.find(({ id }) => id === active);
  const current = session ? sessionPlace(session) : (state.getDraftPlace() ?? {});
  const known = projectId
    ? latestSessionPlace(sessions.filter((session) => session.projectId === projectId)).folder
    : undefined;
  return {
    folder: known ?? current.folder ?? latestSessionPlace(sessions).folder,
    projectId: projectId ?? current.projectId,
  };
}

/**
 * Opens the page for a new conversation. Nothing reaches the Runtime before the first message.
 * A given place is taken as it is, so one without a folder asks for it.
 */
export function startDraft(
  agentAccess: AgentDependencies,
  { place, projectId }: { place?: SessionPlace; projectId?: string } = {},
): void {
  agentAccess.state.startDraft(place ?? suggestedPlace(agentAccess, projectId));
}
