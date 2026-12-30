import { use, useLayoutEffect, useMemo, useState } from "react";
import type { ProseProps } from "@flame/ui";
import { useAppearance } from "@/features/theme/public/appearance";
import { TranscriptReaders } from "@/features/chat/message/ui/TranscriptReaders";
import { StreamPacer, useStreamReveal, type StreamUnit } from "@/ui/atoms/stream-reveal";
import type { AssistantTextSource, BlockStatus } from "@/features/agent/public/contentBlock";
import { renderFences, streamingMarkdown } from "./streamMarkdown";
import { MarkdownBody } from "./MarkdownPresentation";

export function markdownStreamId(itemId: string | undefined, assistant?: AssistantTextSource) {
  return assistant
    ? JSON.stringify([
        assistant.sessionId,
        assistant.historyId,
        assistant.runId,
        assistant.itemId,
        assistant.block,
      ])
    : itemId;
}

function smoothUnit(shown: string): StreamUnit {
  return streamingMarkdown(shown).literal ? "letter" : "word";
}

export function MarkdownMessage({
  text,
  scale,
  status,
  itemId,
  assistant,
}: {
  text: string;
  scale: ProseProps["scale"];
  status: BlockStatus;
  itemId?: string;
  assistant?: AssistantTextSource;
}) {
  const readers = use(TranscriptReaders);
  const streams = readers?.streams;
  const fences = useMemo(() => readers?.fences ?? new Map<string, object>(), [readers]);
  const streaming = status === "running";
  const streamId = markdownStreamId(itemId, assistant);
  const render = useMemo(
    () =>
      assistant && {
        source: assistant,
        ...renderFences(text, (start, language) => {
          const key = JSON.stringify([streamId, start, language]);
          let identity = fences.get(key);
          if (!identity) {
            identity = Object.freeze({});
            fences.set(key, identity);
          }
          return identity;
        }),
        status,
      },
    [assistant, text, status, streamId, fences],
  );
  const mode = useAppearance((settings) => settings.streamReveal);
  const [pacer] = useState(() => {
    const existing = streamId && streams?.get(streamId);
    if (existing && text.startsWith(existing.view.text)) return existing;
    return new StreamPacer(streaming && streamId ? "" : text, streaming);
  });
  useLayoutEffect(() => {
    if (!streamId || !streams) return;
    if (streaming) streams.set(streamId, pacer);
    else streams.delete(streamId);
  }, [streamId, streams, streaming, pacer]);
  const view = useStreamReveal(
    text,
    streaming,
    mode === "smooth" && streamId ? smoothUnit : "letter",
    pacer,
    render?.through,
  );
  const pending = streaming || view.text !== text;
  return <MarkdownBody {...view} scale={scale} pending={pending} render={render} />;
}
