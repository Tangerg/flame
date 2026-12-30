import { coversRun } from "./outcomeReads";
import type { AgentSessionSummary } from "./sessionQueries";

export type SessionListEntry = Pick<AgentSessionSummary, "id" | "status" | "lastRootOutcome">;
export type HiddenSessions = Readonly<Record<string, string | null>>;

/** Nobody has used this Session yet, so there is nothing to come back to. */
export function isBlankSession(
  session: Pick<AgentSessionSummary, "status" | "lastRootId" | "title" | "preferences">,
): boolean {
  return (
    session.status === "idle" &&
    !session.lastRootId &&
    !session.title &&
    !session.preferences.favorite
  );
}

export function isSessionHidden(session: SessionListEntry, hidden: HiddenSessions): boolean {
  if (session.status !== "idle" || !Object.hasOwn(hidden, session.id)) return false;
  const through = hidden[session.id];
  const outcome = session.lastRootOutcome;
  return !outcome || coversRun(through, outcome.ordinal);
}
