import {
  type ComposerAccess,
  type ComposerDraftRecovery,
} from "@/features/composer/public/composer";
import { type MessageDraft } from "@/features/composer/public/draftEditor";
import { type AgentAccess } from "@/features/agent/public/agent";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { type Message } from "@/features/agent/public/sessionView";
import { t } from "@/lib/i18n/index";
import { type NotificationFeed } from "@/features/notifications/public/notifications";
import { rpcErrorText } from "@/lib/rpcErrors";

import { type RollbackScope } from "@/features/agent/public/session";
import {
  canEditMessage,
  canForkMessage,
  canRollbackMessage,
  canRegenerateMessage,
} from "@/features/chat/message-actions/application/messageActionAvailability";
export type { RollbackScope };

function reportRollbackError(notifications: NotificationFeed, err: unknown): void {
  const copy = rpcErrorText(err);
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
  void resendRun(
    notifications,
    agentAccess,
    composerAccess,
    conversation.session.id,
    msg.runId,
    opts,
  );
}

/** Sends a message again with what it says now, in place of all that followed it. */
export async function resendEditedMessage(
  notifications: NotificationFeed,
  agentAccess: AgentAccess,
  composerAccess: ComposerAccess,
  msg: Message,
  { draft, restoresFiles }: MessageDraft,
): Promise<void> {
  const conversation = agentAccess.activeAgentConversation();
  if (!conversation || !canEditMessage(msg, conversation.messages)) return;
  const { id: sessionId } = conversation.session;
  const gone = await resendRun(notifications, agentAccess, composerAccess, sessionId, msg.runId, {
    restoreFiles: restoresFiles,
    input: draft.toInput(),
  });
  // A message still in its place keeps what was made of it.
  if (gone) composerAccess.messageDrafts.discard(msg.id);
}

/**
 * Takes the conversation back to before a Run and sends its message again. False when the
 * conversation is still what it was.
 */
export async function resendRun(
  notifications: NotificationFeed,
  agentAccess: AgentAccess,
  composerAccess: ComposerAccess,
  sessionId: string,
  runId: string,
  { restoreFiles, input }: RollbackActionOptions & { input?: DraftPart[] } = {},
): Promise<boolean> {
  const handBack = composerAccess.captureDraftRecovery(sessionId);
  // The reply leaves the page along with the button that has the focus.
  composerAccess.focus();
  try {
    const result = await agentAccess.resendRunMessage(sessionId, runId, {
      restoreType: restoreFiles ? "historyAndFiles" : "history",
      input,
      handBack,
    });
    switch (result.status) {
      case "handedBack":
        notifications.notify(
          result.refusal ? "error" : "info",
          (result.refusal && rpcErrorText(result.refusal.error)) ??
            t("session.regenerate.notReady"),
          { source: "session" },
        );
        return true;
      case "noInput":
        notifications.notify("info", t("session.regenerate.noInput"), { source: "session" });
        return true;
      case "submitted":
        return true;
      default:
        return false;
    }
  } catch (error) {
    reportRollbackError(notifications, error);
    return false;
  }
}

export function restoreCheckpoint(
  notifications: NotificationFeed,
  agentAccess: AgentAccess,
  composerAccess: ComposerAccess,
  msg: Message,
  restoreType: RollbackScope,
): void {
  const conversation = agentAccess.activeAgentConversation();
  if (!conversation || !canRollbackMessage(msg, conversation.messages)) return;
  const { id: sessionId } = conversation.session;
  let handBack: ComposerDraftRecovery | undefined;
  if (restoreType !== "files") {
    if (!composerAccess.hasInput()) handBack = composerAccess.captureDraftRecovery(sessionId);
    // The menu that has the focus leaves the page along with the message.
    composerAccess.focus();
  }
  void agentAccess
    .rollbackSessionFromMessage(sessionId, msg, restoreType, handBack)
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
  if (!conversation || !canForkMessage(msg, conversation.messages)) return;
  void agentAccess.forkAgentSession(conversation.session, msg.runId);
}
