import { createContext, lazy, Suspense, use, useEffect, useLayoutEffect, useState } from "react";
import { useAppearance } from "@/features/theme/public/appearance";
import { useT } from "@/lib/i18n/index";
import { SkeletonText } from "@/ui/index";
import { useVisibleTextMaterial } from "@/features/chat/message/ui/messageVisibleMaterial";
import { StreamPacer, useStreamReveal, type StreamUnit } from "@/ui/atoms/stream-reveal";
import { streamingMarkdown } from "./streamMarkdown";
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
}: {
  text: string;
  streaming?: boolean;
  itemId?: string;
}) {
  const streams = use(TranscriptStreams);
  const mode = useAppearance((settings) => settings.streamReveal);
  const [pacer] = useState(() => {
    const existing = itemId && streams?.get(itemId);
    if (existing && text.startsWith(existing.view.text)) return existing;
    return new StreamPacer(streaming && itemId ? "" : text, streaming);
  });
  useLayoutEffect(() => {
    if (!itemId || !streams) return;
    if (streaming) streams.set(itemId, pacer);
    else streams.delete(itemId);
  }, [itemId, streams, streaming, pacer]);
  const view = useStreamReveal(
    text,
    streaming,
    mode === "smooth" && itemId ? smoothUnit : "letter",
    pacer,
  );
  const pending = streaming || view.text !== text;
  return (
    <Suspense fallback={<PendingMarkdown />}>
      <MarkdownRenderer {...view} pending={pending} />
    </Suspense>
  );
}

export function useWarmMarkdownRenderer(): void {
  useEffect(() => {
    void loadRenderer();
  }, []);
}
