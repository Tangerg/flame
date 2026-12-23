import { type ComposerAccess } from "@/features/composer/public/composer";
import { type AgentAccess } from "@/features/agent/public/agent";
import { type Message } from "@/features/agent/public/sessionView";
import { t } from "@/lib/i18n/index";
import { type NotificationFeed } from "@/features/notifications/public/notifications";
import { describeRpcError } from "@/lib/rpcErrors";

import type {
  AgentSessionSummary,
  CreateSessionOptions,
  RollbackScope,
} from "@/features/agent/public/session";
import { focusComposer } from "@/features/composer/public/focus";
import { type RequestDraftReplacementConfirmation } from "@/features/composer/public/draft";
import {
  messageDraftContent,
  messageHasDraftContent,
} from "@/features/chat/message-actions/application/messageActionContent";
import {
  canEditMessage,
  canForkMessage,
  canRollbackMessage,
  canRegenerateMessage,
} from "@/features/chat/message-actions/application/messageActionAvailability";
export type { RollbackScope };

function reportRollbackError(notifications: NotificationFeed, err: unknown): void {
  const copy = describeRpcError(err);
  if (!copy) console.error("[message] rollback failed:", err);
  notifications.notify("error", copy ?? t("session.error.rollback"), { source: "session" });
}

interface RollbackActionOptions {
  restoreFiles?: boolean;
}

export function regenerateMessage(
  notifications: NotificationFeed,
  agentAccess: AgentAccess,
  composerAccess: ComposerAccess,
  msg: Message,
  opts?: RollbackActionOptions,
): void {
  const conversation = agentAccess.activeAgentConversation();
  if (!conversation || !canRegenerateMessage(msg, conversation.messages)) return;
  const recoverDraft = composerAccess.captureDraftRecovery(conversation.sessionId);
  void agentAccess
    .regenerateSessionRun(
      conversation.sessionId,
      msg.runId,
      opts?.restoreFiles ? "historyAndFiles" : "history",
    )
    .then((result) => {
      if (result.status === "notReady") {
        recoverDraft(result.userInput, result.draftId, result.acknowledge);
        const copy = result.refusal && describeRpcError(result.refusal.error);
        notifications.notify(
          result.refusal ? "error" : "info",
          copy ?? t("session.regenerate.notReady"),
          {
            source: "session",
          },
        );
      } else if (result.status === "unknown") {
        notifications.notify("info", t("agent.command.unknown"), { source: "session" });
      } else if (result.status === "noInput") {
        notifications.notify("info", t("session.regenerate.noInput"), {
          source: "session",
        });
      }
    })
    .catch((error) => reportRollbackError(notifications, error));
}

export function editMessageInComposer(
  composerAccess: ComposerAccess,
  msg: Message,
  requestConfirmation: RequestDraftReplacementConfirmation,
): void {
  if (!messageHasDraftContent(msg)) return;
  composerAccess.replaceDraft(messageDraftContent(msg), requestConfirmation);
}

export function newSessionForMessage(
  composer: ComposerAccess,
  message: Message,
  session: AgentSessionSummary | undefined,
): CreateSessionOptions | undefined {
  if (
    session?.workspace.availability !== "available" ||
    !session.workspace.id ||
    !canEditMessage(message)
  )
    return;
  return {
    workspaceId: session.workspace.id,
    projectId: session.projectId,
    model: session.defaults?.model,
    failureTarget: "caller",
    // Selection admits the new session to the composer. Restoring sooner
    // would discard the message as a write to an unknown destination.
    afterSelect(target) {
      if (!composer.captureDraftRecovery(target)(messageDraftContent(message)))
        throw new Error("The destination draft is no longer available");
      focusComposer(composer);
    },
  };
}

export type HistoryEditScope = Exclude<RollbackScope, "files">;

export function editAndRerunMessage(
  notifications: NotificationFeed,
  agentAccess: AgentAccess,
  composerAccess: ComposerAccess,
  msg: Message,
  restoreType: HistoryEditScope,
  requestConfirmation: (restoreType: HistoryEditScope, apply: () => boolean) => void,
): void {
  const conversation = agentAccess.activeAgentConversation();
  if (!conversation || !canEditMessage(msg) || !canRollbackMessage(msg, conversation.messages)) {
    return;
  }
  const { sessionId } = conversation;
  const target = { id: msg.id, runId: msg.runId };
  composerAccess.beginDraftRecovery(
    sessionId,
    (apply) => requestConfirmation(restoreType, apply),
    (recoverDraft) => {
      const active = agentAccess.activeAgentConversation();
      if (active?.sessionId !== sessionId || !canRollbackMessage(msg, active.messages))
        return false;
      void agentAccess
        .rollbackSessionFromMessage(sessionId, target, restoreType)
        .then((rollback) => {
          if (rollback.status !== "committed") return;
          if (!rollback.userInput) {
            notifications.notify("info", t("session.regenerate.noInput"), { source: "session" });
            return;
          }
          if (!recoverDraft(rollback.userInput, rollback.draftId, rollback.acknowledge)) {
            notifications.notify("info", t("session.editRerun.draftRetained"), {
              source: "session",
            });
          }
        })
        .catch((error) => reportRollbackError(notifications, error));
      return true;
    },
  );
}

export function restoreCheckpoint(
  notifications: NotificationFeed,
  agentAccess: AgentAccess,
  msg: Message,
  restoreType: RollbackScope,
): void {
  const conversation = agentAccess.activeAgentConversation();
  if (!conversation || !canRollbackMessage(msg, conversation.messages)) return;
  void agentAccess
    .rollbackSessionFromMessage(conversation.sessionId, msg, restoreType, false)
    .then((rollback) => {
      if (rollback.status === "committed") {
        notifications.notify("info", restoreCopy(restoreType), { source: "session" });
      }
    })
    .catch((error) => reportRollbackError(notifications, error));
}

function restoreCopy(restoreType: RollbackScope): string {
  switch (restoreType) {
    case "files":
      return t("session.restore.files");
    case "historyAndFiles":
      return t("session.restore.both");
    default:
      return t("session.restore.history");
  }
}

export function forkFromMessage(agentAccess: AgentAccess, msg: Message): void {
  const conversation = agentAccess.activeAgentConversation();
  if (!conversation || !canForkMessage(msg)) return;
  void agentAccess.forkAgentSession(conversation.sessionId, msg.runId);
}
