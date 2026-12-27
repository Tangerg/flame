import * as stylex from "@stylexjs/stylex";
import { useMemo, useState, useSyncExternalStore } from "react";
import { Button, vocab } from "@flame/ui";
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
import { AgentTrayNotice, AgentTrayNotices } from "@/ui/agent/index";
import { Icon } from "@/ui/index";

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

function UnfinishedHistory({ sessionId }: { sessionId: string }) {
  const t = useT();
  const agent = useAgent();
  const composer = useComposer();
  const { messages } = useNotifications();
  const [recovering, setRecovering] = useState<UnfinishedOperation>();
  const read = useMemo(() => {
    const list = () => agent.pendingHistory(sessionId);
    let pending: UnfinishedOperation[] | undefined;
    let failure: { error: unknown } | undefined;
    return {
      subscribe(notify: () => void) {
        // The journal can change between the first render and subscription.
        pending = undefined;
        failure = undefined;
        return agent.subscribePending(() => {
          pending = undefined;
          failure = undefined;
          notify();
        });
      },
      snapshot() {
        if (failure) return failure;
        try {
          return (pending ??= list());
        } catch (error) {
          return (failure = { error });
        }
      },
    };
  }, [agent, sessionId]);
  const pending = useSyncExternalStore(read.subscribe, read.snapshot);
  const unfinished = "error" in pending ? [] : [...pending];
  if (recovering && !unfinished.some(({ key }) => key === recovering.key))
    unfinished.unshift(recovering);
  // A message handed back counts as unfinished until the draft that took it is saved.
  const lasting = useHeld(unfinished.length > 0, WORTH_SAYING_MS);
  const mark = <Icon name="alert" size="sm" className={stylex.props(vocab.hold).className} />;
  if ("error" in pending)
    return (
      <AgentTrayNotice shown mark={mark}>
        {rpcErrorText(pending.error) ?? t("session.unfinished.unreadable")}
      </AgentTrayNotice>
    );

  const recover = async (operation: UnfinishedOperation) => {
    setRecovering(operation);
    try {
      const deliver = composer.captureDraftRecovery(sessionId);
      const { userInput, openingItemId, draftId, acknowledge, forkedId } =
        await operation.recover();
      if (userInput) {
        const edited = openingItemId && composer.messageDrafts.discard(openingItemId);
        const input = edited ? withSavedContents(edited.toInput(), userInput) : userInput;
        if (!deliver(input, draftId, acknowledge))
          messages.notify("info", t("session.unfinished.draftKept"));
        else if (agent.getActiveSessionId() === sessionId) composer.focus();
      } else if (!forkedId) messages.notify("info", t("session.regenerate.noInput"));
    } catch (error) {
      messages.notify("error", rpcErrorText(error) ?? t("session.unfinished.failed"));
    } finally {
      setRecovering(undefined);
    }
  };

  const notices = unfinished.map((operation) => ({
    id: operation.key,
    mark,
    action: (
      <Button
        size="sm"
        variant="ghost"
        isPending={recovering?.key === operation.key}
        disabled={recovering !== undefined && recovering.key !== operation.key}
        onClick={() => void recover(operation)}
      >
        {t(
          operation.kind === "fork" ? "session.unfinished.checkCopy" : "session.unfinished.resume",
        )}
      </Button>
    ),
    children: t(
      operation.kind === "rollback"
        ? "session.unfinished.rollback"
        : operation.newTask
          ? "session.unfinished.worktree"
          : "session.unfinished.fork",
    ),
  }));
  return <AgentTrayNotices notices={lasting ? notices : []} />;
}
