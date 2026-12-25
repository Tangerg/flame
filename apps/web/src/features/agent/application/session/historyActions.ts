import type { DraftPart } from "@/features/agent/public/contentBlock";
import { acrossConnections, lostConnection } from "@/features/agent/application/acrossConnections";
import { type AgentDependencies } from "@/features/agent/application/agentDependencies";
import {
  messageRowKey,
  selectOpeningUserMessage,
  type Message,
} from "@/features/agent/public/sessionView";
import { t } from "@/lib/i18n/index";
import {
  type RecoveredOpening,
  type RollbackScope,
} from "@/features/agent/application/runtimeGateway";

import {
  selectCurrentRootRun,
  selectRootNarrativeMessages,
} from "@/features/agent/application/view/runTree";
import { synchronizeRewrittenSessionView } from "@/features/agent/application/session/synchronizeRewrittenSessionView";
import { type AgentSessionViewEntry } from "@/features/agent/application/session/sessionAccess";
import { ASYNC_OWNERSHIP_RETIRED, settleBeforeAbort } from "@/lib/asyncOwnership";
import {
  type AgentCommandOwner,
  type HistoryRewrite,
} from "@/features/agent/application/agentCommandOwner";

type RollbackRefusal = { status: "unavailable" } | { status: "inFlight" };

type SessionRollbackResult = ({ status: "committed" } & RecoveredOpening) | RollbackRefusal;

type SessionRegenerationResult =
  | { status: "submitted" | "noInput" }
  | {
      status: "notReady";
      draftId?: string;
      acknowledge?: () => void;
      userInput: DraftPart[];
      refusal?: { error: unknown };
    }
  | RollbackRefusal;

interface ActiveAgentConversation {
  sessionId: string;
  messages: Message[];
}

export function activeAgentConversation(
  agentAccess: AgentDependencies,
): ActiveAgentConversation | null {
  const sessionId = agentAccess.state.getActiveSessionId();
  if (!sessionId) return null;
  return {
    sessionId,
    messages: selectRootNarrativeMessages(agentAccess.view.getCurrentView()),
  };
}

export function rollbackSessionFromMessage(
  agentAccess: AgentDependencies,
  sessionId: string,
  { id, runId }: { id: string; runId: string },
  restoreType: RollbackScope = "history",
  handoff = true,
) {
  const rewrite = restoreType === "files" ? null : { runId, resending: false };
  return withSessionRollback(agentAccess, sessionId, rewrite, async (owner) => {
    const replaced = agentAccess.view.getSession(sessionId)?.view.historyId ?? null;
    const rollback = await rollbackBeforeRun(
      agentAccess,
      owner,
      sessionId,
      runId,
      restoreType,
      id,
      handoff,
    );
    if (rollback.status !== "committed") return rollback;
    const { restoredHistoryId: restored, ...opening } = rollback;
    const refreshed = await refreshAfterRollback(agentAccess, owner, sessionId, restored);
    if (refreshed && rewrite)
      await owner.run((signal) =>
        restoredOnPage(agentAccess, sessionId, { restored, replaced }, signal),
      );
    return opening;
  });
}

export function regenerateSessionRun(
  agentAccess: AgentDependencies,
  sessionId: string,
  runId: string,
  restoreType: RollbackScope = "history",
): Promise<SessionRegenerationResult> {
  const resend = async (
    owner: AgentCommandOwner,
    resent: () => void,
  ): Promise<SessionRegenerationResult> => {
    const { messages = [], historyId: replaced = null } =
      agentAccess.view.getSession(sessionId)?.view ?? {};
    const message = selectOpeningUserMessage(messages, runId);
    const rollback = await rollbackBeforeRun(agentAccess, owner, sessionId, runId, restoreType);
    if (rollback.status !== "committed") return rollback;
    const { restoredHistoryId, userInput } = rollback;
    const refreshed = await refreshAfterRollback(agentAccess, owner, sessionId, restoredHistoryId);
    owner.assertCurrent();
    if (!userInput) return { status: "noInput" };
    const unsent = {
      status: "notReady",
      userInput,
      draftId: rollback.draftId,
      acknowledge: rollback.acknowledge,
    } as const;
    const history = { restored: restoredHistoryId, replaced };
    const session =
      refreshed &&
      (await owner.run((signal) =>
        restoredOnPage(agentAccess, sessionId, history, signal, ({ actions }) => actions !== null),
      ));
    if (!session || !session.actions) return unsent;
    const root = selectCurrentRootRun(session.view);
    if (root && root.status !== "finished") return unsent;
    const { send } = session.actions;
    try {
      const sent = owner.run(() => send(userInput, message && messageRowKey(message)));
      resent();
      const opening = await sent;
      if (opening?.status === "unknown") await opening.answered;
      else if (opening?.status !== "accepted") return unsent;
    } catch (error) {
      owner.assertCurrent();
      return { ...unsent, refusal: { error } };
    }
    rollback.acknowledge?.();
    return { status: "submitted" };
  };
  return withSessionRollback(agentAccess, sessionId, { runId, resending: true }, resend);
}

/**
 * The Session once it shows its restored history. Null when that is not coming any more: the
 * reader has left the page, or another client has rewritten the history as well.
 */
async function restoredOnPage(
  { state, view }: AgentDependencies,
  sessionId: string,
  history: { restored: string | undefined; replaced: string | null },
  signal: AbortSignal,
  ready: (session: AgentSessionViewEntry) => boolean = () => true,
): Promise<AgentSessionViewEntry | null> {
  const { promise, resolve } = Promise.withResolvers<AgentSessionViewEntry | null>();
  const check = () => {
    const session = view.getSession(sessionId);
    if (!session || state.getActiveSessionId() !== sessionId) return resolve(null);
    const { historyId } = session.view;
    if (!historyId || historyId === history.replaced || !ready(session)) return;
    resolve(historyId === history.restored ? session : null);
  };
  const leave = [view.subscribeSessions(check), state.subscribeActiveSessionId(check)];
  try {
    check();
    const session = await settleBeforeAbort(promise, signal);
    return session === ASYNC_OWNERSHIP_RETIRED ? null : session;
  } finally {
    for (const stop of leave) stop();
  }
}

async function withSessionRollback<T>(
  agentAccess: AgentDependencies,
  sessionId: string,
  rewrite: HistoryRewrite | null,
  execute: (owner: AgentCommandOwner, resent: () => void) => Promise<T>,
): Promise<T | RollbackRefusal> {
  const owner = agentAccess.commands.current();
  const lease = owner.beginSessionRollback(sessionId, rewrite);
  if (!lease) return { status: "inFlight" };
  try {
    const result = await execute(owner, lease.resent);
    owner.assertCurrent();
    return result;
  } catch (error) {
    if (!lease.isCurrent()) return { status: "unavailable" };
    throw error;
  } finally {
    lease.release();
  }
}

async function rollbackBeforeRun(
  agentAccess: AgentDependencies,
  owner: AgentCommandOwner,
  sessionId: string,
  runId: string,
  restoreType: RollbackScope,
  openingItemId?: string,
  handoff = true,
): Promise<SessionRollbackResult> {
  const { connection, runtime, view } = agentAccess;
  const historyId = view.getSession(sessionId)?.view.historyId ?? undefined;
  const result = await acrossConnections(connection, owner, async () => {
    const sent = runtime
      .pendingHistory(sessionId)
      .find((action) => action.kind === "rollback" && action.runId === runId);
    if (sent?.kind === "rollback" && sent.scope === restoreType) return sent.recover();
    return runtime.rollbackSession({
      sessionId,
      historyId,
      runId,
      scope: restoreType,
      openingItemId,
      handoff: handoff && restoreType !== "files",
    });
  });
  owner.assertCurrent();
  if (!result) return { status: "unavailable" };
  return { status: "committed", ...result };
}

export async function refreshAfterRollback(
  agentAccess: AgentDependencies,
  owner: AgentCommandOwner,
  sessionId: string,
  restoredHistoryId: string | undefined,
): Promise<boolean> {
  const { connection } = agentAccess;
  const generation = connection.connectionGeneration();
  try {
    return await owner.run(() =>
      synchronizeRewrittenSessionView(agentAccess, sessionId, restoredHistoryId),
    );
  } catch (error) {
    if (owner.isCurrent()) {
      // The next connection reads the Session anew.
      if (lostConnection(connection, generation, error)) return true;
      console.error("[session] rollback view could not be refreshed:", error);
      agentAccess.notifications.notify("error", t("agent.synchronizationIncomplete"), {
        source: "session",
      });
    }
    return false;
  }
}
