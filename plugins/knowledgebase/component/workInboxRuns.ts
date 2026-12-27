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
  title: string;
  at: string;
  outcome: Outcome;
  state: NonNullable<ReturnType<typeof runAttention>>;
}

export async function readWorkInboxRuns(
  runtime: Pick<WorkbenchContext["runtime"], "requests" | "sessions">,
  signal: AbortSignal,
) {
  const issues: Issue[] = [];
  const titles = new Map<string, string>();
  const failures: unknown[] = [];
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
          // A child may be waiting even when its root has no requests of its own.
          if (activeRootId || openRequests) {
            titles.set(session.id, session.title);
            return;
          }
          const state = runAttention(lastRootOutcome);
          if (state && lastRootId && lastRootOutcome)
            issues.push({
              id: lastRootId,
              title: session.title,
              at: session.lastActivityAt,
              outcome: lastRootOutcome,
              state,
            });
        },
      );
  } catch (error) {
    signal.throwIfAborted();
    failures.push(error);
  }
  const pending: Request[] = [];
  if (titles.size || failures.length) {
    try {
      await runtime.requests
        .list(undefined, signal)
        .autoPagingEach((request) => {
          pending.push(request);
        });
    } catch (error) {
      signal.throwIfAborted();
      failures.push(error);
    }
  }
  return {
    requests: pending.map((request) => ({
      title: titles.get(request.sessionId),
      request,
    })),
    issues: issues.sort((a, b) => Date.parse(b.at) - Date.parse(a.at)),
    failures,
  };
}
