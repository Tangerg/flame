import * as stylex from "@stylexjs/stylex";
import { useMemo, useState, useSyncExternalStore } from "react";
import { Button, vocab } from "@flame/ui";
import { useAgent } from "@/features/agent/public/agent";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntimeProcess } from "@/features/connection/public/runtime";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useT } from "@/lib/i18n/index";
import { rpcErrorText } from "@/lib/rpcErrors";
import { AgentTrayNotice } from "@/ui/agent/index";
import { Icon } from "@/ui/index";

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
  const [recovering, setRecovering] = useState<string>();
  const read = useMemo(() => {
    const list = () => agent.pendingHistory(sessionId);
    let pending: ReturnType<typeof list> | undefined;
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
  const mark = <Icon name="alert" size="sm" className={stylex.props(vocab.hold).className} />;
  if ("error" in pending)
    return (
      <AgentTrayNotice shown mark={mark}>
        {rpcErrorText(pending.error) ?? t("session.unfinished.unreadable")}
      </AgentTrayNotice>
    );

  const recover = async (operation: (typeof pending)[number]) => {
    setRecovering(operation.key);
    try {
      const deliver = composer.captureDraftRecovery(sessionId);
      const result = await operation.recover();
      if (result.userInput) {
        if (!deliver(result.userInput, result.draftId, result.acknowledge))
          messages.notify("info", t("session.editRerun.draftRetained"));
      } else if (!result.forkedId) messages.notify("info", t("session.regenerate.noInput"));
    } catch (error) {
      messages.notify("error", rpcErrorText(error) ?? t("session.unfinished.failed"));
    } finally {
      setRecovering(undefined);
    }
  };

  return pending.map((operation) => (
    <AgentTrayNotice
      key={operation.key}
      shown
      mark={mark}
      action={
        <Button
          size="sm"
          variant="ghost"
          isPending={recovering === operation.key}
          disabled={recovering !== undefined && recovering !== operation.key}
          onClick={() => void recover(operation)}
        >
          {t("session.unfinished.resume")}
        </Button>
      }
    >
      {t(operation.kind === "fork" ? "session.unfinished.fork" : "session.unfinished.rollback")}
    </AgentTrayNotice>
  ));
}
