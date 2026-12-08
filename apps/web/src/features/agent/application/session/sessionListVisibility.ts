import { compareRuntimeInstants } from "@flame/runtime-client";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { type AgentSessionSummary } from "./sessionQueries";

export type SessionListEntry = Pick<AgentSessionSummary, "id" | "status" | "lastRootOutcome">;
export type HiddenSessions = Readonly<Record<string, string | null>>;

export function isSessionHidden(session: SessionListEntry, hidden: HiddenSessions): boolean {
  if (session.status !== "idle" || !Object.hasOwn(hidden, session.id)) return false;
  const through = hidden[session.id];
  const outcome = session.lastRootOutcome;
  return !outcome || (through != null && compareRuntimeInstants(outcome.finishedAt, through) <= 0);
}

export function useHiddenSessions(): HiddenSessions {
  return useAgentDependencies().state.useHiddenSessions();
}

export function useSetSessionHidden() {
  return useAgentDependencies().state.setSessionHidden;
}
