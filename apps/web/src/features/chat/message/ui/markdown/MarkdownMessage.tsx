import { use, useLayoutEffect, useState } from "react";
import type { ProseProps } from "@flame/ui";
import { useAppearance } from "@/features/theme/public/appearance";
import { TranscriptReaders } from "@/features/chat/message/ui/TranscriptReaders";
import { currentText, type LiveText } from "@/lib/liveText";
import { StreamPacer, useStreamReveal, type StreamUnit } from "@/ui/atoms/stream-reveal";
import type { AssistantTextSource, BlockStatus } from "@/features/agent/public/contentBlock";
import { AssistantFences } from "./markdownComponents";
import { MarkdownBody } from "./MarkdownPresentation";
import {
  renderFences,
  renderFencesEnd,
  streamingMarkdown,
  type RenderFence,
} from "./streamMarkdown";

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
  text: string | LiveText;
  scale: ProseProps["scale"];
  status: BlockStatus;
  itemId?: string;
  assistant?: AssistantTextSource;
}) {
  const readers = use(TranscriptReaders);
  const streams = readers?.streams;
  const [ownFences] = useState(() => new Map<string, RenderFence>());
  const streaming = typeof text !== "string";
  const streamId = markdownStreamId(itemId, assistant);
  const mode = useAppearance((settings) => settings.streamReveal);
  const [pacer] = useState(() => {
    const known = streamId ? streams?.get(streamId) : undefined;
    if (known && !known.isBehind && currentText(text).startsWith(known.view.text)) return known;
    // Only what begins in front of the reader comes from its first word on.
    return new StreamPacer(text, streaming && streamId && !known ? "" : undefined);
  });
  useLayoutEffect(() => {
    if (!streamId || !streams) return;
    if (streaming) streams.set(streamId, pacer);
    else streams.delete(streamId);
  }, [streamId, streams, streaming, pacer]);
  const view = useStreamReveal(
    text,
    mode === "smooth" && streamId ? smoothUnit : "letter",
    pacer,
    assistant && renderFencesEnd,
  );
  const fences = assistant && {
    source: assistant,
    status,
    blocks: renderFences(view.text, readers?.fences ?? ownFences, streamId),
  };
  const pending = streaming || view.text !== text;
  return (
    <AssistantFences value={fences}>
      <MarkdownBody view={view} scale={scale} pending={pending} isAnswer={!!assistant} />
    </AssistantFences>
  );
}
