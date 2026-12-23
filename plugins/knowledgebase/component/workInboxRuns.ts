import { failureText, type WorkbenchContext } from "@flame/component-sdk";
import { asSessionId, RpcError } from "@flame/runtime-client";
import type { Request, Run } from "@flame/runtime-client/wire";

export function runAttention(status: string, outcome?: string) {
  if (status === "waiting") return "inboxWaiting";
  switch (outcome) {
    case "failed":
      return "inboxFailed";
    case "timedOut":
      return "inboxTimedOut";
    case "lost":
      return "inboxLost";
  }
}

export function workInboxAttention(run: Run) {
  return run.outcome?.unresolved.length
    ? "inboxUnconfirmed"
    : runAttention(run.status, run.outcome?.kind);
}

export async function readWorkInboxRuns(
  runtime: Pick<WorkbenchContext["runtime"], "requests" | "runs" | "sessions">,
  signal: AbortSignal,
) {
  const pending: Request[] = [];
  const issues: {
    run: Run;
    state: NonNullable<ReturnType<typeof workInboxAttention>>;
  }[] = [];
  const checked = await Promise.allSettled([
    runtime.requests.list(undefined, signal).autoPagingEach((request) => {
      pending.push(request);
    }),
    runtime.runs
      .list({ status: ["finished"] }, signal)
      .autoPagingEach((run) => {
        const state = workInboxAttention(run);
        if (state) issues.push({ run, state });
      }),
  ]);
  signal.throwIfAborted();
  const failures = new Set(
    checked.flatMap((result) =>
      result.status === "rejected" ? [failureText(result.reason)] : [],
    ),
  );

  const sessionIds = new Set([
    ...pending.map(({ sessionId }) => sessionId),
    ...issues.map(({ run }) => run.sessionId),
  ]);
  const titles = new Map<string, string>();
  for (const id of sessionIds) {
    try {
      const session = await runtime.sessions.get(asSessionId(id), signal);
      if (session.card.session.title)
        titles.set(id, session.card.session.title);
    } catch (error) {
      signal.throwIfAborted();
      if (!(error instanceof RpcError && error.data.code === "not_found"))
        failures.add(failureText(error));
    }
  }
  return {
    requests: pending.map((request) => ({
      sessionId: request.sessionId,
      title: titles.get(request.sessionId) ?? request.sessionId,
      childRunId: request.runId === request.rootRunId ? null : request.runId,
      request,
    })),
    issues: issues.map(({ run, state }) => ({
      run,
      state,
      title: titles.get(run.sessionId),
    })),
    failures: [...failures],
  };
}
