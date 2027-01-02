import { useMemo, type ComponentProps } from "react";
import type { CapturedMessage, MessageActionInput } from "@flame/component-sdk";
import { useSessionAnnotationCount } from "@/features/agent/public/sessionMaterial";
import { usePluginProviders } from "@/features/plugins/application/packages";
import { sourceKey } from "../application/sourceKey";
import { useMessageActionsActive } from "@flame/ui";
import { useMessageContext } from "@/features/chat/public/messageContext";
import { RenderingComponent } from "./InstalledComponent";

type MessageProps = ComponentProps<typeof RenderingComponent>;

export function SelectedMessageAction({ roles, ...props }: MessageProps & { roles: string[] }) {
  const selections = usePluginProviders();
  const { binding } = props;
  if (!binding || selections.isFetching || selections.error || !selections.data) return null;
  const key = sourceKey(binding);
  const selected = selections.data.some(
    ({ role, resolved }) => roles.includes(role) && resolved && sourceKey(resolved) === key,
  );
  return selected ? <InstalledMessageAction {...props} /> : null;
}

export function InstalledMessageAction(props: MessageProps) {
  const { message, sessionId } = useMessageContext();
  const { evidence } = message;
  const active = useMessageActionsActive();
  const annotationCount = useSessionAnnotationCount(
    sessionId,
    active ? evidence?.historyId : undefined,
  );
  const input = useMemo<MessageActionInput | undefined>(
    () => (annotationCount === undefined ? undefined : { annotationCount }),
    [annotationCount],
  );
  const captured = useMemo<CapturedMessage | undefined>(
    () =>
      evidence &&
      Object.freeze({
        sessionId,
        historyId: evidence.historyId,
        itemId: evidence.id,
        evidenceDigest: evidence.evidenceDigest,
        runId: message.runId || undefined,
        role: message.role,
      }),
    [sessionId, evidence, message.runId, message.role],
  );
  if (!captured) return null;
  return (
    <RenderingComponent
      key={JSON.stringify([sessionId, captured.historyId, captured.itemId])}
      {...props}
      message={captured}
      input={input}
      sessionId={sessionId}
      historyId={captured.historyId}
    />
  );
}
