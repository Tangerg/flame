import type { DraftPart } from "@/features/agent/public/contentBlock";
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
import { type AgentCommandOwner } from "@/features/agent/application/agentCommandOwner";

type RollbackRefusal = { status: "unavailable" } | { status: "inFlight" };

type SessionRollbackResult = ({ status: "committed" } & RecoveredOpening) | RollbackRefusal;

type SessionRegenerationResult =
  | { status: "submitted" | "noInput" | "unknown" }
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
  return withSessionRollback(agentAccess, sessionId, async (owner) => {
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
    const { restoredHistoryId, ...opening } = rollback;
    void refreshAfterRollback(agentAccess, owner, sessionId, restoredHistoryId);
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
    const { messages = [] } = agentAccess.view.getSession(sessionId)?.view ?? {};
    const message = selectOpeningUserMessage(messages, runId);
    const rollback = await rollbackBeforeRun(agentAccess, owner, sessionId, runId, restoreType);
    if (rollback.status !== "committed") return rollback;
    const refreshed = await refreshAfterRollback(
      agentAccess,
      owner,
      sessionId,
      rollback.restoredHistoryId,
    );
    owner.assertCurrent();
    const { userInput } = rollback;
    if (!userInput) return { status: "noInput" };
    const unsent = {
      status: "notReady",
      userInput,
      draftId: rollback.draftId,
      acknowledge: rollback.acknowledge,
    } as const;
    const session = agentAccess.view.getSession(sessionId);
    if (!refreshed || !session?.actions || session.view.historyId !== rollback.restoredHistoryId)
      return unsent;
    const root = selectCurrentRootRun(session.view);
    if (root && root.status !== "finished") return unsent;
    const send = session.actions.send;
    try {
      const sent = owner.run(() => send(userInput, message && messageRowKey(message)));
      resent();
      const opening = await sent;
      if (opening?.status === "unknown") return { status: "unknown" };
      if (opening?.status !== "accepted") return unsent;
    } catch (error) {
      owner.assertCurrent();
      return { ...unsent, refusal: { error } };
    }
    rollback.acknowledge?.();
    return { status: "submitted" };
  };
  return withSessionRollback<SessionRegenerationResult>(agentAccess, sessionId, resend, runId);
}

async function withSessionRollback<T>(
  agentAccess: AgentDependencies,
  sessionId: string,
  execute: (owner: AgentCommandOwner, resent: () => void) => Promise<T>,
  resendingRunId?: string,
): Promise<T | RollbackRefusal> {
  const owner = agentAccess.commands.current();
  const lease = owner.beginSessionRollback(sessionId, resendingRunId);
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
  const historyId = agentAccess.view.getSession(sessionId)?.view.historyId ?? undefined;
  const result = await owner.run(() =>
    agentAccess.runtime.rollbackSession({
      sessionId,
      historyId,
      runId,
      scope: restoreType,
      openingItemId,
      handoff: handoff && restoreType !== "files",
    }),
  );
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
  try {
    return await owner.run(() =>
      synchronizeRewrittenSessionView(agentAccess, sessionId, restoredHistoryId),
    );
  } catch (error) {
    if (owner.isCurrent()) {
      console.error("[session] rollback view could not be refreshed:", error);
      agentAccess.notifications.notify("error", t("agent.synchronizationIncomplete"), {
        source: "session",
      });
    }
    return false;
  }
}
