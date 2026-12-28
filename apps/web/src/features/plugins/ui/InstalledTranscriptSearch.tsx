import { useMemo } from "react";
import type { TranscriptSearchInput } from "@flame/component-sdk";
import {
  presentedCodeIn,
  readingRow,
  readingTextPresentation,
  useContentVisible,
  type ReadingListHandle,
} from "@flame/ui";
import {
  isMermaidDiagramText,
  MESSAGE_CONTENT_SELECTOR,
  revealUserMessageFold,
} from "@/features/chat/public/message/rendering";
import { useAppearanceProjection } from "@/lib/appearance";
import { useT } from "@/lib/i18n/index";
import {
  transcriptViewport,
  useRequestCompleteTranscript,
  useTranscriptReader,
} from "@/ui/agent/transcript-reader";
import { tupleKey } from "@/lib/tupleKey";
import { RenderingComponent, type InstalledComponentProps } from "./InstalledComponent";

function transcriptSearchNavigation(
  list: ReadingListHandle,
  scrollport: HTMLElement,
): Pick<TranscriptSearchInput, "indexOf" | "hold" | "reveal"> {
  return {
    indexOf: (node) => readingRow(list, node)?.index,
    hold(node) {
      const row = readingRow(list, node);
      if (!row) return;
      list.cancelScroll();
      list.anchorVisibleContent({ key: row.key });
    },
    reveal(node, bounds, { center, animated, targetY }) {
      const row = readingRow(list, node);
      const item = row && list.getState().elementAtIndex(row.index);
      if (!row || !item) return;
      const { top, width, height } = item.getBoundingClientRect();
      // Explicit Find can expand a folded message before the list measures it.
      if (center && Math.abs(list.getState().sizeAtIndex(row.index) - height) > 1) {
        list.setItemSize(row.key, { width, height });
      }
      const length = bounds.bottom - bounds.top;
      const style = getComputedStyle(scrollport);
      const before = parseFloat(style.scrollPaddingTop) || 0;
      const after = parseFloat(style.scrollPaddingBottom) || 0;
      // The jump button appears after leaving the end. Its inset limits a
      // tall match, but must not move the center between repeated searches.
      const space = scrollport.clientHeight - length;
      const origin = scrollport.getBoundingClientRect().top;
      const focus = (bounds.centerY ?? (bounds.top + bounds.bottom) / 2) - bounds.top;
      const target =
        targetY === undefined
          ? Math.round(scrollport.clientHeight / 2 - focus)
          : targetY - origin - focus;
      const align = center || targetY !== undefined;
      const start = align ? Math.max(before, Math.min(target, space - after)) : before;
      const end = align ? Math.max(after, space - start) : after;
      const distance = Math.abs(bounds.top - origin - start);
      void list.scrollIndexIntoView({
        index: row.index,
        itemOffset: bounds.top - top,
        itemLength: length,
        animated: animated && Math.round(distance) > 1 && distance <= scrollport.clientHeight,
        viewportMargin: { start, end },
      });
    },
  };
}

export function InstalledTranscriptSearch(props: InstalledComponentProps) {
  const t = useT();
  const closeLabel = t("common.close");
  const appearance = useAppearanceProjection();
  const visible = useContentVisible();
  const reader = useTranscriptReader();
  const list = reader?.list;
  const scrollport = transcriptViewport(list);
  const requestComplete = useRequestCompleteTranscript();
  const input = useMemo<TranscriptSearchInput | null>(
    () =>
      list && scrollport && requestComplete
        ? {
            scrollport,
            closeLabel,
            messageSelector: MESSAGE_CONTENT_SELECTOR,
            literalSource: presentedCodeIn(scrollport),
            presentationOf: readingTextPresentation,
            isDiagramText: isMermaidDiagramText,
            requestComplete,
            expandFold: revealUserMessageFold,
            ...transcriptSearchNavigation(list, scrollport),
            prefersAnimatedReveal: () =>
              appearance.read().motionScale !== 0 &&
              !window.matchMedia("(prefers-reduced-motion: reduce)").matches,
          }
        : null,
    [appearance, closeLabel, list, requestComplete, scrollport],
  );
  if (!visible || !reader?.sessionId || !input) return null;
  return (
    <RenderingComponent
      key={tupleKey(reader.sessionId, reader.historyId)}
      {...props}
      sessionId={reader.sessionId}
      historyId={reader.historyId}
      input={input}
    />
  );
}
