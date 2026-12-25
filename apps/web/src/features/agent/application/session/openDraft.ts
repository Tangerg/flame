import { isErrorType } from "@flame/runtime-client";
import type { SessionModel } from "@flame/runtime-client/wire";
import { lostConnection } from "@/features/agent/application/acrossConnections";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import { reportSessionError } from "@/features/agent/application/session/reportSessionError";
import { type AgentSessionViewPort } from "@/features/agent/application/session/sessionAccess";
import { rememberAgentSession } from "@/features/agent/application/session/sessionQueries";
import { ASYNC_OWNERSHIP_RETIRED, settleBeforeAbort } from "@/lib/asyncOwnership";
import { replaceCachedRead } from "@/lib/queryClient";

export interface OpenedDraft {
  readonly sessionId: string;
  /** Turns the page from the draft to its Session. False once the reader has left the draft. */
  show(): boolean;
}

interface DraftDestination {
  workspaceId: string;
  projectId?: string;
  model?: SessionModel;
}

async function firstViewCommitted(
  view: AgentSessionViewPort,
  sessionId: string,
  signal: AbortSignal,
): Promise<boolean> {
  const bound = Promise.withResolvers<void>();
  const check = () => {
    if (view.getSession(sessionId)?.synchronize) bound.resolve();
  };
  const stop = view.subscribeSessions(check);
  try {
    check();
    if ((await settleBeforeAbort(bound.promise, signal)) === ASYNC_OWNERSHIP_RETIRED) return false;
  } finally {
    stop();
  }
  return (await view.getSession(sessionId)?.synchronize?.("after-live")) ?? false;
}

/**
 * The first message turns the draft into a Session. The Session is prepared behind the draft, so
 * the page changes once, with the message already on it. An unused Session stays blank and out of
 * every list, so a failed attempt can simply be repeated. "interrupted" when nothing but a lost
 * connection stood in the way.
 */
export async function openDraft(
  { commands, connection, notifications, runtime, state, view }: AgentDependencies,
  destination: DraftDestination,
  // False when nothing is left to send.
  opened: (draft: OpenedDraft) => boolean,
): Promise<"settled" | "interrupted"> {
  const owner = commands.current();
  const opening = state.beginDraftOpening();
  if (!opening) return "settled";
  const generation = connection.connectionGeneration();
  let unused: string | undefined;
  try {
    const session = await owner.run(() => runtime.createSession(destination));
    const sessionId = session.id;
    unused = sessionId;
    rememberAgentSession(session);
    opening.prepare(sessionId);
    if (!(await owner.run((signal) => firstViewCommitted(view, sessionId, signal))))
      throw new Error("the new Session could not be read");
    if (opened({ sessionId, show: () => opening.show() })) unused = undefined;
  } catch (error) {
    if (!owner.isCurrent()) return "settled";
    if (lostConnection(connection, generation, error)) return "interrupted";
    // The draft goes on without a folder that is gone, so it asks for another one.
    if (isErrorType(error, "workspace_unavailable")) {
      state.setDraftPlace({ projectId: destination.projectId });
      void replaceCachedRead();
    }
    reportSessionError(notifications, "create", error);
  } finally {
    if (unused) state.closeSession(unused);
    opening.release();
  }
  return "settled";
}
