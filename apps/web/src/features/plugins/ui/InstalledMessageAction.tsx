import { useMemo, type ComponentProps } from "react";
import type { CapturedMessage } from "@flame/component-sdk";
import { usePluginProviders } from "../adapters/packages";
import { sourceKey } from "../application/sourceKey";
import {
  useCurrentMessage,
  useCurrentMessageSessionId,
} from "@/features/chat/public/messageContext";
import { RenderingComponent } from "./InstalledComponent";

type MessageProps = ComponentProps<typeof RenderingComponent>;

export function SelectedMessageAction({ roles, ...props }: MessageProps & { roles: string[] }) {
  const selections = usePluginProviders();
  const { binding } = props;
  if (!binding || selections.isFetching || selections.error || !selections.data) return null;
  const key = sourceKey(binding);
  const selected = selections.data.some(
    ({ role, selected, candidates }) =>
      roles.includes(role) &&
      selected &&
      sourceKey(selected) === key &&
      candidates.some((source) => sourceKey(source) === key),
  );
  return selected ? <InstalledMessageAction {...props} /> : null;
}

export function InstalledMessageAction(props: MessageProps) {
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
        evidenceDigest: evidence.evidenceDigest,
        runId: message.runId || undefined,
        role: message.role,
      }),
    [sessionId, evidence, message.runId, message.role],
  );
  if (!input) return null;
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
