import { useMemo } from "react";
import type { TranscriptRailInput, TranscriptRailMessage } from "@flame/component-sdk";
import type { ReadingListHandle } from "@flame/ui";
import { useActiveConversationMessages } from "@/features/agent/public/conversation";
import { submittedInteraction } from "@/features/agent/public/interactionInput";
import { messageRowKey } from "@/features/agent/public/sessionView";
import { useMotionScale } from "@/lib/appearance";
import { transcriptViewport, useTranscriptReader } from "@/ui/agent/transcript-reader";
import { tupleKey } from "@/lib/tupleKey";
import { RenderingComponent, type InstalledComponentProps } from "./InstalledComponent";

function transcriptNavigation(
  list: ReadingListHandle,
  signal: AbortSignal,
  allowMotion: boolean,
): TranscriptRailInput["navigation"] {
  return {
    readLayout(itemIds) {
      const state = list.getState();
      const positions = itemIds.flatMap((id) => {
        const index = state.indexByKey(id);
        const top = index === undefined ? undefined : state.positionAtIndex(index);
        return top === undefined ? [] : [{ id, top }];
      });
      return {
        positions,
        scroll: state.scroll,
        viewportLength: state.scrollLength,
        contentLength: state.contentLength,
      };
    },
    subscribeLayout(listener) {
      const scroller = transcriptViewport(list);
      const state = list.getState();
      scroller?.addEventListener("scroll", listener, { passive: true });
      const stopPositions = state.listen("lastPositionUpdate", listener);
      const stopSize = state.listen("totalSize", listener);
      return () => {
        scroller?.removeEventListener("scroll", listener);
        stopPositions();
        stopSize();
      };
    },
    reveal(itemId, options) {
      signal.throwIfAborted();
      const state = list.getState();
      const index = state.indexByKey(itemId);
      if (index === undefined) return;
      const top = state.positionAtIndex(index);
      const measured = state.sizeAtIndex(index) !== undefined;
      const viewOffset = 24;
      const animated =
        allowMotion &&
        !options?.instant &&
        measured &&
        top !== undefined &&
        Math.abs(top - viewOffset - state.scroll) <= state.scrollLength;
      void list.scrollToKey({ key: itemId, animated, viewOffset });
      // Hold the landing before newly rendered rows replace their estimated heights.
      // By the time the scroll promise settles, a streaming reply can shift it.
      if (!measured) list.anchorVisibleContent({ key: itemId });
    },
  };
}

export function InstalledTranscriptRail(props: InstalledComponentProps) {
  const motionScale = useMotionScale();
  const reader = useTranscriptReader();
  const list = reader?.list;
  const records = useActiveConversationMessages();
  const messages = useMemo<TranscriptRailMessage[]>(
    () =>
      records.map((message) => {
        const submission = submittedInteraction(message);
        return {
          id: messageRowKey(message),
          role: message.role,
          createdAt: message.createdAt,
          text: submission
            ? [submission.action]
            : message.blocks.flatMap((block) => (block.kind === "text" ? [block.text] : [])),
        };
      }),
    [records],
  );
  const navigation = useMemo(
    () => list && transcriptNavigation(list, props.resources, motionScale > 0),
    [list, props.resources, motionScale],
  );
  if (!reader || !navigation) return null;
  const input: TranscriptRailInput = { messages, navigation };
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
