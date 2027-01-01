import { snapshotWithdrawn, type WorkbenchContext } from "@flame/component-sdk";
import {
  compareRuntimeInstants,
  latestSessionOutcome,
} from "@flame/runtime-client";
import type { Outcome, Request, Session } from "@flame/runtime-client/wire";

export function runAttention(outcome?: Outcome) {
  switch (outcome?.kind) {
    case "failed":
      return "inboxFailed";
    case "timedOut":
      return "inboxTimedOut";
    case "lost":
      return "inboxLost";
    default:
      return undefined;
  }
}

type SessionLabel = Pick<Session, "title" | "projectId">;

interface Issue extends SessionLabel {
  id: string;
  sessionId: string;
  at: string;
  outcome: Outcome;
  state: NonNullable<ReturnType<typeof runAttention>>;
}

export interface InboxRuns {
  requests: (Partial<SessionLabel> & { request: Request })[];
  issues: Issue[];
  failures: unknown[];
  stale: boolean;
}

export async function readWorkInboxRuns(
  runtime: Pick<WorkbenchContext["runtime"], "requests" | "sessions">,
  signal: AbortSignal,
  previous?: InboxRuns,
): Promise<InboxRuns> {
  const unread = new Map<string, Partial<SessionLabel>>();
  for (const item of previous?.requests ?? []) {
    unread.set(item.request.sessionId, item);
  }
  for (const issue of previous?.issues ?? []) {
    unread.set(issue.sessionId, issue);
  }
  const issues = new Map<string, Issue>();
  const active = new Map<
    string,
    SessionLabel & { root: string | undefined; openRequests: number }
  >();
  const failures: unknown[] = [];
  let stale = false;
  try {
    await runtime.sessions.list({}, signal).autoPagingEach((card) => {
      const { session, openRequests, activeRootId } = card;
      unread.delete(session.id);
      if (activeRootId || openRequests) {
        active.set(session.id, {
          title: session.title,
          projectId: session.projectId,
          root: activeRootId,
          openRequests,
        });
        return;
      }
      const latest = latestSessionOutcome(card);
      if (!latest) return;
      const state = runAttention(latest.outcome);
      if (state) {
        issues.set(session.id, {
          id: latest.runId,
          sessionId: session.id,
          title: session.title,
          projectId: session.projectId,
          at: latest.activityAt,
          outcome: latest.outcome,
          state,
        });
      }
    });
    unread.clear();
  } catch (error) {
    signal.throwIfAborted();
    if (snapshotWithdrawn(error)) throw error;
    failures.push(error);
  }
  const pending = new Map<string, Request>();
  if (active.size || failures.length) {
    try {
      await runtime.requests
        .list(undefined, signal)
        .autoPagingEach((request) => {
          pending.set(request.id, request);
        });
    } catch (error) {
      signal.throwIfAborted();
      if (snapshotWithdrawn(error)) throw error;
      failures.push(error);
      for (const { request } of previous?.requests ?? []) {
        const { id, sessionId, rootRunId, runId } = request;
        if (pending.has(id)) continue;
        const card = active.get(sessionId);
        const possible =
          card?.root === rootRunId &&
          (runId !== rootRunId || card.openRequests > 0);
        if (possible || unread.has(sessionId)) {
          pending.set(id, request);
          stale = true;
        }
      }
    }
  }
  const requests = Array.from(pending.values(), (request) => {
    const { sessionId } = request;
    const session =
      active.get(sessionId) ?? issues.get(sessionId) ?? unread.get(sessionId);
    return { request, title: session?.title, projectId: session?.projectId };
  });
  // A retry can reach a question between the session and request reads.
  for (const { sessionId } of pending.values()) {
    issues.delete(sessionId);
    unread.delete(sessionId);
  }
  for (const issue of previous?.issues ?? []) {
    if (!unread.has(issue.sessionId)) continue;
    issues.set(issue.sessionId, issue);
    stale = true;
  }
  return {
    requests,
    issues: [...issues.values()].sort((a, b) =>
      compareRuntimeInstants(b.at, a.at),
    ),
    failures,
    stale,
  };
}
