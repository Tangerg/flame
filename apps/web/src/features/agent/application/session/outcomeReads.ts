import { compareRuntimeInstants } from "@flame/runtime-client";
import {
  type AgentSessionChildFailure,
  type AgentSessionRootOutcome,
  type AgentSessionSummary,
} from "./sessionQueries";

export type RunOutcomeRead = Pick<AgentSessionRootOutcome, "runId" | "activityAt">;
export type RunOutcomeReads = Readonly<Record<string, RunOutcomeRead>> | null;
export type ChildFailureRead = { rootRunId: string; runIds: readonly string[] };
export type ChildFailureReads = Readonly<Record<string, ChildFailureRead>> | null;

export function isRunOutcomeRead(
  read: RunOutcomeRead | undefined,
  outcome: RunOutcomeRead,
): boolean {
  return (
    read !== undefined &&
    (read.runId === outcome.runId ||
      compareRuntimeInstants(read.activityAt, outcome.activityAt) > 0)
  );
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
