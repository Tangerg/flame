import { useMemo, type ComponentProps } from "react";
import type { CapturedMessage } from "@flame/component-sdk";
import { sourceKey } from "../application/workflowProviders";
import {
  useCurrentMessage,
  useCurrentMessageSessionId,
} from "@/features/chat/public/messageContext";
import { RenderingComponent } from "./InstalledComponent";

export function InstalledMessageAction(props: ComponentProps<typeof RenderingComponent>) {
  const message = useCurrentMessage();
  const sessionId = useCurrentMessageSessionId();
  const { evidence } = message;
  const input = useMemo<CapturedMessage | undefined>(
    () =>
      evidence &&
      Object.freeze({
        sessionId,
        historyId: evidence.historyId,
        itemId: evidence.id,
        feedback: evidence.feedback,
        runId: message.runId || undefined,
        role: message.role,
      }),
    [sessionId, evidence, message.runId, message.role],
  );
  const binding = props.binding;
  if (!input) return null;
  if (
    binding &&
    input.feedback &&
    !input.feedback.sources.some((source) => sourceKey(source) === sourceKey(binding))
  )
    return null;
  return (
    <RenderingComponent
      key={JSON.stringify([sessionId, input.historyId, input.itemId])}
      {...props}
      message={input}
      sessionId={input.sessionId}
      historyId={input.historyId}
    />
  );
}
