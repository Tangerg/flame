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
import type { AssistantTextSource, BlockStatus } from "@/features/agent/public/contentBlock";
import { renderFences, streamingMarkdown } from "./streamMarkdown";

// A lazy component suspends on its first render even when its module has long arrived.
let warmRenderer: typeof import("./MarkdownRenderer").MarkdownRenderer | undefined;

async function loadRenderer() {
  const { MarkdownRenderer } = await import("./MarkdownRenderer");
  warmRenderer = MarkdownRenderer;
  return { default: MarkdownRenderer };
}

const LazyRenderer = lazy(loadRenderer);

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
export const TranscriptReaders = createContext<{
  streams: Map<string, StreamPacer>;
  fences: Map<string, object>;
} | null>(null);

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
  status,
  itemId,
  assistant,
}: {
  text: string;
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
  const [Renderer] = useState(() => warmRenderer ?? LazyRenderer);
  return (
    <Suspense fallback={<PendingMarkdown />}>
      <Renderer {...view} pending={pending} render={render} />
    </Suspense>
  );
}

export function useWarmMarkdownRenderer(): void {
  useEffect(() => {
    void loadRenderer();
  }, []);
}
