import type { AgentSessionChildFailure, AgentSessionSummary } from "./sessionQueries";

export type RunOutcomeReads = Readonly<Record<string, string>> | null;
export type ChildFailureRead = { rootRunId: string; runIds: readonly string[] };
export type ChildFailureReads = Readonly<Record<string, ChildFailureRead>> | null;

/** A read or hide operation covers every Run through the displayed admission. */
export function coversRun(through: string | null | undefined, ordinal: string): boolean {
  return through != null && BigInt(through) >= BigInt(ordinal);
}

export function unreadChildFailures(
  session: AgentSessionSummary,
  reads: ChildFailureReads,
): AgentSessionChildFailure[] {
  if (!reads || !session.childFailures) return [];
  const read = reads[session.id];
  return session.childFailures.filter(
    ({ rootRunId, runId }) => read?.rootRunId !== rootRunId || !read.runIds.includes(runId),
  );
}
