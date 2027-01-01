import { useLayoutEffect, useState } from "react";
import { readingPlace, type ReadingListHandle, type ReadingPlace } from "@flame/ui";
import { tupleKey } from "@/lib/tupleKey";

// The window's own storage outlives a reload and ends with the window.
const storageKey = (conversation: string) => `flame.reading-place.${conversation}`;

function recall(conversation: string, until: string): ReadingPlace | undefined {
  try {
    const stored = sessionStorage.getItem(storageKey(conversation));
    const place = stored === null ? null : (JSON.parse(stored) as ReadingPlace & { until: string });
    if (place?.until === until) return { below: place.below, offset: place.offset };
  } catch {
    // Without a place to return to, a conversation opens at its end.
  }
}

function keep(conversation: string, until: string, place: ReadingPlace | undefined) {
  try {
    if (place) {
      sessionStorage.setItem(storageKey(conversation), JSON.stringify({ ...place, until }));
    } else {
      sessionStorage.removeItem(storageKey(conversation));
    }
  } catch {
    // Losing the place costs a scroll, not the conversation.
  }
}

/**
 * Where the reader left this conversation, unless it has moved on since. What is
 * new counts for more than the old place.
 */
export function useReadingPlace(
  sessionId: string,
  historyId: string | null,
  root: { readonly runId: string | null; readonly status: string },
  list: ReadingListHandle | undefined,
): ReadingPlace | undefined {
  const conversation = historyId && tupleKey(sessionId, historyId);
  const until = tupleKey(root.runId ?? "", root.status);
  const [initial] = useState(() => (conversation ? recall(conversation, until) : undefined));
  useLayoutEffect(() => {
    if (list && conversation) return () => keep(conversation, until, readingPlace(list));
  }, [conversation, until, list]);
  return initial;
}
