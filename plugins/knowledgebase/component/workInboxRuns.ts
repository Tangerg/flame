import type { WorkbenchContext } from "@flame/component-sdk";
import type { Outcome, Request } from "@flame/runtime-client/wire";

export function runAttention(outcome?: Outcome) {
  switch (outcome?.kind) {
    case "failed":
      return "inboxFailed";
    case "timedOut":
      return "inboxTimedOut";
    case "lost":
      return "inboxLost";
  }
}

interface Issue {
  id: string;
  sessionId: string;
  title: string;
  at: string;
  outcome: Outcome;
  state: NonNullable<ReturnType<typeof runAttention>>;
}

export interface InboxRuns {
  requests: { request: Request; title: string | undefined }[];
  issues: Issue[];
  failures: unknown[];
  stale: boolean;
}

export async function readWorkInboxRuns(
  runtime: Pick<WorkbenchContext["runtime"], "requests" | "sessions">,
  signal: AbortSignal,
  previous?: InboxRuns,
): Promise<InboxRuns> {
  const unread = new Map<string, string | undefined>();
  for (const { request, title } of previous?.requests ?? [])
    unread.set(request.sessionId, title);
  for (const { sessionId, title } of previous?.issues ?? [])
    unread.set(sessionId, title);
  const issues: Issue[] = [];
  const active = new Map<
    string,
    { title: string; root: string | undefined; openRequests: number }
  >();
  const failures: unknown[] = [];
  let stale = false;
  try {
    await runtime.sessions
      .list({}, signal)
      .autoPagingEach(
        ({
          session,
          openRequests,
          activeRootId,
          lastRootId,
          lastRootOutcome,
        }) => {
          unread.delete(session.id);
          if (activeRootId || openRequests) {
            active.set(session.id, {
              title: session.title,
              root: activeRootId,
              openRequests,
            });
            return;
          }
          const state = runAttention(lastRootOutcome);
          if (state && lastRootId && lastRootOutcome)
            issues.push({
              id: lastRootId,
              sessionId: session.id,
              title: session.title,
              at: session.lastActivityAt,
              outcome: lastRootOutcome,
              state,
            });
        },
      );
    unread.clear();
  } catch (error) {
    signal.throwIfAborted();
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
  const requests = Array.from(pending.values(), (request) => ({
    request,
    title:
      active.get(request.sessionId)?.title ?? unread.get(request.sessionId),
  }));
  for (const { request } of requests) unread.delete(request.sessionId);
  for (const issue of previous?.issues ?? []) {
    if (!unread.has(issue.sessionId)) continue;
    issues.push(issue);
    stale = true;
  }
  return {
    requests,
    issues: issues.sort((a, b) => Date.parse(b.at) - Date.parse(a.at)),
    failures,
    stale,
  };
}
