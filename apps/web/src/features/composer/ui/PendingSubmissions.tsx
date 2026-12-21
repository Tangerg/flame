import { useSyncExternalStore, useState, useMemo } from "react";
import { Alert, CodeBlock, Disclosure } from "@flame/ui";
import { TextButton, useCodeActionLabels } from "@/ui/index";
import { useAgent } from "@/features/agent/public/agent";
import { useActiveSessionId } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntimeGeneration } from "@/features/connection/public/runtime";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useNotifications } from "@/features/notifications/public/notifier";
import { rpcErrorText } from "@/lib/rpcErrors";
import { useT } from "@/lib/i18n/index";

export function PendingSubmissions() {
  const sessionId = useActiveSessionId();
  const generation = useRuntimeGeneration();
  const available = useRuntimeCommandsAvailable();
  if (!generation || !available) return null;
  return (
    <SubmissionRecovery
      key={JSON.stringify([generation.storeNamespace, generation.processGeneration, sessionId])}
      sessionId={sessionId}
    />
  );
}

function SubmissionRecovery({ sessionId }: { sessionId: string }) {
  const t = useT();
  const agent = useAgent();
  const composer = useComposer();
  const { messages } = useNotifications();
  const labels = useCodeActionLabels();
  const [recovering, setRecovering] = useState<string>();
  const read = useMemo(() => {
    const list = () => [
      ...agent.pendingStarts().map((start) => ({ ...start, kind: "start" as const })),
      ...(sessionId ? agent.pendingHistory(sessionId) : []),
    ];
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
  if ("error" in pending)
    return (
      <Alert status="danger">
        <Alert.Description>
          {rpcErrorText(pending.error) ?? t("packages.commands.failed")}
        </Alert.Description>
      </Alert>
    );
  if (!pending.length) return null;
  return (
    <Alert status="default">
      <Alert.Content>
        {pending.map((operation) => (
          <Disclosure key={operation.key}>
            <Disclosure.Heading>
              <Disclosure.Trigger>
                <Disclosure.Indicator />
                {(operation.kind === "start" && operation.summary) ||
                  t("packages.commands.details")}
                <code>{operation.key.slice(-8)}</code>
              </Disclosure.Trigger>
              <TextButton
                tone="accent"
                isPending={recovering === operation.key}
                disabled={!!recovering && recovering !== operation.key}
                onClick={async () => {
                  if (recovering) return;
                  setRecovering(operation.key);
                  try {
                    if (operation.kind === "start") {
                      await operation.recover();
                      return;
                    }
                    const deliver = composer.captureDraftRecovery(sessionId);
                    const result = await operation.recover();
                    if (result.userInput) {
                      if (!deliver(result.userInput, result.draftId, result.acknowledge))
                        messages.notify("info", t("session.editRerun.draftRetained"));
                    } else if (!result.forkedId)
                      messages.notify("info", t("session.regenerate.noInput"));
                  } catch (error) {
                    messages.notify("error", rpcErrorText(error) ?? t("packages.commands.unknown"));
                  } finally {
                    setRecovering(undefined);
                  }
                }}
              >
                {t(
                  operation.kind === "start"
                    ? "agent.command.retry"
                    : operation.kind === "fork"
                      ? "session.fork.resume"
                      : "session.rollback.resume",
                )}
              </TextButton>
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                <CodeBlock label={t("packages.commands.details")} labels={labels}>
                  {JSON.stringify(
                    {
                      key: operation.key,
                      kind: operation.kind,
                      workspaceId: operation.workspaceId,
                      ...(operation.kind === "start"
                        ? {}
                        : {
                            historyId: operation.historyId,
                            runId: operation.runId,
                            scope: operation.scope,
                          }),
                    },
                    null,
                    2,
                  )}
                </CodeBlock>
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
        ))}
      </Alert.Content>
    </Alert>
  );
}
