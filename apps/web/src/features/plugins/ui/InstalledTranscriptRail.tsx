import { useMemo } from "react";
import type { TranscriptRailInput, TranscriptRailMessage } from "@flame/component-sdk";
import type { ReadingListHandle } from "@flame/ui";
import { useActiveConversationMessages } from "@/features/agent/public/conversation";
import { useT } from "@/lib/i18n/index";
import { useTranscriptReader } from "@/ui/agent/transcript-reader";
import { RenderingComponent, type InstalledComponentProps } from "./InstalledComponent";

function transcriptNavigation(
  list: ReadingListHandle,
  signal: AbortSignal,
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
      const scroller = list.getScrollableNode();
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
    reveal(itemId) {
      signal.throwIfAborted();
      void list.scrollToKey({ key: itemId, animated: true, viewOffset: 24 });
    },
  };
}

export function InstalledTranscriptRail(props: InstalledComponentProps) {
  const t = useT();
  const reader = useTranscriptReader();
  const list = reader?.list;
  const records = useActiveConversationMessages();
  const messages = useMemo<TranscriptRailMessage[]>(
    () =>
      records.map(({ id, role, createdAt, blocks }) => ({
        id,
        role,
        createdAt,
        text: blocks.flatMap((block) => (block.kind === "text" ? [block.text] : [])),
      })),
    [records],
  );
  const navigation = useMemo(
    () => list && transcriptNavigation(list, props.resources),
    [list, props.resources],
  );
  if (!reader || !navigation) return null;
  const input: TranscriptRailInput = { messages, navigation, userLabel: t("role.user") };
  return (
    <RenderingComponent
      key={reader.sessionId}
      {...props}
      sessionId={reader.sessionId}
      input={input}
    />
  );
}
