import {
  createContext,
  lazy,
  Suspense,
  use,
  useEffect,
  useLayoutEffect,
  useMemo,
  useState,
} from "react";
import { useAppearance } from "@/features/theme/public/appearance";
import { useT } from "@/lib/i18n/index";
import { SkeletonText } from "@/ui/index";
import { useVisibleTextMaterial } from "@/features/chat/message/ui/messageVisibleMaterial";
import { StreamPacer, useStreamReveal, type StreamUnit } from "@/ui/atoms/stream-reveal";
import type { AssistantTextSource } from "@/features/agent/public/contentBlock";
import { renderFences, streamingMarkdown } from "./streamMarkdown";
const loadRenderer = () => import("@/features/chat/message/ui/markdown/MarkdownRenderer");

const MarkdownRenderer = lazy(() => loadRenderer().then((m) => ({ default: m.MarkdownRenderer })));

function PendingMarkdown() {
  const t = useT();
  useVisibleTextMaterial(false);
  return (
    <div data-surface-pending="">
      <SkeletonText label={t("common.loading")} />
    </div>
  );
}

// An Item can move from a commentary row to its own final answer at completion.
export const TranscriptStreams = createContext<Map<string, StreamPacer> | null>(null);

function smoothUnit(shown: string): StreamUnit {
  return streamingMarkdown(shown).literal ? "letter" : "word";
}

export function MarkdownMessage({
  text,
  streaming = false,
  itemId,
  assistant,
  incomplete,
}: {
  text: string;
  streaming?: boolean;
  itemId?: string;
  assistant?: AssistantTextSource;
  incomplete?: boolean;
}) {
  const streams = use(TranscriptStreams);
  const streamId = assistant
    ? JSON.stringify([assistant.historyId, assistant.itemId, assistant.block])
    : itemId;
  const render = useMemo(
    () =>
      assistant && {
        source: assistant,
        ...renderFences(text),
        status: streaming
          ? ("running" as const)
          : incomplete
            ? ("incomplete" as const)
            : ("complete" as const),
      },
    [assistant, text, streaming, incomplete],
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
  return (
    <Suspense fallback={<PendingMarkdown />}>
      <MarkdownRenderer {...view} pending={pending} render={render} />
    </Suspense>
  );
}

export function useWarmMarkdownRenderer(): void {
  useEffect(() => {
    void loadRenderer();
  }, []);
}
