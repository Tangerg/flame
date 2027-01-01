import type { CatalogChange, ObservedCatalog } from "@/extensions/catalogs";
import type { AgentDependencies } from "@/features/agent/application/agentDependencies";
import { synchronizeMountedAgentSessions } from "./refreshSessionProjection";
import { invalidateAgentSessions } from "./sessionQueries";

// The Runtime names the catalog of Sessions with every change of their runs and requests too.
const SHOWN_IN_SESSIONS: readonly ObservedCatalog[] = ["sessions", "settings", "goals", "plan"];

/** Reads again what a change says about the conversations, on the page and in their list. */
export function refreshChangedSessions(
  dependencies: AgentDependencies,
  { topics, sessionIds }: CatalogChange,
): void {
  if (SHOWN_IN_SESSIONS.some((catalog) => topics.includes(catalog))) {
    synchronizeMountedAgentSessions(dependencies, { sessionIds, ownership: "after-live" });
  }
  if (topics.includes("sessions")) void invalidateAgentSessions(sessionIds);
}
