import { useMemo, useState, useSyncExternalStore } from "react";
import { NoticeTray } from "@flame/ui";
import { useAgent, type AgentAccess } from "@/features/agent/public/agent";
import { withSavedContents } from "@/features/agent/public/input";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntimeProcess } from "@/features/connection/public/runtime";
import {
  useRuntimeCommandsAvailable,
  WORTH_SAYING_MS,
} from "@/features/connection/public/serviceStatus";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useT } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";
import { useHeld } from "@/lib/useHeld";

type UnfinishedOperation = ReturnType<AgentAccess["pendingHistory"]>[number];

/** A rollback or fork that a closed window or a lost connection left unfinished. */
export function UnfinishedHistoryRows() {
  const sessionId = useActiveSessionId();
  const process = useRuntimeProcess();
  const available = useRuntimeCommandsAvailable();
  const draftLoading = useComposer().useDraftLoading();
  if (!sessionId || !process || !available || draftLoading) return null;
  return (
    <UnfinishedHistory
      key={JSON.stringify([process.storeNamespace, process.id, sessionId])}
      sessionId={sessionId}
    />
  );
}

/** What a session has left unfinished, read again only once the journal has changed. */
function unfinishedIn(agent: AgentAccess, sessionId: string) {
  let read: UnfinishedOperation[] | { error: unknown } | undefined;
  return {
    subscribe(notify: () => void) {
      // The journal can change between the first render and subscription.
      read = undefined;
      return agent.subscribePending(() => {
        read = undefined;
        notify();
      });
    },
    snapshot() {
      if (read) return read;
      try {
        read = agent.pendingHistory(sessionId);
      } catch (error) {
        read = { error };
      }
      return read;
    },
  };
}

function UnfinishedHistory({ sessionId }: { sessionId: string }) {
  const t = useT();
  const agent = useAgent();
  const composer = useComposer();
  const { messages } = useNotifications();
  const [recovering, setRecovering] = useState<UnfinishedOperation>();
  const history = useMemo(() => unfinishedIn(agent, sessionId), [agent, sessionId]);
  const pending = useSyncExternalStore(history.subscribe, history.snapshot);
  const unfinished = "error" in pending ? [] : [...pending];
  if (recovering && !unfinished.some(({ key }) => key === recovering.key)) {
    unfinished.unshift(recovering);
  }
  // A message handed back counts as unfinished until the draft that took it is saved.
  const lasting = useHeld(unfinished.length > 0, WORTH_SAYING_MS);
  if ("error" in pending) {
    return (
      <NoticeTray.Item>
        {rpcErrorText(t, pending.error) ?? t("session.unfinished.unreadable")}
      </NoticeTray.Item>
    );
  }

  const takeBack = async (operation: UnfinishedOperation) => {
    const deliver = composer.captureDraftRecovery(sessionId);
    const { userInput, openingItemId, draftId, acknowledge, forkedId } = await operation.recover();
    if (userInput) {
      const edited = openingItemId && composer.messageDrafts.discard(openingItemId);
      const input = edited ? withSavedContents(edited.toInput(), userInput) : userInput;
      if (!deliver(input, draftId, acknowledge)) {
        messages.notify("info", t("session.unfinished.draftKept"));
      } else if (agent.getActiveSessionId() === sessionId) {
        composer.focus();
      }
    } else if (!forkedId) {
      messages.notify("info", t("session.regenerate.noInput"));
    }
  };
  const recover = (operation: UnfinishedOperation) => {
    setRecovering(operation);
    void takeBack(operation)
      .catch((error: unknown) => {
        messages.notify("error", rpcErrorText(t, error) ?? t("session.unfinished.failed"));
      })
      .finally(() => setRecovering(undefined));
  };

  const notices = unfinished.map((operation) => ({
    id: operation.key,
    action: {
      label: t(
        operation.kind === "fork" ? "session.unfinished.checkCopy" : "session.unfinished.resume",
      ),
      isPending: recovering?.key === operation.key,
      disabled: recovering !== undefined && recovering.key !== operation.key,
      onClick: () => recover(operation),
    },
    message: t(
      operation.kind === "rollback"
        ? "session.unfinished.rollback"
        : operation.newTask
          ? "session.unfinished.worktree"
          : "session.unfinished.fork",
    ),
  }));
  return <NoticeTray.List items={lasting ? notices : []} />;
}
