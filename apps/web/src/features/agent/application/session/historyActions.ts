import { savedAttachment, type DraftPart } from "@/features/agent/public/contentBlock";
import { acrossConnections, lostConnection } from "@/features/agent/application/acrossConnections";
import type { AgentDependencies } from "@/features/agent/application/agentDependencies";
import {
  messageRowKey,
  selectOpeningUserMessage,
  type ObservedSession,
} from "@/features/agent/public/sessionView";
import { t } from "@/lib/i18n/index";
import type { RecoveredOpening, RollbackScope } from "@/features/agent/application/runtimeGateway";
import { cancelSessionRun } from "@/features/agent/application/run/runCommands";
import {
  selectCurrentRootRun,
  selectMessageHistory,
  type MessageHistory,
} from "@/features/agent/application/view/runTree";
import { awaitsEffectCheck } from "@/features/agent/application/view/unknownOutcomes";
import { synchronizeRewrittenSessionView } from "./synchronizeRewrittenSessionView";
import type { AgentSessionViewEntry } from "./sessionAccess";
import { ASYNC_OWNERSHIP_RETIRED, settleBeforeAbort } from "@/lib/asyncOwnership";
import type {
  AgentCommandOwner,
  HistoryRewrite,
} from "@/features/agent/application/agentCommandOwner";

type RollbackRefusal = { status: "unavailable" } | { status: "inFlight" };

type SessionRollbackResult = ({ status: "committed" } & RecoveredOpening) | RollbackRefusal;

/** Takes a message that the conversation no longer has. */
type HandBack = (input: DraftPart[], draftId?: string, acknowledge?: () => void) => void;

type MessageResendResult =
  | { status: "submitted" | "noInput" }
  | { status: "handedBack"; refusal?: { error: unknown } }
  | RollbackRefusal;

interface ActiveAgentConversation extends MessageHistory {
  session: ObservedSession;
}

export function activeAgentConversation(
  agentAccess: AgentDependencies,
): ActiveAgentConversation | null {
  const view = agentAccess.view.getCurrentView();
  if (!view.session) return null;
  return { session: view.session, ...selectMessageHistory(view) };
}

export function rollbackSessionFromMessage(
  agentAccess: AgentDependencies,
  sessionId: string,
  { id, runId }: { id: string; runId: string },
  restoreType: RollbackScope = "history",
  handBack?: HandBack,
): Promise<{ status: "committed" } | RollbackRefusal> {
  const rewrite = restoreType === "files" ? null : { runId, resending: null };
  return withSessionRollback(agentAccess, sessionId, rewrite, async (owner, source) => {
    const rollback = await rollbackBeforeRun(agentAccess, owner, source, runId, restoreType, {
      openingItemId: id,
      handoff: handBack !== undefined,
    });
    if (rollback.status !== "committed") return rollback;
    const { restoredHistoryId: restored, userInput, draftId, acknowledge } = rollback;
    if (userInput) handBack?.(userInput, draftId, acknowledge);
    const refreshed = await refreshAfterRollback(agentAccess, owner, sessionId, restored);
    if (refreshed && rewrite) {
      await owner.run((signal) =>
        restoredOnPage(agentAccess, sessionId, { restored, replaced: source.historyId }, signal),
      );
    }
    return { status: "committed" };
  });
}

/** Takes the conversation back to before a Run and sends its message again. */
export function resendRunMessage(
  agentAccess: AgentDependencies,
  sessionId: string,
  runId: string,
  {
    restoreType = "history",
    input,
    handBack,
  }: {
    restoreType?: RollbackScope;
    /** What it says now, if that has changed. */
    input?: DraftPart[];
    /** For a message that could not go out. */
    handBack: HandBack;
  },
): Promise<MessageResendResult> {
  const resend = async (
    owner: AgentCommandOwner,
    source: ObservedSession,
    resent: () => void,
  ): Promise<MessageResendResult> => {
    const messages = agentAccess.view.getSession(sessionId)?.view.messages ?? [];
    const message = selectOpeningUserMessage(messages, runId);
    const rollback = await rollbackBeforeRun(agentAccess, owner, source, runId, restoreType, {
      handoff: true,
    });
    if (rollback.status !== "committed") return rollback;
    const { restoredHistoryId, draftId, acknowledge } = rollback;
    const refreshed = await refreshAfterRollback(agentAccess, owner, sessionId, restoredHistoryId);
    owner.assertCurrent();
    const sending = input ? withSavedContents(input, rollback.userInput) : rollback.userInput;
    if (!sending) return { status: "noInput" };
    const handedBack = (refusal?: { error: unknown }): MessageResendResult => {
      handBack(sending, draftId, acknowledge);
      return { status: "handedBack", refusal };
    };
    const history = { restored: restoredHistoryId, replaced: source.historyId };
    const session =
      refreshed &&
      (await owner.run((signal) =>
        restoredOnPage(agentAccess, sessionId, history, signal, ({ actions }) => actions !== null),
      ));
    if (!session || !session.actions) return handedBack();
    const root = selectCurrentRootRun(session.view);
    if (root && root.status !== "finished") return handedBack();
    const { send } = session.actions;
    try {
      const sent = owner.run(() => send(sending, message && messageRowKey(message)));
      resent();
      const opening = await sent;
      const admission = opening?.status === "unknown" ? await opening.answered : opening;
      if (admission?.status !== "accepted") return handedBack();
    } catch (error) {
      owner.assertCurrent();
      return handedBack({ error });
    }
    acknowledge?.();
    return { status: "submitted" };
  };
  return withSessionRollback(agentAccess, sessionId, { runId, resending: { input } }, resend);
}

/** The digest identifies bytes. Several files can share them under different names and types. */
export function withSavedContents(input: DraftPart[], original: DraftPart[] = []): DraftPart[] {
  const bytes = new Map<string, string>();
  for (const saved of original) {
    if (saved.kind === "attachment" && saved.data !== undefined) {
      bytes.set(saved.content.sha256, saved.data);
    }
  }
  return input.map((part) => {
    if (part.kind !== "attachment" || part.data !== undefined) return part;
    const data = bytes.get(part.content.sha256);
    return data === undefined ? part : savedAttachment(part, data);
  });
}

/** The first thing to be seen of a Session on the page. Null once the reader has left it. */
async function seenOnPage<T>(
  { state, stops, view }: AgentDependencies,
  sessionId: string,
  signal: AbortSignal,
  look: (session: AgentSessionViewEntry) => T | undefined,
): Promise<T | null> {
  const { promise, resolve } = Promise.withResolvers<T | null>();
  const check = () => {
    const session = view.getSession(sessionId);
    const onPage = session && state.getActiveSessionId() === sessionId;
    const seen = onPage ? look(session) : null;
    if (seen !== undefined) resolve(seen);
  };
  const leave = [
    view.subscribeSessions(check),
    state.subscribeActiveSessionId(check),
    stops.subscribe(check),
  ];
  try {
    check();
    const seen = await settleBeforeAbort(promise, signal);
    return seen === ASYNC_OWNERSHIP_RETIRED ? null : seen;
  } finally {
    for (const stop of leave) {
      stop();
    }
  }
}

/** The Session once it shows its restored history, unless another client has rewritten that too. */
function restoredOnPage(
  agentAccess: AgentDependencies,
  sessionId: string,
  { restored, replaced }: { restored: string | undefined; replaced: string },
  signal: AbortSignal,
  ready: (session: AgentSessionViewEntry) => boolean = () => true,
): Promise<AgentSessionViewEntry | null> {
  return seenOnPage(agentAccess, sessionId, signal, (session) => {
    const historyId = session.view.session?.historyId;
    if (!historyId || historyId === replaced || !ready(session)) return undefined;
    return historyId === restored ? session : null;
  });
}

/**
 * Stops the turn under way, whose history can only be taken back once it has ended. False when
 * the reader left before that.
 */
async function endCurrentTurn(
  agentAccess: AgentDependencies,
  owner: AgentCommandOwner,
  sessionId: string,
): Promise<boolean> {
  const view = agentAccess.view.getSession(sessionId)?.view;
  const turn = view && selectCurrentRootRun(view);
  if (!turn || turn.status === "finished") return true;
  cancelSessionRun(agentAccess, { sessionId, runId: turn.id });
  const ended = await owner.run((signal) =>
    seenOnPage(agentAccess, sessionId, signal, (session) => {
      const run = session.view.runsById.get(turn.id);
      const stopping = run?.stopping || agentAccess.stops.isRequested(turn.id);
      // The Runtime tells why a turn that goes on cannot be taken back.
      return run && run.status !== "finished" && stopping ? undefined : true;
    }),
  );
  return ended !== null;
}

async function withSessionRollback<T>(
  agentAccess: AgentDependencies,
  sessionId: string,
  rewrite: HistoryRewrite | null,
  execute: (owner: AgentCommandOwner, source: ObservedSession, resent: () => void) => Promise<T>,
): Promise<T | RollbackRefusal> {
  const view = agentAccess.view.getSession(sessionId)?.view;
  if (!view?.session || awaitsEffectCheck(view)) return { status: "unavailable" };
  const source = view.session;
  const owner = agentAccess.commands.current();
  const lease = owner.beginSessionRollback(sessionId, rewrite);
  if (!lease) return { status: "inFlight" };
  try {
    const result = await execute(owner, source, lease.resent);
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
  source: ObservedSession,
  runId: string,
  restoreType: RollbackScope,
  { openingItemId, handoff }: { openingItemId?: string; handoff: boolean },
): Promise<SessionRollbackResult> {
  const { connection, runtime } = agentAccess;
  const { id: sessionId, historyId } = source;
  if (!(await endCurrentTurn(agentAccess, owner, sessionId))) return { status: "unavailable" };
  const result = await acrossConnections(connection, owner, async () => {
    const sent = runtime
      .pendingHistory(sessionId)
      .find(
        (action) =>
          action.kind === "rollback" &&
          action.historyId === historyId &&
          action.runId === runId &&
          action.scope === restoreType,
      );
    if (sent) return sent.recover();
    return runtime.rollbackSession({
      sessionId,
      historyId,
      runId,
      scope: restoreType,
      openingItemId,
      handoff,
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
