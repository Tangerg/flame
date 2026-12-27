import { compareRuntimeInstants } from "@flame/runtime-client";
import { type AgentSessionSummary } from "./sessionQueries";

export interface SessionFolder {
  readonly workspaceId: string;
  readonly kind?: AgentSessionSummary["workspace"]["kind"];
  readonly path: string;
}

/** Where a Session works. A Project can be chosen before any folder is. */
export interface SessionPlace {
  readonly folder?: SessionFolder;
  readonly projectId?: string;
}

/** A missing folder is left out, because nothing can start there. */
export function sessionPlace({ workspace, projectId }: AgentSessionSummary): SessionPlace {
  const { id, path, availability, kind } = workspace;
  return {
    ...(id && availability === "available" && { folder: { workspaceId: id, path, kind } }),
    ...(projectId && { projectId }),
  };
}

export function latestSessionPlace(sessions: readonly AgentSessionSummary[]): SessionPlace {
  let latest: AgentSessionSummary | undefined;
  for (const session of sessions) {
    if (!sessionPlace(session).folder) continue;
    if (!latest || compareRuntimeInstants(session.time, latest.time) > 0) latest = session;
  }
  return latest ? sessionPlace(latest) : {};
}
